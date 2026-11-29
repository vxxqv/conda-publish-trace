package trace

import (
	"bytes"
	"compress/bzip2"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const MaxSnapshotBytes = 256 << 20

type snapshotMatch struct {
	found   bool
	removed bool
	sha256  string
}

func inspectSnapshot(source io.Reader, name string, target Target) (Observation, error) {
	return inspectBoundedSnapshot(source, name, target, MaxSnapshotBytes)
}

func inspectBoundedSnapshot(source io.Reader, name string, target Target, maxBytes int64) (Observation, error) {
	if name == "" {
		name = "repodata.json"
	}
	fileBytes := &io.LimitedReader{R: source, N: maxBytes + 1}
	digest := sha256.New()
	decoded := io.TeeReader(fileBytes, digest)
	if strings.HasSuffix(strings.ToLower(name), ".bz2") {
		decoded = bzip2.NewReader(decoded)
	}
	jsonBytes := &io.LimitedReader{R: decoded, N: maxBytes + 1}
	match, err := readSnapshot(json.NewDecoder(jsonBytes), target)
	if fileBytes.N == 0 {
		return Observation{}, fmt.Errorf("snapshot file exceeds %d bytes", maxBytes)
	}
	if jsonBytes.N == 0 {
		return Observation{}, fmt.Errorf("decoded repodata exceeds %d bytes", maxBytes)
	}
	if err != nil {
		return Observation{}, err
	}
	result := Observation{Status: NotSeen, Snapshot: name, SnapshotSHA256: hex.EncodeToString(digest.Sum(nil)),
		Detail: "The exact filename was not present in this snapshot."}
	if match.removed {
		result.Detail = "The exact filename was listed as removed in this snapshot."
	} else if match.found {
		result.Status = Observed
		result.Detail = "The exact filename was present in this snapshot."
		result.SHA256 = match.sha256
	}
	return result, nil
}

func readSnapshot(decoder *json.Decoder, target Target) (snapshotMatch, error) {
	var match snapshotMatch
	if err := delimiter(decoder, '{'); err != nil {
		return match, err
	}
	sections := make(map[string]bool)
	var ignored json.RawMessage
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return match, err
		}
		section := token.(string)
		if sections[section] {
			return match, fmt.Errorf("duplicate top-level field")
		}
		sections[section] = true
		switch section {
		case "info":
			err = readSnapshotInfo(decoder, target.Subdir)
		case "packages", "packages.conda":
			err = readSnapshotPackages(decoder, section, target, &match)
		case "removed":
			err = readRemoved(decoder, target.Filename, &match)
		default:
			err = decoder.Decode(&ignored)
		}
		if err != nil {
			return match, fmt.Errorf("invalid index section: %w", err)
		}
	}
	if err := delimiter(decoder, '}'); err != nil {
		return match, fmt.Errorf("incomplete index object: %w", err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return match, fmt.Errorf("expected one complete index object")
	}
	if !sections["packages"] && !sections["packages.conda"] {
		return match, fmt.Errorf("expected at least one repodata package map")
	}
	if match.found && match.removed {
		return match, fmt.Errorf("the exact filename is both present and listed as removed")
	}
	return match, nil
}

func delimiter(decoder *json.Decoder, want json.Delim) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token != want {
		return fmt.Errorf("expected %q", want)
	}
	return nil
}

func readSnapshotInfo(decoder *json.Decoder, subdir string) error {
	var encoded json.RawMessage
	if err := decoder.Decode(&encoded); err != nil {
		return fmt.Errorf("info must be an object")
	}
	info, err := uniqueObject(encoded)
	if err != nil {
		return fmt.Errorf("invalid info object: %w", err)
	}
	if raw, ok := info["subdir"]; ok {
		var declared string
		if err := json.Unmarshal(raw, &declared); err != nil || declared != subdir {
			return fmt.Errorf("info.subdir must match the requested subdirectory")
		}
	}
	return nil
}

func readSnapshotPackages(decoder *json.Decoder, section string, target Target, match *snapshotMatch) error {
	if err := delimiter(decoder, '{'); err != nil {
		return err
	}
	var data json.RawMessage
	for decoder.More() {
		name, err := decoder.Token()
		if err != nil {
			return err
		}
		if err := decoder.Decode(&data); err != nil {
			return err
		}
		if name != target.Filename {
			continue
		}
		expectedSection := "packages"
		if strings.HasSuffix(target.Filename, ".conda") {
			expectedSection = "packages.conda"
		}
		if match.found || section != expectedSection {
			return fmt.Errorf("the exact filename is duplicated or in the wrong package section")
		}
		var record struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Subdir  string `json:"subdir"`
			SHA256  string `json:"sha256"`
		}
		if _, err := uniqueObject(data); err != nil || json.Unmarshal(data, &record) != nil ||
			(record.Name != "" && record.Name != target.Package) ||
			(record.Version != "" && record.Version != target.Version) ||
			(record.Subdir != "" && record.Subdir != target.Subdir) || !validDigest(record.SHA256) {
			return fmt.Errorf("the exact filename has inconsistent package metadata")
		}
		match.found = true
		match.sha256 = strings.ToLower(record.SHA256)
	}
	return delimiter(decoder, '}')
}

func uniqueObject(data []byte) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := delimiter(decoder, '{'); err != nil {
		return nil, err
	}
	record := make(map[string]json.RawMessage)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key := token.(string)
		if _, found := record[key]; found {
			return nil, fmt.Errorf("duplicate field")
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		record[key] = value
	}
	if err := delimiter(decoder, '}'); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("expected one complete object")
	}
	return record, nil
}

func readRemoved(decoder *json.Decoder, target string, match *snapshotMatch) error {
	if err := delimiter(decoder, '['); err != nil {
		return err
	}
	for decoder.More() {
		var name string
		if err := decoder.Decode(&name); err != nil || name == "" {
			return fmt.Errorf("removed must contain filenames")
		}
		if name == target {
			match.removed = true
		}
	}
	return delimiter(decoder, ']')
}
