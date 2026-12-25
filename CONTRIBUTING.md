# Contributing

You need [Go](https://go.dev/dl/) and [just](https://just.systems). Run `just` to list the recipes.

```sh
just build   # builds ./birdcp
just check   # tests, linters and the other checks
just fmt     # formats the code
```

Open an issue before a large change. For each pull request:

- Write the title as a [Conventional Commit](https://www.conventionalcommits.org), such as `fix: keep the file extension`.
- Update the README, `docs/` and `skills/birdcp/SKILL.md` when the change makes them wrong or incomplete.
- Add a line under `[Unreleased]` in `CHANGELOG.md` when users can notice the change.
- Record a lasting technical decision as a new file in `docs/adr/`.

birdcp uses the Go standard library only. A new dependency needs a good reason.

## Release

Versions follow [Semantic Versioning](https://semver.org). Before `1.0.0`, a minor version can contain breaking changes.

1. Run `just release-pr 0.1.0`. It moves the `[Unreleased]` notes to the new version and opens a pull request.
2. Merge the pull request when CI passes.
3. Run `just release-tag 0.1.0`. It waits until CI passes on `main`, on Linux and macOS, then tags it. The tag starts the release workflow.
4. When the release is published, update `Formula/birdcp.rb` in the [Homebrew tap](https://github.com/paolomainardi/homebrew-tap) with the new version and the checksums from `checksums.txt`, in a pull request there.

The workflow checks that CI passed on `main` for the tagged commit, then builds the archives, their checksums and SBOMs. It records their provenance and publishes the release with the notes from the changelog. Then it moves the `stable` branch to the release, for tools that follow it, such as skill catalogs. It stops when that is not the case, when the tag is not on `main`, or when the changelog has no notes for the version.

A published version is never replaced. To fix one, release the next patch version.
