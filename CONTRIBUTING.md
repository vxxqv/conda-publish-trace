# Contributing

Use Go 1.24 or newer and run `go test ./...` from the repository root. CLI tests simulate public responses without contacting a server. Use a small synthetic repodata file to test a different index outcome.

To test the viewer, install Playwright for Python and run the browser suite.

```sh
python -m pip install playwright==1.65.2
python -m playwright install chromium
python -B -m unittest discover -s tests/browser -v
```

When reporting a live discrepancy, share the exact public package coordinates and a sanitized receipt with its UTC times. Include the expected and observed stage. Remove any private snapshot names before posting. Report security concerns through the [security policy](SECURITY.md).

## Release citation

Update `CITATION.cff` before staging a release. Its top-level `version` must match the CLI and the staging version. Reserve an exact-version archive DOI before tagging if the release will cite that DOI.

```sh
python scripts/verify_citation_version.py CITATION.cff v0.2.0
```

Use the version being staged in the command. The staging workflow runs the same check before building packages.
