// Package trace checks independent public observations of one exact conda file.
package trace

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	Observed    = "observed"
	NotSeen     = "not_seen"
	Unavailable = "unavailable"
	Unchecked   = "unchecked"

	MaxRegistryBytes = 1 << 20
)

var (
	component = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$")
	version   = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.+!-]{0,127}$")
	subdir    = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")
	build     = regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9_.]{0,127}$")
)

// Target identifies one specific artifact, including its extension.
type Target struct {
	Channel  string `json:"channel"`
	Package  string `json:"package"`
	Version  string `json:"version"`
	Subdir   string `json:"subdir"`
	Filename string `json:"filename"`
	Label    string `json:"label,omitempty"`
}

type Observation struct {
	Status          string   `json:"status"`
	URL             string   `json:"url,omitempty"`
	HTTPStatus      int      `json:"httpStatus,omitempty"`
	ObservedAt      string   `json:"observedAt,omitempty"`
	Detail          string   `json:"detail,omitempty"`
	Labels          []string `json:"labels,omitempty"`
	SHA256          string   `json:"sha256,omitempty"`
	UploadedAt      string   `json:"uploadedAt,omitempty"`
	Snapshot        string   `json:"snapshot,omitempty"`
	SnapshotSHA256  string   `json:"snapshotSHA256,omitempty"`
	CacheStatus     string   `json:"cacheStatus,omitempty"`
	CacheAgeSeconds *uint64  `json:"cacheAgeSeconds,omitempty"`
}

type Receipt struct {
	SchemaVersion int          `json:"schemaVersion"`
	Target        Target       `json:"target"`
	Registry      Observation  `json:"registry"`
	Channel       Observation  `json:"channel"`
	LabelChannel  *Observation `json:"labelChannel,omitempty"`
	Index         Observation  `json:"index"`
}

func (target Target) validate() error {
	for _, part := range []struct {
		name, value string
		pattern     *regexp.Regexp
	}{
		{"channel", target.Channel, component},
		{"package", target.Package, component},
		{"version", target.Version, version},
		{"subdir", target.Subdir, subdir},
	} {
		if len(part.value) > 128 || !part.pattern.MatchString(part.value) {
			return fmt.Errorf("invalid %s identifier", part.name)
		}
	}
	if target.Label != "" && !component.MatchString(target.Label) {
		return fmt.Errorf("invalid label identifier")
	}

	suffix := ".conda"
	if strings.HasSuffix(target.Filename, ".tar.bz2") {
		suffix = ".tar.bz2"
	}
	filename, hasSuffix := strings.CutSuffix(target.Filename, suffix)
	buildName, hasPrefix := strings.CutPrefix(filename, target.Package+"-"+target.Version+"-")
	if !hasSuffix || !hasPrefix || !build.MatchString(buildName) {
		return fmt.Errorf("filename must be the declared package and version followed by a build string and .conda or .tar.bz2")
	}
	return nil
}

func escapedPath(base string, segments ...string) string {
	for _, segment := range segments {
		base += "/" + url.PathEscape(segment)
	}
	return base
}

// Inspect checks one registry record and the channel URLs without following redirects.
// The index, if supplied, is a local uncompressed repodata JSON snapshot.
func Inspect(ctx context.Context, client *http.Client, target Target, snapshot io.Reader, snapshotName string) (Receipt, error) {
	result, err := localReceipt(target, snapshot, snapshotName)
	if err != nil {
		return Receipt{}, err
	}

	requester := &http.Client{Timeout: 15 * time.Second}
	if client != nil {
		requester.Transport = client.Transport
		if client.Timeout > 0 {
			requester.Timeout = client.Timeout
		}
	}
	requester.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}

	registryURL := escapedPath("https://api.anaconda.org/dist", target.Channel, target.Package, target.Version,
		target.Subdir, target.Filename)
	result.Registry = inspectRegistry(ctx, requester, registryURL, target)

	channelURL := escapedPath("https://conda.anaconda.org", target.Channel)
	result.Channel = inspectURL(ctx, requester, escapedPath(channelURL, target.Subdir, target.Filename))
	if target.Label != "" {
		label := inspectURL(ctx, requester, escapedPath(channelURL, "label", target.Label, target.Subdir, target.Filename))
		result.LabelChannel = &label
	}
	return result, nil
}

// InspectLocal checks the supplied snapshot without making network requests.
func InspectLocal(target Target, snapshot io.Reader, snapshotName string) (Receipt, error) {
	if snapshot == nil {
		return Receipt{}, fmt.Errorf("index-only mode requires a repodata snapshot")
	}
	return localReceipt(target, snapshot, snapshotName)
}

