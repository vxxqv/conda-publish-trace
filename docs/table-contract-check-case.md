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

## A later check of two saved indexes

On November 29, 2026, the same client saved two full `noarch` bzip2 indexes four minutes apart. The canonical snapshot contained the 0.3.0 build and lacked the 0.4.0 build. The explicit `main` snapshot contained both. A separate bzip2 scan and the CLI agreed on the exact filenames.

| Public snapshot | Retrieved (UTC) | Decoded bytes | 0.4.0 result | SHA-256 of compressed file |
| --- | --- | ---: | --- | --- |
| [Canonical `noarch`](https://conda.anaconda.org/conda-forge/noarch/repodata.json.bz2) | 23:25 | 198,258,982 | `not_seen` | `66c2a77eedcc125671d23a840cdb078b2c8a801c1d6f3342f79b8b69b60bcee8` |
| [Explicit `main` `noarch`](https://conda.anaconda.org/conda-forge/label/main/noarch/repodata.json.bz2) | 23:29 | 279,016,816 | `observed` | `940606f8b704623a9691d4c960cc4de7c94343c940652c45bc4d06af0fc66934` |

The explicit `main` file exceeded the default decoded size limit. Reading it with `--index-max-mib 512` returned the 0.4.0 package checksum `55f3f9dbad014d4a60608577f58743287a7152c40080c30a5d240ef7002c9368`. Both URLs serve changing snapshots. The earlier download probes and later index captures describe different observations. The index requests occurred four minutes apart, so the capture does not establish what caused the difference. [Replaying a saved index](receipts.md#use-a-local-snapshot)
