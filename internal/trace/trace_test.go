package trace

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

var artifact = Target{
	Channel: "conda-forge", Package: "demo-tool", Version: "0.3.0", Subdir: "noarch",
	Filename: "demo-tool-0.3.0-pyh5ded981_0.conda",
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type headBody struct {
	t *testing.T
}

func (body headBody) Read(_ []byte) (int, error) {
	body.t.Fatal("the probe tried to read the HEAD response body")
	return 0, io.EOF
}

func (headBody) Close() error { return nil }

func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}
}

func registryRecord(target Target) string {
	data, err := json.Marshal(map[string]any{
		"basename": target.Subdir + "/" + target.Filename, "version": target.Version,
		"labels": []string{"history", "main", "main"}, "sha256": strings.ToUpper(digest),
		"upload_time": "2026-11-29 15:17:52.571000+00:00",
		"attrs":       map[string]string{"subdir": target.Subdir},
	})
	if err != nil {
		panic(err)
	}
	return string(data)
}

func TestInspectSeparatesRegistryChannelAndIndexObservations(t *testing.T) {
	target := artifact
	target.Label = "main"
	var requests []string
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		requests = append(requests, req.Method+" "+req.URL.String())
		if req.Header.Get("Authorization") != "" || req.Body != nil {
			t.Errorf("probe unexpectedly sent authorization or a body")
		}
		switch len(requests) {
		case 1:
			return response(http.StatusOK, registryRecord(target)), nil
		case 2:
			return &http.Response{StatusCode: http.StatusNotFound, Body: headBody{t},
				Header: http.Header{"Age": {"179"}, "Cf-Cache-Status": {"HIT"}}}, nil
		case 3:
			return &http.Response{StatusCode: http.StatusOK, Body: headBody{t}}, nil
		default:
			t.Fatalf("unexpected additional request: %v", req)
			return nil, errors.New("unexpected request")
		}
	})}
	snapshot := `{"info":{"subdir":"noarch"},"packages.conda":{"demo-tool-0.2.0-pyh5ded981_0.conda":{}}}`
	got, err := Inspect(context.Background(), client, target, Snapshot{Source: strings.NewReader(snapshot), Name: "current_repodata.json"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET https://api.anaconda.org/dist/conda-forge/demo-tool/0.3.0/noarch/demo-tool-0.3.0-pyh5ded981_0.conda",
		"HEAD https://conda.anaconda.org/conda-forge/noarch/demo-tool-0.3.0-pyh5ded981_0.conda",
		"HEAD https://conda.anaconda.org/conda-forge/label/main/noarch/demo-tool-0.3.0-pyh5ded981_0.conda",
	}
	if !slices.Equal(requests, want) {
		t.Fatalf("requests = %v, want %v", requests, want)
	}
	if got.SchemaVersion != 1 || got.Target != target || got.Registry.Status != Observed ||
		got.Registry.SHA256 != digest || got.Registry.UploadedAt != "2026-11-29T15:17:52.571Z" ||
		!slices.Equal(got.Registry.Labels, []string{"history", "main"}) ||
		got.Channel.Status != NotSeen || got.Channel.HTTPStatus != http.StatusNotFound ||
		got.Channel.CacheStatus != "HIT" || got.Channel.CacheAgeSeconds == nil || *got.Channel.CacheAgeSeconds != 179 ||
		got.LabelChannel == nil || got.LabelChannel.Status != Observed ||
		got.Index.Status != NotSeen || got.Index.Snapshot != "current_repodata.json" || got.Index.ObservedAt != "" ||
		got.Index.SnapshotSHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(snapshot))) {
		t.Fatalf("unexpected receipt: %+v", got)
	}
	for _, item := range []Observation{got.Registry, got.Channel, *got.LabelChannel} {
		if _, err := time.Parse(time.RFC3339Nano, item.ObservedAt); err != nil || !strings.HasSuffix(item.ObservedAt, "Z") {
			t.Errorf("invalid observedAt %q", item.ObservedAt)
		}
	}
}

func TestInspectNeverFollowsRedirects(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host != "api.anaconda.org" && req.URL.Host != "conda.anaconda.org" {
			t.Fatalf("probe followed redirect: %s", req.URL.Host)
		}
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": {"https://other.invalid/?hidden=example-marker"}},
			Body:       headBody{t},
		}, nil
	})}
	got, err := Inspect(context.Background(), client, artifact, Snapshot{})
	if err != nil || calls != 2 || got.Registry.Status != Unavailable || got.Channel.Status != Unavailable ||
		got.Registry.HTTPStatus != http.StatusFound || got.Channel.HTTPStatus != http.StatusFound ||
		got.LabelChannel != nil || got.Index.Status != Unchecked {
		t.Fatalf("receipt=%+v, calls=%d, err=%v", got, calls, err)
	}
	if client.CheckRedirect != nil {
		t.Fatal("Inspect mutated the caller's client")
	}
	data, err := json.Marshal(got)
	if err != nil || strings.Contains(string(data), "example-marker") || strings.Contains(string(data), "labelChannel") {
		t.Fatalf("unexpected JSON: %s (%v)", data, err)
	}
}

