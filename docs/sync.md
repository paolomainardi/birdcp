# Sync a folder

`birdcp sync` keeps a folder the same on two of your devices, in both directions or [one way](#one-way). [The README](../README.md#sync-a-folder) shows how to start.

- [What happens to your files](#what-happens-to-your-files)
- [Solve a conflict](#solve-a-conflict)
- [Bring back an old version](#bring-back-an-old-version)
- [Leave files out](#leave-files-out)
- [One way](#one-way)
- [Pause it or slow it down](#pause-it-or-slow-it-down)
- [If something is wrong](#if-something-is-wrong)
- [Three or more devices](#three-or-more-devices)
- [Scripts and agents](#scripts-and-agents)
- [Syncthing](#syncthing)

| Command                                    | What it does                                                    |
| ------------------------------------------ | --------------------------------------------------------------- |
| `birdcp sync list`                         | Shows the folders in sync, the requests and what needs you      |
| `birdcp sync <folder> <device>:`           | Asks a device to sync a folder                                  |
| `birdcp sync -one-way <folder> <device>:`  | The same, but [only sends](#one-way)                            |
| `birdcp sync accept [name] [folder]`       | Accepts a request, in another folder if you give one            |
| `birdcp sync decline <name>`               | Refuses a request                                               |
| `birdcp sync conflicts [folder]`           | Lists the files that both devices changed                       |
| `birdcp sync resolve <file>`               | Chooses [what stays of a conflict](#solve-a-conflict)           |
| `birdcp sync ignore <folder> [pattern]...` | [Leaves files out](#leave-files-out), or shows what is left out |
| `birdcp sync restore [file]`               | [Brings back an old version](#bring-back-an-old-version) of a file |
| `birdcp sync stop <folder>`                | Stops the sync. The files stay on both devices                  |
| `birdcp sync pause [folder]`               | [Stops for a while](#pause-it-or-slow-it-down), one folder or all of them |
| `birdcp sync resume [folder]`              | Goes on after a pause                                           |
| `birdcp sync limit [<speed>\|off]`         | Shows, sets or removes a speed limit                            |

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

## Leave files out

```sh
birdcp sync ignore ~/project node_modules '*.log'
birdcp sync ignore ~/project                          # shows the patterns
birdcp sync ignore ~/project -remove '*.log'
```

Do it before the first `birdcp sync ~/project desktop:`, and these files are never offered to the other device. It also works later, from any device that has the folder.

| Pattern           | What it leaves out                                              |
| ----------------- | --------------------------------------------------------------- |
| `node_modules`    | Every file or folder with this name, with everything in it      |
| `/build`          | `build` at the top of the synced folder only                    |
| `*.log`           | Names that end in `.log`. `*` is any text in one name           |
| `draft?`          | `draft1` or `drafts`. `?` is one character                      |
| `/docs/**/old.md` | `old.md` in any folder below `docs`. `**` is any text, with `/` |

**Put quotes around a pattern with `*` or `?`.** Without them, your shell replaces it with the names it finds. birdcp warns you when it sees several of them.

The patterns are in `.birdcpignore`, a text file at the top of the folder. You can edit it: one pattern on each line, and a line that starts with `#` is a comment. The file syncs like the others, so all your devices follow the same patterns, within a few seconds when they are on.

Good to know:

- **Files that are already on a device stay there.** They only stop syncing. Delete them by hand where you don't need them.
- **When you remove a pattern, the files sync again.** One that you deleted on a single device comes back. Two versions of a file both stay, one with `sync-conflict` in its name.
- **A folder deleted on one device** stays on the other when it still has files that are left out. `birdcp sync list` shows it as a problem there, and the first device shows `syncing`, until you delete it on both.
- **It is not the format of `.gitignore`.** `!name`, `[ab]` and `{a,b}` are refused. Write `\[id\].ts` for a name with brackets. `src/gen` also matches in a subfolder, so write `/src/gen` for the top. When you give the command the path of something that exists, it adds the `/` for you.
- **A line that cannot be used** is skipped, and `birdcp sync list` shows it. The other patterns still work.
- **On a Mac**, upper and lower case are the same in a pattern. On Linux they are not.
- **A device with an older birdcp** does not follow the patterns. The devices that do neither send it these files nor take them, but two older devices still exchange them. Update birdcp and run `birdcp service install` there.
- **If you wrote a `.stignore` for Syncthing**, its lines stay and still count, on that device only. birdcp adds its own in a marked block at the top.

## One way

`-one-way` only sends. Use it for photos, or for a copy of a folder that must not change yours:

```sh
birdcp sync -one-way ~/photos desktop:
```

The other device shows `one way, from macbook` before you accept. What you change, add or delete there stays there, and `birdcp sync list` counts it as `changed here`.

When you change or delete one of those files on the sending device:

- **The new version arrives**, also for a file that was deleted there.
- **The version of the receiving device stays** next to it, with `sync-conflict` in its name.

`ignore`, `restore` and `resolve` also count only there when you run them on the receiving device.

To get the original of one file back, run `touch <file>` on the sending device. To start again with the whole folder, run `birdcp sync stop <folder>` on both devices and move the folder away on the receiving one. Then ask again, and accept.

The direction belongs to the folder, so all its devices have the same one. To change it, stop the sync on both devices and ask again. Both devices need a birdcp that knows `-one-way`.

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
birdcp sync conflicts -json                  # both versions of each file
birdcp sync resolve -keep current ~/notes/todo.txt   # or other, or both
birdcp sync restore -json ~/notes/todo.txt   # the versions of a file
birdcp sync restore -version 20261226-101500 ~/notes/todo.txt
birdcp sync restore -latest ~/notes/todo.txt # the version replaced last
birdcp sync ignore -json ~/notes             # what is left out
```

`accept` refuses a folder that already has files. Add `-merge` to mix them.

When a file has several other versions, pass the name of the one you mean to `resolve`. It solves only that one.

`-version` takes a `version` from the JSON. It means the same one also when newer versions appear.

## Syncthing

[Syncthing](https://syncthing.net) does the syncing. birdcp runs its own, apart from any you already use, and starts it again if it stops. It connects only to your devices, over NetBird. Its public servers, usage reports and automatic upgrades are off.

Homebrew and the Arch package install it with birdcp. Otherwise, birdcp tells you what to install. It needs version 2 or later.
