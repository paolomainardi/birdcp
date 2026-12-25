# Changelog

This file follows [Keep a Changelog](https://keepachangelog.com/en/2.0.0/), and versions follow [Semantic Versioning](https://semver.org).

## [Unreleased]

## [0.1.0] - 2026-12-25

### Added

- `birdcp login` signs in to NetBird and saves the list of your own devices.
- `birdcp devices` lists your devices.
- `birdcp <file>... <device>:` copies files, or folders with `-r`, to one of your devices.
- A file of 1 MiB or more that is interrupted continues where it stopped when it is copied again.
- `birdcp receive` receives files from your own devices.
- `birdcp service` runs the receiver in the background on Linux and macOS.
- `birdcp completion` prints the completion script for bash, fish and zsh.
- `birdcp skill` prints a skill that teaches AI coding agents to use birdcp, and `birdcp skill install` installs it.

[Unreleased]: https://github.com/paolomainardi/birdcp/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/paolomainardi/birdcp/releases/tag/v0.1.0