func TestOperationalFailuresDoNotHideOtherObservations(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		want       string
	}{
		{"missing", "", 404, NotSeen},
		{"limited", "", 429, Unavailable},
		{"wrong file", `{"basename":"noarch/other.conda","version":"0.3.0"}`, 200, Unavailable},
		{"duplicate file", `{"basename":"noarch/other.conda","basename":"noarch/demo-tool-0.3.0-pyh5ded981_0.conda","version":"0.3.0"}`, 200, Unavailable},
		{"malformed JSON", `{"broken"`, 200, Unavailable},
		{"oversized", strings.Repeat(" ", MaxRegistryBytes+1), 200, Unavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.Method == http.MethodGet {
					return response(tc.status, tc.body), nil
				}
				return &http.Response{StatusCode: http.StatusOK, Body: headBody{t}}, nil
			})}
			got, err := Inspect(context.Background(), client, artifact, Snapshot{})
			if err != nil || got.Registry.Status != tc.want || got.Registry.HTTPStatus != tc.status || got.Channel.Status != Observed {
				t.Fatalf("receipt=%+v, error=%v", got, err)
			}
		})
	}

	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodGet {
			return nil, errors.New("simulated transport error")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: headBody{t}}, nil
	})}
	got, err := Inspect(context.Background(), client, artifact, Snapshot{})
	if err != nil || got.Registry.Status != Unavailable || got.Registry.HTTPStatus != 0 || got.Channel.Status != Observed {
		t.Fatalf("receipt=%+v, error=%v", got, err)
	}
}

func TestInvalidTargetAndSnapshotFailBeforeNetwork(t *testing.T) {
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected request: %v", req)
		return nil, errors.New("unexpected request")
	})}
	for _, change := range []func(*Target){
		func(target *Target) { target.Channel = "../conda-forge" },
		func(target *Target) { target.Label = "main?x" },
		func(target *Target) { target.Subdir = "noarch/other" },
		func(target *Target) { target.Version = "0.2.0" },
		func(target *Target) { target.Filename = "demo-tool-0.3.0-.conda" },
		func(target *Target) { target.Filename += "#anchor" },
	} {
		target := artifact
		change(&target)
		if _, err := Inspect(context.Background(), client, target, Snapshot{}); err == nil {
			t.Errorf("accepted invalid target %+v", target)
		}
	}
	for _, snapshot := range []string{
		`{"info":{"subdir":"linux-64"}}`,
		`{"info":null}`,
		`{"info":{"subdir":"linux-64","subdir":"noarch"},"packages":{}}`,
		`{"packages":[] }`,
		`{"packages.conda":{"demo-tool-0.3.0-pyh5ded981_0.conda":null}}`,
		`{"packages.conda":{"demo-tool-0.3.0-pyh5ded981_0.conda":{"version":"0.2.0"}}}`,
		`{"packages.conda":{"demo-tool-0.3.0-pyh5ded981_0.conda":{"version":"0.2.0","version":"0.3.0"}}}`,
		`{"packages.conda":{"demo-tool-0.3.0-pyh5ded981_0.conda":{}},"removed":["demo-tool-0.3.0-pyh5ded981_0.conda"]}`,
		`{"packages":{"demo-tool-0.3.0-pyh5ded981_0.conda":{}}}`,
		`{"packages.conda":{"demo-tool-0.3.0-pyh5ded981_0.conda":{},"demo-tool-0.3.0-pyh5ded981_0.conda":{}}}`,
		`{"packages.conda":{},"packages.conda":{}}`,
		`{"removed":[33]}`,
		"",
		`{}`,
		`{`,
		`{} {}`,
	} {
		if _, err := Inspect(context.Background(), client, artifact, Snapshot{Source: strings.NewReader(snapshot), Name: "invalid.json"}); err == nil {
			t.Errorf("accepted invalid index %s", snapshot)
		}
	}
}

func TestInspectLocalSnapshotExtensionsAbsenceAndRemoved(t *testing.T) {
	for _, tc := range []struct {
		name, extension, body, status, sha string
	}{
		{"conda", ".conda", `{"packages.conda":{"demo-tool-0.3.0-pyh5ded981_0.conda":{"name":"demo-tool","subdir":"noarch","version":"0.3.0","sha256":"` + digest + `"}}}`, Observed, digest},
		{"legacy", ".tar.bz2", `{"packages":{"demo-tool-0.3.0-pyh5ded981_0.tar.bz2":{}}}`, Observed, ""},
		{"similar version", ".conda", `{"packages.conda":{"demo-tool-0.30.0-pyh5ded981_0.conda":{}}}`, NotSeen, ""},
		{"empty package map", ".conda", `{"packages":{}}`, NotSeen, ""},
		{"removed", ".conda", `{"packages.conda":{},"removed":["demo-tool-0.3.0-pyh5ded981_0.conda"]}`, NotSeen, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := artifact
			target.Filename = strings.TrimSuffix(target.Filename, ".conda") + tc.extension
			got, err := (Snapshot{Source: strings.NewReader(tc.body)}).inspect(target)
			if err != nil || got.Status != tc.status || got.SHA256 != tc.sha || got.Snapshot != "repodata.json" {
				t.Fatalf("observation=%+v, error=%v", got, err)
			}
			if tc.name == "removed" && !strings.Contains(got.Detail, "listed as removed") {
				t.Errorf("removed record detail lost: %s", got.Detail)
			}
		})
	}
}

func TestInspectLocalKeepsLiveObservationsUnchecked(t *testing.T) {
	target := artifact
	target.Label = "main"
	snapshot := `{"packages.conda":{}}` + "\n "
	receipt, err := InspectLocal(target, Snapshot{Source: strings.NewReader(snapshot), Name: "sample.json"})
	if err != nil || receipt.Registry.Status != Unchecked || receipt.Channel.Status != Unchecked ||
		receipt.LabelChannel == nil || receipt.LabelChannel.Status != Unchecked || receipt.Channel.URL != "" ||
		receipt.Registry.ObservedAt != "" || receipt.Index.Status != NotSeen ||
		receipt.Index.SnapshotSHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(snapshot))) {
		t.Fatalf("receipt=%+v, error=%v", receipt, err)
	}
	if _, err := InspectLocal(target, Snapshot{}); err == nil {
		t.Fatal("accepted nil local snapshot")
	}
}
