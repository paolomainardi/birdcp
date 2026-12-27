<p align="center"><img src="assets/logo.svg" width="112" alt="birdcp logo: a bird followed by a colon"></p>

<h1 align="center">birdcp</h1>

<p align="center"><strong>Your files, your clipboard and your folders, on all your <a href="https://netbird.io">NetBird</a> devices.</strong><br>One command. No SSH to set up, no cloud to upload to.</p>

<p align="center">
  <a href="https://github.com/paolomainardi/birdcp/releases/latest"><img src="https://img.shields.io/github/v/release/paolomainardi/birdcp" alt="Latest release"></a>
  <a href="https://github.com/paolomainardi/birdcp/actions/workflows/ci.yml"><img src="https://github.com/paolomainardi/birdcp/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-blue" alt="License: Apache 2.0"></a>
</p>

<p align="center">
  <a href="#get-started">Get started</a> ·
  <a href="#send-files">Send files</a> ·
  <a href="#send-the-clipboard">Clipboard</a> ·
  <a href="#sync-a-folder">Sync a folder</a> ·
  <a href="#send-with-a-right-click">Right-click</a> ·
  <a href="#use-it-from-an-ai-agent">AI agents</a><br>
  <a href="#birdcp-scp-or-rsync">Compared with scp and rsync</a> ·
  <a href="#security">Security</a> ·
  <a href="#fix-a-problem">Problems</a> ·
  <a href="#more-documentation">All the docs</a>
</p>

<p align="center"><img src="demo/demo.gif" width="760" alt="Two terminals, macbook and desktop. The macbook sends a folder of photos to the desktop and the laptop, then its clipboard to the desktop, which pastes it. Last, both keep the notes folder in sync: the desktop writes a file and the macbook reads it."></p>

```sh
birdcp photo.png desktop:              # send a file
birdcp -r photos desktop: laptop:      # send a folder to several devices
birdcp clip desktop:                   # copy here, paste there
pg_dump db | birdcp - desktop:db.sql   # send the output of a command
birdcp sync ~/notes desktop:           # keep a folder the same on both
birdcp sync restore ~/notes/todo.md    # bring back a file you deleted
```

- **Send anything.** Files, folders, the output of a command, to one device or to `all:` of them.
- **Copy here, paste there.** Text and screenshots go from one clipboard to the other.
- **Folders in sync.** Edit on either device, and the change appears on the other within seconds. A device that was off catches up later.
- **Undo.** In a synced folder, a deleted or replaced file can come back for 30 days, up to five versions of it.
- **Nothing is overwritten.** A copy never replaces a file, and a large file continues after an interruption.
- **Only your devices.** Nobody else can send you files, not even colleagues on the same network.
- **Fast.** In [our test](docs/benchmark.md), `1,000` small files take `1.5 s`, and `92 s` with `scp`.
- **Works where you are.** Use the terminal, a right-click in the file manager, or your AI agent.

> [!NOTE]
> birdcp is experimental. Commands and the protocol can change between versions.

## Get started

You need two devices with Linux or macOS, both connected to NetBird with **the same account**. If your company manages the network, [send them this page](docs/netbird.md) first.

<a name="install"></a>

