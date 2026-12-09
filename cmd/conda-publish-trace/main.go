package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/vxxqv/conda-publish-trace/internal/trace"
)

const toolVersion = "0.2.1"
const maxSnapshotMiB = 1024

var stages = []string{"registry", "channel", "label", "index"}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, nil)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, output, diagnostics io.Writer, client *http.Client) int {
	if len(args) == 1 && args[0] == "version" {
		if _, err := fmt.Fprintf(output, "conda-publish-trace %s\n", toolVersion); err != nil {
			fmt.Fprintln(diagnostics, "Could not write the tool version.")
			return 2
		}
		return 0
	}

	flags := flag.NewFlagSet("conda-publish-trace", flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	var target trace.Target
	flags.StringVar(&target.Channel, "channel", "", "public Anaconda.org channel owner")
	flags.StringVar(&target.Package, "package", "", "Conda package name")
	flags.StringVar(&target.Version, "version", "", "version of the package build")
	flags.StringVar(&target.Subdir, "subdir", "", "channel subdirectory, such as noarch")
	flags.StringVar(&target.Filename, "file", "", "exact .conda or .tar.bz2 filename")
	flags.StringVar(&target.Label, "label", "", "also check the explicit label URL")
	indexPath := flags.String("index", "", "local repodata snapshot (.json or .json.bz2)")
	indexMaxMiB := flags.Int("index-max-mib", trace.DefaultSnapshotMiB, "limit for the input file and decoded repodata, in MiB (1 to 1024)")
	indexOnly := flags.Bool("index-only", false, "check only the supplied snapshot, without network calls")
	format := flags.String("format", "text", "report format: text or json")
	require := flags.String("require", "", "comma-separated required observations: registry,channel,label,index")
	timeout := flags.Duration("timeout", 40*time.Second, "overall time limit for live requests")
	flags.Usage = func() {
		fmt.Fprintln(diagnostics, "Usage: conda-publish-trace --channel OWNER --package NAME --version VERSION --subdir SUBDIR --file FILENAME [options]")
		flags.PrintDefaults()
		fmt.Fprintln(diagnostics, "Use 'conda-publish-trace version' to print the CLI version.")
	}
	if len(args) == 0 {
		flags.Usage()
		return 2
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	var err error
	var required []string
	switch {
	case flags.NArg() > 0:
		err = fmt.Errorf("unexpected positional argument")
	case *format != "text" && *format != "json":
		err = fmt.Errorf("--format must be text or json")
	case *indexOnly && *indexPath == "":
		err = fmt.Errorf("--index-only requires --index")
	case *indexMaxMiB < 1 || *indexMaxMiB > maxSnapshotMiB:
		err = fmt.Errorf("--index-max-mib must be between 1 and %d", maxSnapshotMiB)
	case *indexMaxMiB != trace.DefaultSnapshotMiB && *indexPath == "":
		err = fmt.Errorf("--index-max-mib requires --index")
	case *timeout <= 0:
		err = fmt.Errorf("--timeout must be positive")
	default:
		required, err = requiredStages(*require, *indexOnly, target.Label != "", *indexPath != "")
	}
	if err != nil {
		fmt.Fprintln(diagnostics, err)
		return 2
	}

	var snapshot trace.Snapshot
	if *indexPath != "" {
		info, err := os.Stat(*indexPath)
		if err != nil || !info.Mode().IsRegular() {
			fmt.Fprintln(diagnostics, "Could not open the snapshot as a regular file.")
			return 2
		}
		file, err := os.Open(*indexPath)
		if err != nil {
			fmt.Fprintln(diagnostics, "Could not read the snapshot.")
			return 2
		}
		defer file.Close()
		snapshot = trace.Snapshot{Source: file, Name: filepath.Base(*indexPath), MaxBytes: int64(*indexMaxMiB) << 20}
	}

	var receipt trace.Receipt
	if *indexOnly {
		receipt, err = trace.InspectLocal(target, snapshot)
	} else {
		ctx, cancel := context.WithTimeout(ctx, *timeout)
		defer cancel()
		receipt, err = trace.Inspect(ctx, client, target, snapshot)
	}
	if err != nil {
		fmt.Fprintln(diagnostics, err)
		return 2
	}
	if err := writeReport(output, receipt, *format); err != nil {
		fmt.Fprintln(diagnostics, "Could not write the receipt.")
		return 2
	}
	return gate(receipt, required)
}

func requiredStages(input string, indexOnly, labeled, indexed bool) ([]string, error) {
	if input == "" {
		return nil, nil
	}
	var required []string
	seen := make(map[string]bool)
	for _, value := range strings.Split(input, ",") {
		stage := strings.TrimSpace(value)
		switch stage {
		case "registry", "channel":
			if indexOnly {
				return nil, fmt.Errorf("--require %s is unavailable with --index-only", stage)
			}
		case "label":
			if !labeled || indexOnly {
				return nil, fmt.Errorf("--require label needs a live --label probe")
			}
		case "index":
			if !indexed {
				return nil, fmt.Errorf("--require index needs --index")
			}
		default:
			return nil, fmt.Errorf("--require accepts registry, channel, label, and index")
		}
		if seen[stage] {
			return nil, fmt.Errorf("--require repeats %s", stage)
		}
		seen[stage] = true
		required = append(required, stage)
	}
	return required, nil
}

func stageObservations(receipt trace.Receipt) map[string]*trace.Observation {
	return map[string]*trace.Observation{
		"registry": &receipt.Registry, "channel": &receipt.Channel, "label": receipt.LabelChannel, "index": &receipt.Index,
	}
}

func gate(receipt trace.Receipt, required []string) int {
	observations := stageObservations(receipt)
	code := 0
	for _, name := range required {
		observation := observations[name]
		if observation == nil {
			return 2
		}
		switch observation.Status {
		case trace.Observed:
		case trace.NotSeen:
			code = 1
		default:
			return 2
		}
	}
	return code
}

func writeReport(output io.Writer, receipt trace.Receipt, format string) error {
	if format == "json" {
		encoder := json.NewEncoder(output)
		encoder.SetIndent("", "  ")
		return encoder.Encode(receipt)
	}
	var report strings.Builder
	target := receipt.Target
	fmt.Fprintf(&report, "%s/%s %s (%s)\n%s\n", target.Channel, target.Package, target.Version, target.Subdir, target.Filename)
	observations := stageObservations(receipt)
	for _, name := range stages {
		item := observations[name]
		if item == nil {
			continue
		}
		fmt.Fprintf(&report, "\n%s: %s", name, item.Status)
		if item.HTTPStatus != 0 {
			fmt.Fprintf(&report, " (HTTP %d)", item.HTTPStatus)
		}
		fmt.Fprintf(&report, "\n  %s\n", item.Detail)
		for _, value := range []struct{ label, value string }{
			{"URL", item.URL}, {"UTC", item.ObservedAt}, {"Labels", strings.Join(item.Labels, ", ")},
			{"Uploaded UTC", item.UploadedAt}, {"Package SHA-256", item.SHA256}, {"Snapshot", item.Snapshot},
			{"Snapshot SHA-256", item.SnapshotSHA256}, {"CF-Cache-Status", item.CacheStatus},
		} {
			if value.value != "" {
				fmt.Fprintf(&report, "  %s: %q\n", value.label, value.value)
			}
		}
		if item.CacheAgeSeconds != nil {
			fmt.Fprintf(&report, "  Age: %d s\n", *item.CacheAgeSeconds)
		}
	}
	_, err := io.WriteString(output, report.String())
	return err
}
