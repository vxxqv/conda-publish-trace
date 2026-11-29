# Contributing

Use Go 1.24 or newer and run `go test ./...` from the repository root. CLI tests simulate public responses without contacting a server. Use a small synthetic repodata file to test a different index outcome.

To test the viewer, install Playwright for Python and run the browser suite.

```sh
python -m pip install playwright==1.65.2
python -m playwright install chromium
python -B -m unittest discover -s tests/browser -v
```

When reporting a live discrepancy, share the exact public package coordinates and a sanitized receipt with its UTC times. Include the expected and observed stage. Remove any private snapshot names before posting. Report security concerns through the [security policy](SECURITY.md).
