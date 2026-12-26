# Sync a folder

`birdcp sync` keeps a folder the same on two of your devices, in both directions. [The README](../README.md#sync-a-folder) shows how to start.

| Command                              | What it does                                               |
| ------------------------------------ | ---------------------------------------------------------- |
| `birdcp sync list`                   | Shows the folders in sync, the requests and what needs you |
| `birdcp sync <folder> <device>:`     | Asks a device to sync a folder                             |
| `birdcp sync accept [name] [folder]` | Accepts a request, in another folder if you give one       |
| `birdcp sync decline <name>`         | Refuses a request                                          |
| `birdcp sync stop <folder>`          | Stops the sync. The files stay on both devices             |
| `birdcp sync pause [folder]`         | Stops for a while, one folder or all of them               |
| `birdcp sync resume [folder]`        | Goes on after a pause                                      |
| `birdcp sync limit [<speed>\|off]`   | Shows, sets or removes a speed limit                       |

## What happens to your files

- **A deleted file** also goes away on the other device. That device keeps it for 30 days.
- **A changed file** replaces the old one. The device that receives the change keeps the last five versions, for 30 days.
- **A file changed on both devices** stays in both versions. One gets `sync-conflict` in its name.
- **Files that are already there** when you accept are mixed with the new ones only after you say yes.

The kept files are in the hidden `.stversions` folder, inside the synced one. Sync is not a backup: when you delete or change a file yourself, your own device keeps no copy.

## Pause it or slow it down

On a phone hotspot, pause the sync, or limit its speed:

```sh
birdcp sync pause            # all folders
birdcp sync pause ~/photos   # only this one
birdcp sync resume           # goes on with all folders
birdcp sync limit 5MB        # at most 5 MB per second
birdcp sync limit off
```

- **A pause** lasts until you resume, also after a restart. Changes wait on both devices, and the other device shows `paused on macbook`. Resume on the device that paused.
- **Without a folder**, `pause` and `resume` change each folder you have now. A folder you add later is not paused.
- **The limit** is in bytes per second, from `10kB`. This device sends at most that much in total, and receives at most the same. It does not slow down `birdcp <file> <device>:`.

`birdcp sync list` shows both.

## If something is wrong

`birdcp sync list` says what is wrong with each folder, and what to do.

- **A device is off.** It catches up when it is back.
- **A folder is not there**, for example because its disk is not connected. The sync of that folder stops, and nothing is deleted on the other device.
- **Two names differ only in upper and lower case.** `Notes.txt` and `notes.txt` cannot both exist on a Mac. Rename one.
- **macOS asks for access.** The first time you sync a folder in Documents, Desktop or Downloads, your Mac asks whether to allow it. If you refused, allow it in System Settings, under Privacy & Security > Files and Folders.
- **It stays on `connecting`.** The NetBird policy must allow TCP port `44145`. See [Set up NetBird](netbird.md#1-let-the-devices-reach-each-other).

## Three or more devices

You can sync a folder with several devices: ask each of them from the same one. That device passes the changes on, so the others exchange them only while it is on.

## Scripts and agents

No command waits for an answer without a terminal.

```sh
birdcp sync list -json                       # folders, requests and problems
birdcp sync -wait 10m ~/notes desktop:       # ends when the folder is in sync
birdcp sync accept -from macbook notes       # accepts one request
birdcp sync accept -all                      # accepts all of them
```

`accept` refuses a folder that already has files. Add `-merge` to mix them.

## Syncthing

[Syncthing](https://syncthing.net) does the syncing. birdcp runs its own, apart from any you already use, and starts it again if it stops. It connects only to your devices, over NetBird. Its public servers, usage reports and automatic upgrades are off.

Homebrew and the Arch package install it with birdcp. Otherwise, birdcp tells you what to install. It needs version 2 or later.
