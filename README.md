# Conda Publish Trace

[![CI](https://github.com/vxxqv/conda-publish-trace/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/vxxqv/conda-publish-trace/actions/workflows/ci.yml) [![Zenodo DOI](https://zenodo.org/badge/DOI/10.5281/zenodo.24665128.svg)](https://doi.org/10.5281/zenodo.24665128)

Check where an exact Conda build is visible after publication. One receipt shows the Anaconda.org file record, the canonical and optional labelled channel paths, and membership in a saved index. Each observation has its own outcome.

[Browser receipt viewer](https://vxxqv.github.io/conda-publish-trace/) · [Open the dated Table Contract Check capture](https://vxxqv.github.io/conda-publish-trace/#table-contract-check) · [Receipt reference](docs/receipts.md)

Anaconda.org listed Table Contract Check 0.4.0 while the canonical URL returned a cached `404`. The explicit `main` URL returned `200` to the same client. The receipt preserves the paths, response codes, times and cache headers.

## Check a published build

Download the binary for your platform from [GitHub Releases](https://github.com/vxxqv/conda-publish-trace/releases/latest) and put it on your path. The example checks the published [Table Contract Check 0.3.0 build](https://anaconda.org/conda-forge/table-contract-check/files).

With Go 1.24 or newer, you can also use `go install github.com/vxxqv/conda-publish-trace/cmd/conda-publish-trace@v0.1.0`.

```sh
conda-publish-trace --channel conda-forge --package table-contract-check --version 0.3.0 --subdir noarch --file table-contract-check-0.3.0-pyh5ded981_0.conda --label main --format json
```

Use the filename, version and subdir from the package’s Files page. The command makes one metadata request and one header request per selected channel path. Omit `--format json` for a plain-text receipt. The browser can open a local receipt and compare two observations of the same build and label. It processes pasted text and files on your device.

## Compare a saved index

Add `--index PATH` to check a `repodata.json` or `repodata.json.bz2` snapshot you already have. Use the snapshot from the subdir and label you want to inspect. For an offline example, run this command from the source repository.

```sh
conda-publish-trace --channel conda-forge --package table-contract-check --version 0.3.0 --subdir noarch --file table-contract-check-0.3.0-pyh5ded981_0.conda --index examples/table-contract-check.sample-repodata.json --index-only --require index --format json
```

The example index is synthetic. Its receipt contains the snapshot filename and SHA-256 and leaves the live checks unchecked. With a `.bz2` file, that hash is the SHA-256 of the downloaded compressed bytes.

| Status | Meaning |
| --- | --- |
| `observed` | This check found positive evidence for the exact build. |
| `not_seen` | This endpoint or snapshot did not show the exact build. |
| `unavailable` | A request or response failure prevented a finding. |
| `unchecked` | A check was omitted, such as the index check when no snapshot was supplied. |

The default command exits `0` when it writes a valid receipt. With `--require channel,index`, the command writes the receipt and exits `1` when a required stage reports `not_seen`, or `2` when a required stage is unavailable. Input and output errors also exit `2`. Use a requirement only for the particular evidence your workflow needs.

A successful header response is evidence about that endpoint at the recorded time. Use Conda to test whether an environment can solve or install the build.

## Build from source

Use Go 1.24 or later from a clone of the repository.

```sh
go build ./cmd/conda-publish-trace
go test ./...
```

To run the viewer locally, run `python -m http.server --directory site 8000` and open `http://localhost:8000/`.

To capture the public endpoints from a hosted runner, use the [manual GitHub Actions workflow](docs/github-actions.md).

## License

[MIT](LICENSE)
