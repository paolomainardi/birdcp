# Sync a folder

`birdcp sync` keeps a folder the same on two of your devices, in both directions. [The README](../README.md#sync-a-folder) shows how to start.

| Command                              | What it does                                               |
| ------------------------------------ | ---------------------------------------------------------- |
| `birdcp sync list`                   | Shows the folders in sync, the requests and what needs you |
| `birdcp sync <folder> <device>:`     | Asks a device to sync a folder                             |
| `birdcp sync accept [name] [folder]` | Accepts a request, in another folder if you give one       |
| `birdcp sync decline <name>`         | Refuses a request                                          |
| `birdcp sync conflicts [folder]`     | Lists the files that both devices changed                  |
| `birdcp sync resolve <file>`         | Chooses [what stays of a conflict](#solve-a-conflict)      |
| `birdcp sync restore [file]`         | [Brings back an old version](#bring-back-an-old-version) of a file |
| `birdcp sync stop <folder>`          | Stops the sync. The files stay on both devices             |

## What happens to your files

- **A deleted file** also goes away on the other device. That device keeps it for 30 days.
- **A changed file** replaces the old one. The device that receives the change keeps the last five versions, for 30 days.
- **A file changed on both devices** stays in both versions. One gets `sync-conflict` in its name, and `birdcp sync list` [tells you](#solve-a-conflict).
- **Files that are already there** when you accept are mixed with the new ones only after you say yes.

Sync is not a backup: when you delete or change a file yourself, your own device keeps no copy.

## Solve a conflict

When both devices change a file before they can sync, one version stays in use and the other one is next to it.

```sh
birdcp sync conflicts                    # the files, with both versions
birdcp sync resolve ~/notes/todo.txt     # choose the one in use, the other one, or both
```

- The choice goes to every device, so solve it on one of them.
- The version you do not keep becomes an old version. birdcp shows the command that brings it back.
- With both, the other version gets a plain name, such as `todo (1).txt`.

## Bring back an old version

`birdcp sync restore` lists the files that can come back, the last one changed or deleted first. With a file, it shows the versions and asks which one you want:

```sh
birdcp sync restore                      # what can come back
birdcp sync restore ~/notes/todo.txt     # choose a version of a file, also a deleted one
```

- The version you choose comes back on every device that syncs the folder.
- The file that is there now is kept too, so you can change your mind.
- The old versions are on the device that **received** the change. When they are not on this one, birdcp says where they are and what to run there.
- A folder comes back one file at a time.

The versions are in the hidden `.stversions` folder, inside the synced one.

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
birdcp sync conflicts -json                  # both versions of each file
birdcp sync resolve -keep current ~/notes/todo.txt   # or other, or both
birdcp sync restore -json ~/notes/todo.txt   # the versions of a file
birdcp sync restore -version 20261226-101500 ~/notes/todo.txt
birdcp sync restore -latest ~/notes/todo.txt # the version replaced last
```

`accept` refuses a folder that already has files. Add `-merge` to mix them.

When a file has several other versions, pass the name of the one you mean to `resolve`. It solves only that one.

`-version` takes a `version` from the JSON. It means the same one also when newer versions appear.

## Syncthing

[Syncthing](https://syncthing.net) does the syncing. birdcp runs its own, apart from any you already use, and starts it again if it stops. It connects only to your devices, over NetBird. Its public servers, usage reports and automatic upgrades are off.

Homebrew and the Arch package install it with birdcp. Otherwise, birdcp tells you what to install. It needs version 2 or later.
