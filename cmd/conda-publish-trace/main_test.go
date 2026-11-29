package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vxxqv/conda-publish-trace/internal/trace"
)

var options = []string{
	"--channel", "conda-forge", "--package", "demo-tool", "--version", "2.0", "--subdir", "noarch",
	"--file", "demo-tool-2.0-build_1.conda",
}

type mockTransport func(*http.Request) (*http.Response, error)

func (mock mockTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return mock(request)
}

func invoke(args []string, client *http.Client) (int, string, string) {
	var output, diagnostics bytes.Buffer
	code := run(context.Background(), args, &output, &diagnostics, client)
	return code, output.String(), diagnostics.String()
}

func TestIndexOnlyIsRepeatableAndReportsTheSnapshotWithoutDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index with spaces.json")
	if err := os.WriteFile(path, []byte(`{"info":{"subdir":"noarch"},"packages.conda":{"demo-tool-2.0-build_1.conda":{"version":"2.0"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: mockTransport(func(request *http.Request) (*http.Response, error) {
		t.Fatalf("index-only unexpectedly requested %s", request.URL)
		return nil, nil
	})}
	args := append(append([]string{}, options...), "--label", "main", "--index", path, "--index-only", "--require", "index", "--format", "json")
	code, output, diagnostics := invoke(args, client)
	var receipt trace.Receipt
	if err := json.Unmarshal([]byte(output), &receipt); err != nil {
		t.Fatal(err)
	}
	if code != 0 || diagnostics != "" || receipt.Index.Status != trace.Observed || receipt.Index.Snapshot != "index with spaces.json" ||
		len(receipt.Index.SnapshotSHA256) != 64 || receipt.Registry.Status != trace.Unchecked || receipt.LabelChannel.Status != trace.Unchecked {
		t.Fatalf("exit=%d, stdout=%s, stderr=%s", code, output, diagnostics)
	}
	if strings.Contains(output, filepath.Dir(path)) {
		t.Fatal("receipt exposed a local directory")
	}
	if code, again, diagnostics := invoke(args, client); code != 0 || output != again || diagnostics != "" {
		t.Fatal("repeat offline audit changed")
	}
}

func TestRequiredStagesKeepEvidenceOnFailure(t *testing.T) {
	for _, example := range []struct {
		name, required string
		want           int
	}{
		{"observational", "", 0}, {"seen", "registry", 0}, {"missing", "channel", 1},
		{"unavailable", "label", 2}, {"error exceeds missing", "channel,label", 2},
	} {
		t.Run(example.name, func(t *testing.T) {
			client := &http.Client{Transport: mockTransport(func(request *http.Request) (*http.Response, error) {
				code, body := 200, `{"basename":"noarch/demo-tool-2.0-build_1.conda","version":"2.0"}`
				if request.Method == http.MethodHead {
					code, body = 404, ""
					if strings.Contains(request.URL.Path, "/label/") {
						return nil, errors.New("simulated connection error")
					}
				}
				return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			args := append(append([]string{}, options...), "--label", "main", "--format", "json", "--require", example.required)
			code, output, diagnostics := invoke(args, client)
			if code != example.want || diagnostics != "" || !strings.Contains(output, `"not_seen"`) || !strings.Contains(output, `"unavailable"`) {
				t.Fatalf("exit=%d, stdout=%s, stderr=%s", code, output, diagnostics)
			}
		})
	}
}

func TestArgumentErrorsStopBeforeNetwork(t *testing.T) {
	for _, extras := range [][]string{
		{"--timeout", "0s"}, {"--index-only"}, {"--require", "channel,channel"}, {"--require", "index"},
		{"--index-max-mib", "0"}, {"--index-max-mib", "1025"}, {"--index-max-mib", "512"},
		{"--require", "label"}, {"--format", "other"}, {"extra"}, {"--subdir", "../../other"},
	} {
		args := append(append([]string{}, options...), extras...)
		client := &http.Client{Transport: mockTransport(func(request *http.Request) (*http.Response, error) {
			t.Fatalf("invalid inputs made a request: %s", request.URL)
			return nil, nil
		})}
		code, output, diagnostics := invoke(args, client)
		if code != 2 || output != "" || diagnostics == "" {
			t.Fatalf("arguments=%v, exit=%d, stdout=%s, stderr=%s", extras, code, output, diagnostics)
		}
	}
}

func TestVersionAndHelp(t *testing.T) {
	if code, output, diagnostic := invoke([]string{"version"}, nil); code != 0 || diagnostic != "" || output != "conda-publish-trace "+toolVersion+"\n" {
		t.Fatal("wrong version or exit code")
	}
	if code, output, help := invoke([]string{"--help"}, nil); code != 0 || output != "" || !strings.Contains(help, "-require") {
		t.Fatal("wrong help or exit code")
	}
}
