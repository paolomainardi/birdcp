<p align="center"><img src="assets/logo.svg" width="112" alt="birdcp logo: a bird followed by a colon"></p>

<h1 align="center">birdcp</h1>

<p align="center">Copy files between your own <a href="https://netbird.io">NetBird</a> devices, from the command line.</p>

<p align="center">
  <a href="https://github.com/paolomainardi/birdcp/actions/workflows/ci.yml"><img src="https://github.com/paolomainardi/birdcp/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache 2.0"></a>
</p>

> [!WARNING]
> birdcp is experimental. Commands and the protocol can change between versions.

<p align="center"><img src="demo/demo.gif" width="760" alt="A terminal session: birdcp devices shows which devices are ready, then birdcp copies two files and a folder of photos to the desktop, with a progress bar."></p>

Type `birdcp photo.png desktop:` and the file lands in `~/Downloads/birdcp` on your other device. There is no server to run, no SSH account to set up and no cloud in between.

## Features

**Easy**

- **Works like `scp`.** Copy files, or whole folders with `-r`.
- **Short names.** `desk:` is enough for `desktop:` when only one device matches.
- **Tab completion** for devices, files and options in bash, zsh and fish.
- **Keeps folders the same.** `birdcp sync ~/notes desktop:` keeps a folder in sync on two devices, in both directions.
- **Right-click to send.** Choose `Send with birdcp` in Finder or in your Linux file manager.
- **Always listening.** A background service receives files and shows a notification.
- **Clear output.** See which devices are ready, the speed and the time left. In a script, the output is plain text and the exit code tells whether everything arrived.

**Fast**

