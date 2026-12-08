# Changelog

## 0.2.1

- Check the top-level citation version before staging release binaries.
- Document the release preflight and pin the hosted observation job to the verified 0.2.0 binary.

## 0.2.0

- Inspect local bzip2-compressed repodata directly and keep the checksum of the supplied file bytes.
- Set a bounded size limit with `--index-max-mib` for larger trusted snapshots. The default remains 256 MiB.
- Exercise plain, compressed, truncated, and oversized inputs on every native release runner.

## 0.1.0

- Check the public Anaconda file record, canonical channel URL and optional label URL for the same build. Record each response independently, with UTC times and any recognized cache headers.
- Check exact filename membership against saved repodata. Offline mode leaves the live stages unchecked and records the supplied snapshot's SHA-256.
- Require selected observations in CI while retaining the JSON receipt on a finding. The browser opens and compares receipts on your device.
- Include the historical Table Contract Check 0.4.0 discrepancy as a worked example alongside two synthetic receipts.
