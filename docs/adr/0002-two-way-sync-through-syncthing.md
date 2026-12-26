---
title: 2. Two-way sync through Syncthing
description: >-
  birdcp keeps a folder the same on two of the user's devices by running its
  own Syncthing, which the user never has to set up. Devices exchange their
  Syncthing IDs in one request over the connection birdcp already trusts, and
  nothing syncs until the user accepts the folder on the receiving device.
status: accepted
date: 2026-12-26
---

# 2. Two-way sync through Syncthing

Date: 2026-12-26

## Status

Accepted

## Context

birdcp copies files once. People also want a folder that stays the same on two devices, with edits and deletions going both ways.

Two-way sync has to remember the state of every file on each device, to tell a file deleted here from a file created there. It also has to handle edits on both sides, devices that sleep, and interrupted transfers. A mistake in any of these loses the user's files.

Syncthing solves these problems and is widely used. Setting it up by hand takes many steps on each device: installing it, exchanging long IDs, entering addresses, turning off its public services and sharing the folder. `rsync` needs an SSH server and syncs in one direction only.

Sync also conflicts with two promises birdcp makes today: a received file never replaces another one, and the sender cannot choose where files land.

A device can be asleep or offline at any moment of the setup. A pairing that needs several messages in both directions can stop halfway and leave the two devices with different ideas of what is shared.

## Decision

We will use Syncthing as the sync engine, as a separate program that birdcp runs and configures. We will not write our own engine, and we will not link Syncthing's code into birdcp.

The birdcp service starts Syncthing with its own identity and settings, apart from any Syncthing the user already runs. birdcp keeps the list of synced folders and derives the whole Syncthing configuration from it. Syncthing connects to the NetBird addresses of the user's devices only, on a port of its own. Its public discovery, relays, usage reports and self-upgrades are off. It encrypts its own traffic and checks the identity of each device, so it does not depend on the NetBird interface for either.

A device asks for a sync with a single request to the other device's birdcp, under the rules of [ADR 1](0001-trust-the-users-own-devices.md). The request carries the folder's name and size and the sender's Syncthing ID, and the answer carries the receiver's. Accepting is then a local step on the receiving device, which can happen while the other one is offline. The same request can be sent again without effect.

Both devices need Syncthing before a request is made. When one of them misses it, nothing is saved on either side, and the user learns which device it is and how to install it there.

Nothing syncs until the user accepts on the receiving device, which also chooses the folder. birdcp never mixes a shared folder with existing files unless the user confirms it.

Files that the other device deletes or replaces are kept for 30 days. When both devices change a file, both versions stay.

The command line is the primary interface, and every action is available there. AI agents and scripts use the same commands: none of them waits for an answer without a terminal, and the state is also available as structured data. A desktop notification only says that a request arrived and which command answers it. The user meets folders and devices, never Syncthing's own terms, and every state that needs the user says what to do next.

Plain copies keep their promises. They never write into a folder because it is synced.

## Consequences

- An accepted folder gives another of the user's devices the right to change and delete files in it. If that device is compromised, the damage reaches the synced folders, with 30 days to recover the files.
- The kept copies are on the device that receives a change. A file the user deletes is recoverable from the other device only.
- Sync is not a backup, and the documentation has to say so.
- birdcp depends on a program it does not control. Packages have to bring it along, and other installations need it added by hand. A new major version of Syncthing can require changes in birdcp.
- NetBird networks that allow only the birdcp port need to allow a second one.
- A device that leaves the user's list stops syncing after the next `birdcp login` on the others.
- A folder shared with several devices passes through the one that shared it. The others exchange changes only while that one is on.
- Two names that differ only in upper and lower case cannot both exist on macOS. birdcp can report them, and the user has to rename one.
