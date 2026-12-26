# Set up NetBird for birdcp

NetBird must do two things for birdcp:

- let your devices **reach each other**;
- tell you **which devices are yours**.

On a new NetBird account the first one already works. An administrator does steps 1 and 2 once, in the NetBird dashboard. Everybody does step 3 on their own devices.

## 1. Let the devices reach each other

NetBird starts with a policy called `Default` that connects every device to every other one. Look for it in `Access Control` > `Policies`:

- **It is on.** You can go to step 2.
- **It is off or deleted.** Choose one of the two ways below.

### One group for each person

A person's devices reach each other, and nobody else's. This is the safer choice.

1. In the dashboard, open the person's user and add a new group to their auto-assigned groups, for example `devices-ada`. Their devices join it on their own, also the ones they add later. This needs `Settings` > `Groups` > `Enable user group propagation`, which is on by default.
2. Create a policy:

   | Field       | Value         |
   | ----------- | ------------- |
   | Source      | `devices-ada` |
   | Destination | `devices-ada` |
   | Protocol    | `TCP`         |
   | Ports       | `44144`, `44145` |

`44144` is for copies and `44145` for [folders in sync](../README.md#keep-a-folder-in-sync). Leave out the second one if nobody syncs folders.

Repeat for each person.

### One policy for a whole team

This is one policy for everybody, with the team's group, for example `staff`, as both source and destination, and the same protocol and ports.

birdcp still refuses files from other people. But every device of the team can now see the others and reach these ports, so prefer the first way when you can.

## 2. Let people see their own devices

`birdcp login` asks NetBird for the list of your devices. NetBird hides it from regular users by default.

In `Settings` > `Permissions`, turn **off** `Restrict dashboard for regular users`. People then see their own devices and the ones these can reach, and nothing else of your network's settings.

Administrators can skip this step for themselves.

## 3. Connect each device with your own user

Run `netbird up` and sign in with your account.

A device added with a setup key belongs to nobody, so birdcp does not list it. To use it with birdcp, remove it from NetBird and connect it again with your sign-in.

## Check it

```sh
birdcp login
birdcp devices
```

| You see                                                  | What is missing                                                |
| -------------------------------------------------------- | -------------------------------------------------------------- |
| A device is not in the list                              | Step 3: it was not connected with your user                    |
| `this device does not belong to the signed-in user`      | Step 2, or step 3 for this device                              |
| `not reachable`, or `birdcp does not answer`             | Step 1: no policy connects the two devices on port `44144`     |
| `birdcp sync` stays on `connecting`                       | Step 1: the policy does not allow port `44145`                 |
| `online, birdcp is not running`                          | NetBird is fine. Run `birdcp service install` on that device   |
| `ready`                                                  | Nothing                                                        |

## Your own identity provider

birdcp signs in through the identity provider built into the NetBird server. If your server uses another one, `birdcp login` stops with a `sign-in discovery` error. Create or reuse a client there with the device authorization flow enabled, then run:

```sh
birdcp login -issuer https://id.example.com -client-id <id>
```

## Another port

`44144` is only the default for copies. If you choose another one, use it in the policy and pass the same `-port` to `birdcp service install` and when you copy. Sync finds only devices on the default port.

---

NetBird's own guides: [groups and policies](https://docs.netbird.io/manage/access-control/manage-network-access), [permissions](https://docs.netbird.io/manage/settings/permissions) and [user groups](https://docs.netbird.io/manage/settings/groups).
