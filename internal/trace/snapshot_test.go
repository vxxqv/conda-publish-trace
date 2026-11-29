package trace

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

const compressedFixture = "QlpoOTFBWSZTWSQE5UQAACgbgBAHanAAAL/v3iogAEhqm1AD01DI9Q9Q00EU0bQnpMQZA0PTU6ezphLCX5juQpORIwpwisAIkJdpNVxDejk2MeVu8RrMIEoDE7ELQRnTsiWutENQDeFvxdyRThQkCQE5UQA="
const compressedWhitespace = "QlpoOTFBWSZTWfI5l2EAAApQAIAEQAAACCAAMMwFU2piCgPF3JFOFCQ8jmXYQA=="

func decodeCompressedFixture(t *testing.T, encoded string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCompressedSnapshotUsesExactFileDigest(t *testing.T) {
	archive := decodeCompressedFixture(t, compressedFixture)
	// A concatenated bzip2 member contains only JSON trailing whitespace.
	archive = append(archive, decodeCompressedFixture(t, compressedWhitespace)...)
	index, err := (Snapshot{Source: bytes.NewReader(archive), Name: "repodata.json.bz2"}).inspect(artifact)
	if err != nil || index.Status != Observed || index.Snapshot != "repodata.json.bz2" ||
		index.SnapshotSHA256 != fmt.Sprintf("%x", sha256.Sum256(archive)) {
		t.Fatalf("got %+v, %v", index, err)
	}
}

func TestCompressedSnapshotRejectsIncompleteInputAndEnforcesBothLimits(t *testing.T) {
	archive := decodeCompressedFixture(t, compressedFixture)
	whitespace := decodeCompressedFixture(t, compressedWhitespace)
	for _, test := range []struct {
		name  string
		input []byte
		limit int64
		error string
	}{
		{"truncated trailer", archive[:len(archive)-4], 512, "complete index"},
		{"extra raw bytes", append(bytes.Clone(archive), 'b', 'a', 'd'), 512, "complete index"},
		{"raw limit", archive, int64(len(archive) - 1), "snapshot file exceeds"},
		{"decoded limit", append(bytes.Clone(archive), whitespace...), 512, "decoded repodata exceeds"},
	} {
		t.Run(test.name, func(t *testing.T) {
			snapshot := Snapshot{Source: bytes.NewReader(test.input), Name: "repodata.json.bz2", MaxBytes: test.limit}
			index, err := snapshot.inspect(artifact)
			if err == nil || !strings.Contains(err.Error(), test.error) || index.Status != "" {
				t.Fatalf("got %+v, wanted error with %q, got %v", index, test.error, err)
			}
		})
	}
}
