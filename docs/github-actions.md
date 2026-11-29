# Observe a build from GitHub Actions

Run the [manual observation workflow](https://github.com/vxxqv/conda-publish-trace/actions/workflows/observe.yml) from this repository, or copy [observe.yml](../.github/workflows/observe.yml) to `.github/workflows/` in your own repository. It uses the exact packaged Linux x86-64 release and needs no Anaconda credentials.

Choose **Run workflow** on your default branch and enter public package coordinates from Anaconda.org. Keep the optional requirement set to `none` for an observation. Choose `registry`, `channel`, or `label` if that stage must see the build. The `label` requirement needs an explicit label. For a repository whose default branch has a different name, change the workflow's `main` branch condition to that branch.

The job summary lists outcome labels. Download `public-build-observation` to inspect the timestamped JSON, then open it in the [browser viewer](https://vxxqv.github.io/conda-publish-trace/). The workflow saves the receipt before applying the optional failing exit. A missing required stage exits `1`. An unavailable required stage exits `2` with a receipt. An invalid request also exits `2` and reports its input error in the log.

The artifact contains the public package coordinates and the response evidence from the hosted runner. Actions keeps it for up to seven days. This starter checks public endpoints. Use the [offline index example](../README.md#compare-a-saved-index) if you have a local repodata snapshot.