- **Many files at once.** In [our test](#speed), `1,000` small files took `1.2 s`, and `92 s` with `scp`.
- **Continues after an interruption.** Copy a large file again and it goes on from where it stopped.

**Safe**

- **Only your devices.** A device refuses files from anybody else, colleagues on the same network included.
- **Encrypted** all the way by NetBird. Nothing is stored in between.
- **Checked.** A file appears only when its checksum matches.
- **Copies never overwrite.** A second `notes.pdf` becomes `notes (1).pdf`.
- **No credentials left behind.** You sign in once, and the token is discarded.

It also comes with a [skill for AI agents](#use-it-from-an-ai-agent), so you can ask yours to "send this report to my desktop".

## Why not just `scp`?

If you already use SSH between your devices, `scp` and `rsync` work well over NetBird too. birdcp is for when you don't want to set that up:

- **No SSH server.** With `scp`, the receiving device needs an SSH server, an account and your key. With birdcp, you sign in to NetBird once on each device.
- **Files only.** An SSH login usually lets the sender run commands as well. birdcp can only add files to one folder.
- **Nothing is replaced.** `scp` overwrites a file with the same name.
- **It continues** a large file after an interruption. `scp` starts again.

Choose `rsync` to copy to a server, or for the best speed with many small files.

### Speed

| Copied               | birdcp  | `scp`    | `rsync` |
| -------------------- | ------- | -------- | ------- |
| 1 file of 256 MiB    | `4.7 s` | `5.0 s`  | `4.9 s` |
| 1,000 files of 4 KiB | `1.2 s` | `92.1 s` | `0.9 s` |

`scp` waits for the other device several times for each file. birdcp sends up to 32 small files at a time, and `rsync` sends them all in one stream.

These are the medians of 3 runs between two Linux devices with a direct NetBird connection and 22 ms of latency, with birdcp 0.1.2, OpenSSH 10.6 and rsync 3.5. To measure your own devices, run [`scripts/benchmark.sh`](scripts/benchmark.sh):

```sh
scripts/benchmark.sh desktop me@desktop.netbird.cloud
```

## What you need

- Two devices with Linux or macOS.
- NetBird on both. Run `netbird up` on each one and sign in with the **same account**. Don't use a setup key: a device added with one belongs to nobody, and birdcp refuses it.

What comes next depends on who manages your NetBird network:

- **You do.** A new NetBird account works as it is.
- **Somebody else does**, for example your company. Send them [Set up NetBird for birdcp](docs/netbird.md). They allow two things, once: your devices can connect to each other, and you can see the list of your own devices.

## Install

With [Homebrew](https://brew.sh), on macOS and Linux:

```sh
brew install paolomainardi/tap/birdcp
```

Without Homebrew, download the archive for your system from the [releases page](https://github.com/paolomainardi/birdcp/releases) and put `birdcp` in a directory of your `PATH`, such as `/usr/local/bin`. Or build it with [Go](https://go.dev/dl/) 1.27 or later:

```sh
go install github.com/paolomainardi/birdcp/cmd/birdcp@latest
```

## Set up

Do this once on **each** device:

```sh
birdcp login             # signs in to NetBird and saves the list of your devices
birdcp service install   # receives files in the background, and adds the right-click menu
```

Homebrew sets up Tab completion for you. Otherwise, add the line for your shell to its startup file:

```sh
eval "$(birdcp completion bash)"   # ~/.bashrc
eval "$(birdcp completion zsh)"    # ~/.zshrc, after compinit
birdcp completion fish | source   # ~/.config/fish/config.fish
```

`birdcp login` prints a link. Open it in any browser, also on another device.

When you add a new device to NetBird, run `birdcp login` again on the others. Until then they refuse its files.

## Use

It works like `scp`: first the files, then the device with a `:`.

```sh
birdcp photo.png desktop:          # one file
birdcp *.pdf notes.txt desktop:    # many files
birdcp -r photos desktop:          # a folder with everything in it
birdcp photo.png desk:             # a part of the name, when only one device matches
birdcp photo.png 100.90.1.3:       # a NetBird address
```

### From the file manager

Select files or folders, right-click, choose `Send with birdcp` and pick a device. The list shows only the devices that can receive now. A notification tells you when the copy is done, or why it failed.

`birdcp service install` adds the entry to the file managers it finds:

| File manager     | Where the entry is                                                 |
| ---------------- | ------------------------------------------------------------------ |
| Finder           | Quick Actions, or Services                                         |
| Files (Nautilus) | Scripts                                                            |
| Dolphin, Nemo    | In the menu                                                        |
| Thunar           | Send To. It asks twice when you select files and folders together. |

On Linux, it needs `zenity` or `kdialog` to show the list of devices. If you install another file manager later, run `birdcp service install` again.

### Where files land

- Everything goes to `~/Downloads/birdcp` on the other device. Only that device can change the place, so nothing goes after the `:`.
- Nothing is replaced. If `photos` is already there, the new folder is called `photos (1)`.
- Links inside a folder are skipped.

### If a copy stops halfway

Run it again. What happens depends on what you were copying:

| You were copying       | The second time                                                     |
| ---------------------- | ------------------------------------------------------------------- |
| A file over about 1 MB | It continues from where it stopped, for up to 7 days                |
| A smaller file         | It starts again                                                     |
| A folder               | It starts again in a new folder, and you can delete the partial one |

### Keep a folder in sync

```console
macbook$ birdcp sync ~/notes desktop:
✓ Asked desktop to sync notes    214 files, 38.0 MB
  → on desktop, run birdcp sync accept
```

Then accept it on the other device:

```console
desktop$ birdcp sync accept
 1  notes  from macbook  214 files, 38.0 MB  → ~/notes

Changes and deletions go both ways. Removed files are kept for 30 days.
Sync it? [y/N] y
✓ notes syncs with macbook in ~/notes
```

From then on, a change on one device appears on the other within seconds. When a device is off, the sync goes on when it is back.

| Command                              | What it does                                                 |
| ------------------------------------ | ------------------------------------------------------------ |
| `birdcp sync`                        | Shows the folders in sync, the requests and what needs you   |
| `birdcp sync <folder> <device>:`     | Asks a device to sync a folder                               |
| `birdcp sync accept [name] [folder]` | Accepts a request, in another folder if you give one         |
| `birdcp sync decline <name>`         | Refuses a request                                            |
| `birdcp sync stop <folder>`          | Stops the sync. The files stay on both devices               |

Good to know:

- **Accept only what you want changed.** The other device can then change and delete files in that folder.
- **It is not a backup.** A file you delete also goes away on the other device. That device keeps the last five versions of a file that was changed or deleted, for 30 days, in the `.stversions` folder inside the synced one.
- **When both devices change a file**, both versions stay. One gets `sync-conflict` in its name.
- **Files that are already there** are mixed with the new ones only after you say yes.
- **Upper and lower case.** `Notes.txt` and `notes.txt` cannot both exist on a Mac. `birdcp sync` tells you to rename one.

[Syncthing](https://syncthing.net) does the syncing. birdcp runs its own, apart from any you already use, and only between your devices. Homebrew and the Arch package install it with birdcp. Otherwise, birdcp tells you what to install.

Devices sync over a second port, `44145`. If your NetBird network allows only the first one, [allow both](docs/netbird.md).

### Other commands

| Command                             | What it does                                                       |
| ----------------------------------- | ------------------------------------------------------------------ |
| `birdcp devices`                    | Lists your devices and which are ready                             |
| `birdcp receive`                    | Receives files until you press Ctrl+C                              |
| `birdcp service install\|uninstall` | Starts or removes the background service, and the right-click menu |

`receive` and `service install` take the same options:

- `-inbox <dir>` changes where files land, for example `birdcp service install -inbox ~/Desktop`.
- `-max-size <bytes>` refuses larger files.
- `-no-notify` turns off desktop notifications.
- `-no-update-check` stops looking for new versions.
- `-port <port>` changes the port. Pass the same `-port` when you copy to this device. The right-click menu finds only devices on the default port.

`service install` also takes `-no-menu`, which leaves the file manager alone.

## Updates

birdcp tells you when a new version is out, with the command for the way you installed it: Homebrew, pacman, `go install` or a download.

```console
$ birdcp photo.png desktop:
To desktop
✓ photo.png     2.1 MB
In ~/Downloads/birdcp

birdcp 0.1.4 is available (you have 0.1.3)
  → run brew upgrade birdcp
```

- **It is only a message.** birdcp never upgrades itself. After you upgrade, run `birdcp service install` again, with the options you use, to restart the background service with the new version.
- **Copies never wait for it.** The background service asks GitHub once a day, and you see a release one day after it is out, when Homebrew and Arch have it too.
- **Only on a terminal.** Scripts and pipes do not get the message.
- **To turn it off**, run `birdcp service install -no-update-check`. Add the other options you use, because each installation replaces the earlier ones.

## Use it from an AI agent

birdcp has a [skill](skills/birdcp/SKILL.md) that teaches coding agents to use it, so you can ask for "send this report to my desktop".

```sh
birdcp skill install
```

This writes it to `~/.agents/skills`, which many agents read, and to `~/.claude/skills` when you use Claude Code. Run it again after you update birdcp: it asks for `-f` before it replaces a different text. For another directory, add `-path <dir>`.

`birdcp skill` only prints it.

## If something goes wrong

- **`none of your devices is "desktop"`**: run `birdcp login` again on this device.
- **`the other device does not know this one`**: run `birdcp login` again on the receiving device.
- **`the netbird command is not installed or not in PATH`**: install NetBird, or run the command in a terminal where `netbird version` works.
- **`birdcp is not running on the other device`**: run `birdcp service install` there.
- **`the other device does not answer`**: check that it is on, then the [access policy](docs/netbird.md#1-let-the-devices-reach-each-other).
- **`this NetBird server does not offer device sign-in`** or **`sign-in discovery`** errors: your server uses its own identity provider. Pass it with `birdcp login -issuer <url> -client-id <id>`.

The log of the background service is in `journalctl --user -u birdcp` on Linux and `~/Library/Logs/birdcp.log` on macOS.

On Linux, user services stop when you log out. To keep receiving, run `loginctl enable-linger`.

## How it stays safe

`birdcp login` asks the NetBird server which devices are yours, saves their names and addresses, and discards the sign-in token. The receiver listens on the NetBird address only and compares each sender with that list and with the live NetBird status. NetBird ties each address to a device's key, so another device cannot pretend to be yours.

Once a day, the background service asks GitHub for the latest version of birdcp. GitHub sees your IP address and your birdcp version, and nothing about your files or devices. You can [turn it off](#updates).

The reasons and the limits are in [the design decision](docs/adr/0001-trust-the-users-own-devices.md). To report a vulnerability, see [SECURITY.md](SECURITY.md).

## Verify a download

Each release records which workflow built it. Check a file with the [GitHub CLI](https://cli.github.com):

```sh
gh attestation verify birdcp_*.tar.gz --repo paolomainardi/birdcp
```

## Contribute

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[Apache 2.0](LICENSE).

birdcp is an independent project. It is not affiliated with, sponsored by or endorsed by NetBird GmbH. NetBird is a name of NetBird GmbH and is used here only to say what birdcp works with.
