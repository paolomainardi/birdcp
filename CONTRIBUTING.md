# Contributing

You need [Go](https://go.dev/dl/) and [just](https://just.systems). Run `just` to list the recipes.

```sh
just build   # builds ./birddrop
just check   # tests, linters and the other checks
just fmt     # formats the code
```

Open an issue before a large change. For each pull request:

- Write the title as a [Conventional Commit](https://www.conventionalcommits.org), such as `fix: keep the file extension`.
- Add a line under `[Unreleased]` in `CHANGELOG.md` when users can notice the change.
- Record a lasting technical decision as a new file in `docs/adr/`.

birddrop uses the Go standard library only. A new dependency needs a good reason.

## Release

Versions follow [Semantic Versioning](https://semver.org). Before `1.0.0`, a minor version can contain breaking changes.

1. Run `just release-pr 0.1.0`. It moves the `[Unreleased]` notes to the new version and opens a pull request.
2. Merge the pull request when CI passes.
3. Run `just release-tag 0.1.0`. It tags `main`, and the tag starts the release workflow.

The workflow runs CI again, then builds the archives, their checksums and SBOMs. It records their provenance and publishes the release with the notes from the changelog. It stops when the tag is not on `main` or the changelog has no notes for the version.

A published version is never replaced. To fix one, release the next patch version.
