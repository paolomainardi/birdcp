<p align="center"><img src="assets/logo.svg" width="112" alt="birddrop logo: a drop-shaped bird landing in a tray"></p>

<h1 align="center">birddrop</h1>

<p align="center">Send files between your own <a href="https://netbird.io">NetBird</a> devices, from the command line.</p>

<p align="center">
  <a href="https://github.com/paolomainardi/birddrop/actions/workflows/ci.yml"><img src="https://github.com/paolomainardi/birddrop/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache 2.0"></a>
</p>

> [!WARNING]
> birddrop is experimental. Commands and the protocol can change between versions.

<p align="center"><img src="assets/screenshot.png" width="760" alt="birddrop devices lists five devices and shows which are ready. birddrop send delivers notes.txt and big.bin to home-desktop with a progress bar, and reports that missing.txt does not exist."></p>

The files land in `~/Downloads/birddrop` on the other device. You can [choose another directory](#use).

- Files go straight from one device to the other, through NetBird's encrypted tunnel.
- A device accepts files only from devices that belong to the same NetBird user.
- An existing file is never overwritten: a second `notes.pdf` becomes `notes (1).pdf`.
- No NetBird credential is stored on your devices.

## What you need

- Linux or macOS on both devices.
- NetBird connected on both, each enrolled with **your own user**. Devices enrolled with a setup key have no owner, so birddrop does not list them.
- A NetBird access policy that lets your devices reach each other on TCP port `44144`.
- In the NetBird dashboard, `Settings` > `Permissions` > `Restrict dashboard for regular users` turned **off**, unless you are an administrator. With it on, NetBird does not tell you which devices are yours.

## Install

Download the archive for your system from the [releases page](https://github.com/paolomainardi/birddrop/releases) and put `birddrop` in a directory of your `PATH`, such as `/usr/local/bin`.

Or build it with [Go](https://go.dev/dl/) 1.27 or later:

```sh
go install github.com/paolomainardi/birddrop/cmd/birddrop@latest
```

## Set up

Do this once on **each** device:

```sh
birddrop login             # signs in to NetBird and saves the list of your devices
birddrop service install   # receives files in the background
```

For completion of commands, device names and files, add the line for your shell to its startup file:

```sh
eval "$(birddrop completion bash)"   # ~/.bashrc
eval "$(birddrop completion zsh)"    # ~/.zshrc, after compinit
birddrop completion fish | source   # ~/.config/fish/config.fish
```

`birddrop login` prints a link. Open it in any browser, also on another device.

When you add a new device to NetBird, run `birddrop login` again on the others. Until then they refuse its files.

## Use

| Command                               | What it does                                 |
| ------------------------------------- | -------------------------------------------- |
| `birddrop devices`                    | Lists your devices and which are ready       |
| `birddrop send <device> <file>...`    | Sends one or more files                      |
| `birddrop receive`                    | Receives files until you press Ctrl+C        |
| `birddrop service install\|uninstall` | Starts or removes the background service      |

`receive` and `service install` take the same options:

- `-inbox <dir>` changes where files land, for example `birddrop service install -inbox ~/Desktop`.
- `-max-size <bytes>` refuses larger files.
- `-no-notify` turns off desktop notifications.
- `-port <port>` changes the port. Pass the same `-port` to `send`.

A part of a device name is enough when only one device matches: `birddrop send desk notes.pdf`. The NetBird IP works too.

To send a directory, make an archive of it first.

## If something goes wrong

- **`none of your devices is "desktop"`**: run `birddrop login` again on this device.
- **`the other device does not know this one`**: run `birddrop login` again on the receiving device.
- **`birddrop is not running on the other device`**: run `birddrop service install` there.
- **`the other device does not answer`**: check that it is on and that a NetBird access policy allows TCP port `44144`.
- **`this NetBird server does not offer device sign-in`** or **`sign-in discovery`** errors: your server uses its own identity provider. Pass it with `birddrop login -issuer <url> -client-id <id>`.

The log of the background service is in `journalctl --user -u birddrop` on Linux and `~/Library/Logs/birddrop.log` on macOS.

On Linux, user services stop when you log out. To keep receiving, run `loginctl enable-linger`.

## How it stays safe

`birddrop login` asks the NetBird server which devices are yours, saves their names and addresses, and discards the sign-in token. The receiver listens on the NetBird address only and compares each sender with that list and with the live NetBird status. NetBird ties each address to a device's key, so another device cannot pretend to be yours.

The reasons and the limits are in [the design decision](docs/adr/0001-trust-the-users-own-devices.md). To report a vulnerability, see [SECURITY.md](SECURITY.md).

## Verify a download

Each release records which workflow built it. Check a file with the [GitHub CLI](https://cli.github.com):

```sh
gh attestation verify birddrop_*.tar.gz --repo paolomainardi/birddrop
```

## Contribute

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[Apache 2.0](LICENSE).

birddrop is an independent project. It is not affiliated with, sponsored by or endorsed by NetBird GmbH. NetBird is a name of NetBird GmbH and is used here only to say what birddrop works with.