**1. Install birdcp** on each device, with [Homebrew](https://brew.sh):

```sh
brew install paolomainardi/tap/birdcp
```

There are [other ways to install it](docs/reference.md#install-without-homebrew).

**2. Set it up** on each device:

```sh
birdcp login             # finds your devices
birdcp service install   # receives files in the background
```

**3. Send something:**

```sh
birdcp status              # says whether this device is ready
birdcp devices             # shows the others
birdcp photo.png desktop:
```

When you add a device later, run `birdcp login` again on the others.

## Send files

Write the files first, then the device with a `:`, as with `scp`.

```sh
birdcp report.pdf notes.txt desktop:   # several files
birdcp -r photos desktop:              # a folder
birdcp photo.png desk:                 # a part that fits one device is enough
```

Files land in `~/Downloads/birdcp`, and a notification says so. A second `notes.pdf` becomes `notes (1).pdf`.

If a copy stops halfway, run it again. A file over 1 MB continues from where it stopped, and a folder starts again under a new name.

### To several devices

```sh
birdcp report.pdf desktop: laptop:     # the ones you name
birdcp report.pdf all:                 # every other device that is ready
```

If one of them fails, the others still get the file, and birdcp says where to send it again. [More about several devices](docs/reference.md#several-devices).

### The output of a command

```sh
pg_dump db | birdcp - desktop:db.sql
git diff | birdcp - laptop:work.patch
```

The name after the `:` is the name of the file there. If the command fails halfway, birdcp still sends what it wrote. [What to know about pipes](docs/reference.md#the-output-of-a-command).

### What arrived

```sh
birdcp history             # the last 20, and which device sent them
birdcp history macbook:    # only from one device
```

## Send the clipboard

Copy some text or take a screenshot to the clipboard, then:

```sh
birdcp clip desktop:
```

Now paste it on the other device. It works between macOS and Linux, in both directions. Linux needs `wl-clipboard` or `xclip`.

birdcp refuses what a password manager marked as secret. A device without a desktop saves the clipboard as a file instead. [More about the clipboard](docs/reference.md#clipboard), and how to turn it off.

## Sync a folder

Ask from one device:

```console
macbook$ birdcp sync ~/notes desktop:
✓ Asked desktop to sync notes    214 files, 1.9 MB
  → on desktop, run birdcp sync accept
```

Accept on the other:

```console
desktop$ birdcp sync accept
 1  notes  from macbook  214 files, 1.9 MB  → ~/notes

Changes and deletions go both ways. Removed files are kept for 30 days.
Sync it? [y/N] y
✓ notes syncs with macbook in ~/notes
```

The folder gets the same path below your home directory as on the other device. To put it somewhere else, name the request and the folder:

```sh
birdcp sync accept notes ~/Documents/work-notes
```

From then on, a change on one device appears on the other within seconds. `birdcp sync list` shows how every folder is doing.

> [!IMPORTANT]
> In a folder you accept, the other device can change and delete files. Sync is not a backup.

### Bring back a file

<p align="center"><img src="demo/sync.gif" width="760" alt="Two terminals, macbook and desktop, with the notes folder in sync. The desktop deletes a file and it goes away on the macbook too. The macbook brings it back with birdcp sync restore, and the desktop reads it again."></p>

```sh
birdcp sync restore                      # what can come back
birdcp sync restore ~/notes/todo.md      # choose a version of one file
```

The device that receives a change keeps the old version, so run it there. If you are on the other one, birdcp says where to go.

### Leave files out

```sh
birdcp sync ignore ~/project node_modules '*.log'
```

Every device follows the same list. Set it before the first sync, and these files never leave your device.

### Solve a conflict

When both devices change the same file before they can sync, both versions stay:

```sh
birdcp sync conflicts                    # the files that both changed
birdcp sync resolve ~/notes/todo.md      # keep one version, or both
```

### Send only, pause or slow down

```sh
birdcp sync -one-way ~/photos desktop:   # changes there do not come back
birdcp sync pause                        # until you run birdcp sync resume
birdcp sync limit 5MB                    # at most 5 MB per second, each way
birdcp sync stop ~/notes                 # the files stay on both devices
```

[The sync page](docs/sync.md) explains each of them.

## Send with a right-click

Select files, right-click, choose `Send with birdcp` and pick a device.

It works in Finder, Files, Dolphin, Nemo and Thunar. `birdcp service install` adds it, and [the reference](docs/reference.md#the-right-click-menu) says where to find it in each one.

## Use it from an AI agent

```sh
birdcp skill install
```

Then ask your agent, in your own words:

- "Send this report to all my devices."
- "Put what I just copied on the clipboard of my laptop."
- "What did my Mac send me today?"
- "Keep my project in sync with the desktop, without `node_modules`."
- "I deleted `todo.md` by mistake, bring it back."

The [skill](skills/birdcp/SKILL.md) teaches it the commands, and to ask you before it accepts a folder.

## birdcp, `scp` or `rsync`?

|                                         | birdcp       | `scp`       | `rsync`              |
| --------------------------------------- | ------------ | ----------- | -------------------- |
| Needs on the other device               | birdcp       | SSH server  | SSH server and rsync |
| The sender can run commands             | No           | Usually     | Usually              |
| A file with the same name               | Keeps both   | Replaces it | Replaces it          |
| Continues a large file                  | Yes          | No          | With an option       |
| Sends to several devices in one command | Yes          | No          | No                   |
| Sends the clipboard                     | Yes          | No          | No                   |
| Shows what arrived                      | Yes          | No          | With an option       |
| Syncs in both directions                | Yes          | No          | No                   |
| Leaves files out                        | When syncing | No          | With an option       |
| Keeps deleted and replaced files        | When syncing | No          | With an option       |
| Fetches from the other device           | No           | Yes         | Yes                  |
| The sender chooses the folder           | No           | Yes         | Yes                  |
| 1 file of 256 MiB                       | `4.8 s`      | `5.1 s`     | `5.0 s`              |
| 1,000 files of 4 KiB                    | `1.5 s`      | `92.0 s`    | `0.8 s`              |

Choose `rsync` or `scp` for a server, or when you already use SSH between your devices and only copy files: they work well over NetBird too. `rsync` also keeps links and permissions with `-a`, which a birdcp copy does not. [How we measured](docs/benchmark.md).

## Security

- **Your devices only.** birdcp asks NetBird which devices are yours, and refuses all the others.
- **Your sign-in is not saved.** You sign in to NetBird once, and birdcp discards the token.
- **Encrypted.** Everything travels inside the NetBird tunnel, from one device to the other, and never through another network.
- **Checked.** A file appears only when its checksum matches.

Once a day, birdcp asks GitHub whether there is a new version. It says nothing about your files or devices, and you can [turn it off](docs/reference.md#updates).

The reasons and the limits are in the design decisions, for [copies](docs/adr/0001-trust-the-users-own-devices.md), for the [clipboard](docs/adr/0003-send-the-clipboard-to-another-device.md) and for [sync](docs/adr/0002-two-way-sync-through-syncthing.md). To report a vulnerability, see [SECURITY.md](SECURITY.md).

## Fix a problem

| You see                                        | What to do                                                       |
| ---------------------------------------------- | ---------------------------------------------------------------- |
| `none of your devices is "desktop"`            | Run `birdcp login` on this device                                |
| `the other device does not know this one`      | Run `birdcp login` on the **other** device                       |
| `birdcp is not running on the other device`    | Run `birdcp service install` there                               |
| `the other device does not answer`             | Check that it is on, then the [NetBird policy](docs/netbird.md#1-let-the-devices-reach-each-other) |
| `needs Syncthing to sync folders`              | Run the command in the message, on the device it names           |

For anything else, see [the log and the other messages](docs/reference.md#problems).

## More documentation

- [Reference](docs/reference.md): commands and options, the clipboard, history, updates and problems.
- [Sync](docs/sync.md): old versions, conflicts, one-way folders and more.
- [Set up NetBird](docs/netbird.md): for whoever manages the network.
- [Contributing](CONTRIBUTING.md) and the [changelog](CHANGELOG.md).

---

birdcp has the [Apache 2.0](LICENSE) license. It is an independent project, not affiliated with, sponsored by or endorsed by NetBird GmbH. NetBird is a name of NetBird GmbH and is used here only to say what birdcp works with.
