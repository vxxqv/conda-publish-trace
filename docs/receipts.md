# Read a Conda publication receipt

## What each check observes

| Check | Source | How to interpret it |
| --- | --- | --- |
| Registry | Public Anaconda.org distribution API for the exact version, subdir, and filename | A matching file record may include labels, a checksum, or upload time. |
| Channel | HTTP `HEAD` at `https://conda.anaconda.org/OWNER/SUBDIR/FILENAME` | The canonical URL’s response at check time. Conda interprets an unlabelled channel path as the `main` label. [Channel identifiers](https://conda.org/learn/specifications/channels/channel-identifiers/) |
| Label | HTTP `HEAD` at `https://conda.anaconda.org/OWNER/label/LABEL/SUBDIR/FILENAME` when you supply `--label` | The response from that label-specific URL. |
| Index | The local file passed with `--index PATH` | Exact filename membership in the corresponding package map, or an explicit entry in `removed`. |

Live checks use UTC observation times. When supplied by the service, the channel stages record the HTTP `Age` and recognized `CF-Cache-Status` values. A cached response describes the response you received. The headers do not establish the state of the origin or when another client will see the same response. [Cloudflare cache response definitions](https://developers.cloudflare.com/cache/concepts/cache-responses/) · [HTTP caching](https://www.rfc-editor.org/rfc/rfc9111.html#name-calculating-age)

The index result describes the supplied file, whose source and age are yours to establish. A missing entry in a filtered index such as `current_repodata.json` describes only that subset. Check the full index for the intended subdir and label when membership matters. [CEP 36 repodata specification](https://conda.org/learn/ceps/cep-0036/)

## Use a local snapshot

From a clone of the repository, append `--index examples/table-contract-check.sample-repodata.json` to the [README example](../README.md#check-a-published-build). The sample uses the real filename in a synthetic index. Its `observed` index result applies to that example file.

The CLI accepts JSON and bzip2-compressed `.json.bz2` snapshots. It reads the compressed file directly. The default limit is 256 MiB for both the supplied file and decoded JSON. For a larger trusted snapshot, set `--index-max-mib` to a value from 1 to 1024, for example `--index-max-mib 512`. A result from a filtered snapshot applies only to that subset.

For example, save the public conda-forge `noarch` index and look for one exact build. Record the URL and retrieval time with the resulting receipt if you share it.

```sh
curl --fail --location --output repodata.json.bz2 https://conda.anaconda.org/conda-forge/noarch/repodata.json.bz2
conda-publish-trace --channel conda-forge --package table-contract-check --version 0.3.0 --subdir noarch --file table-contract-check-0.3.0-pyh5ded981_0.conda --index repodata.json.bz2 --index-only --require index --format json
```

It checks `packages.conda` for `.conda` files and `packages` for `.tar.bz2` files. A filename listed in `removed` is reported as `not_seen` in that snapshot. CEP 36 allows its direct URL to remain accessible. A conflicting active and removed entry, a missing package map, a corrupt stream, invalid JSON, or a mismatched `info.subdir` is an input error with exit code `2`. [CEP 36 schema](https://conda.org/learn/ceps/cep-0036/#schema)

The `sha256` field on the registry or index stage describes the digest that source reported for the package. `snapshotSHA256` identifies the exact supplied file bytes, including compression for a `.bz2` snapshot and formatting for plain JSON. The CLI reads the snapshot without sending it over the network. Its receipt includes the basename, so review the receipt before sharing.

## Compare observations

If the registry has a record and the download URL has a different result, share both observations with their timestamps. A later receipt can show how the same endpoints responded at another time. In the browser, open the later receipt with the **Compare** control after loading the first one. Both receipts must refer to the same exact build and optional label. [Worked example](table-contract-check-case.md)

The [JSON schema](../schemas/receipt-v1.schema.json) describes the output structure. The presence of a checksum in a receipt records the source's claim. Compare against independently fetched package bytes if your question is about file integrity.