func localReceipt(target Target, snapshot io.Reader, snapshotName string) (Receipt, error) {
	if err := target.validate(); err != nil {
		return Receipt{}, err
	}
	skipped := Observation{Status: Unchecked, Detail: "Live check skipped in index-only mode."}
	result := Receipt{SchemaVersion: 1, Target: target, Registry: skipped, Channel: skipped, Index: Observation{
		Status: Unchecked, Detail: "No local repodata snapshot was supplied.",
	}}
	if target.Label != "" {
		result.LabelChannel = &skipped
	}
	if snapshot != nil {
		index, err := inspectSnapshot(snapshot, snapshotName, target)
		if err != nil {
			return Receipt{}, fmt.Errorf("repodata snapshot: %w", err)
		}
		result.Index = index
	}
	return result, nil
}

func request(ctx context.Context, client *http.Client, method, endpoint string) (*http.Response, Observation) {
	observation := Observation{Status: Unavailable, URL: endpoint}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, nil)
	if err != nil {
		observation.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
		observation.Detail = "Could not prepare the request."
		return nil, observation
	}
	req.Header.Set("User-Agent", "conda-publish-trace")
	if method == http.MethodGet {
		req.Header.Set("Accept", "application/json")
	}
	resp, err := client.Do(req)
	observation.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if err != nil {
		observation.Detail = "The request did not complete."
		return nil, observation
	}

	observation.HTTPStatus = resp.StatusCode
	switch resp.StatusCode {
	case http.StatusOK:
		observation.Status = Observed
	case http.StatusNotFound, http.StatusGone:
		observation.Status = NotSeen
		observation.Detail = "This endpoint did not expose the exact file."
	default:
		observation.Detail = "This HTTP response did not establish whether the file is visible."
	}
	return resp, observation
}

func inspectURL(ctx context.Context, client *http.Client, endpoint string) Observation {
	resp, observation := request(ctx, client, http.MethodHead, endpoint)
	if resp != nil {
		resp.Body.Close()
		if age, err := strconv.ParseUint(strings.TrimSpace(resp.Header.Get("Age")), 10, 64); err == nil && age <= 1<<53-1 {
			observation.CacheAgeSeconds = &age
		}
		cacheStatus := strings.TrimSpace(resp.Header.Get("CF-Cache-Status"))
		switch cacheStatus {
		case "HIT", "MISS", "NONE", "EXPIRED", "STALE", "BYPASS", "REVALIDATED", "UPDATING", "DYNAMIC":
			observation.CacheStatus = cacheStatus
		}
	}
	if observation.Status == Observed {
		observation.Detail = "The exact channel URL responded to HEAD."
	}
	return observation
}

func inspectRegistry(ctx context.Context, client *http.Client, endpoint string, target Target) Observation {
	resp, observation := request(ctx, client, http.MethodGet, endpoint)
	if resp == nil {
		return observation
	}
	defer resp.Body.Close()
	if observation.Status != Observed {
		return observation
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxRegistryBytes+1))
	if err != nil || len(data) > MaxRegistryBytes {
		observation.Status = Unavailable
		observation.Detail = "The registry metadata could not be read within the 1 MiB limit."
		return observation
	}

	var record struct {
		Basename   string   `json:"basename"`
		Version    string   `json:"version"`
		Labels     []string `json:"labels"`
		SHA256     string   `json:"sha256"`
		UploadTime string   `json:"upload_time"`
		Attrs      struct {
			Subdir string `json:"subdir"`
		} `json:"attrs"`
	}
	if _, err := uniqueObject(data); err != nil || json.Unmarshal(data, &record) != nil ||
		record.Basename != target.Subdir+"/"+target.Filename || record.Version != target.Version ||
		(record.Attrs.Subdir != "" && record.Attrs.Subdir != target.Subdir) || !validDigest(record.SHA256) {
		observation.Status = Unavailable
		observation.Detail = "The registry response did not contain consistent metadata for the exact file."
		return observation
	}
	for _, label := range record.Labels {
		if !component.MatchString(label) {
			observation.Status = Unavailable
			observation.Detail = "The registry response contained an invalid label."
			return observation
		}
	}
	slices.Sort(record.Labels)
	observation.Labels = slices.Compact(record.Labels)
	observation.SHA256 = strings.ToLower(record.SHA256)
	observation.UploadedAt = uploadTimestamp(record.UploadTime)
	observation.Detail = "The registry returned metadata for the exact file."
	return observation
}

func uploadTimestamp(value string) string {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05Z07:00"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.UTC().Format(time.RFC3339Nano)
		}
	}
	return ""
}

func validDigest(value string) bool {
	if value == "" {
		return true
	}
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
