# Three observations of the same Conda build

Table Contract Check 0.4.0 had already been published when its canonical download URL returned a 404. The registry still listed the exact file under `main`. The [historical capture in the browser](https://vxxqv.github.io/conda-publish-trace/#table-contract-check) preserves the discrepancy.

On November 29, 2026 at 22:45 UTC, an independent probe made two metadata GET requests and four HEAD requests from one Windows client. It followed no redirects and downloaded no package bodies or indexes. The older build is a comparison for the same package and platform. [Selected public response fields](../examples/table-contract-check-observations.json)

| Exact build | Registry GET | Canonical HEAD | Explicit `main` HEAD |
| --- | --- | --- | --- |
| `table-contract-check-0.3.0-pyh5ded981_0.conda` | 200 | 200, `HIT` | 200, `DYNAMIC` |
| `table-contract-check-0.4.0-pyh5ded981_0.conda` | 200 | 404, `HIT`, age 179 seconds | 200, `DYNAMIC` |

Anaconda documents that the unlabelled download URL selects `main`. The two URLs still produced different responses to this client. Cloudflare's `HIT` indicates the response was served from cache. The evidence is specific to those requests, and the index stage remains unchecked because the probe did not read repodata. [Anaconda label documentation](https://www.anaconda.com/docs/anaconda-org/maintainer-guide/labels) · [Cloudflare response definitions](https://developers.cloudflare.com/cache/concepts/cache-responses/)

To record a later observation, run the command below and open the output in the viewer alongside the historic capture. Use the respective observation times when reporting the result. For an install check, use Conda in a disposable environment with the requested channels and platform. [Conda package search](https://docs.conda.io/projects/conda/en/stable/commands/search.html)

```sh
conda-publish-trace --channel conda-forge --package table-contract-check --version 0.4.0 --subdir noarch --file table-contract-check-0.4.0-pyh5ded981_0.conda --label main --format json > later-receipt.json
```
