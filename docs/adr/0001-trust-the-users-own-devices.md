# 1. Trust the user's own devices through a saved list

Date: 2026-12-25

## Status

Accepted

## Context

A receiver must accept files from the user's own devices and from nobody else. The local NetBird client lists the peers it can reach, but not who owns them. Access policies decide which devices can connect, and many networks let colleagues reach each other.

The NetBird management server knows the owner of each peer. The ways to use that knowledge have different costs:

- **A personal access token on each device.** Regular NetBird users cannot create one.
- **A stored sign-in token.** It has all the rights of the user. On an administrator's device it controls the whole network.
- **A separate directory service.** Every network would have to run it.
- **Keys exchanged between devices.** It needs no server, but every pair of devices needs a manual step.

## Decision

`birdcp login` signs the user in with the OAuth 2.0 device flow of the NetBird server, reads the user's own peers, and saves their names and addresses. It requests no refresh token and never writes the access token to disk. It refuses to save the list when the current device is not one of the user's own.

The receiver listens only on the NetBird address. It accepts a transfer when all of these are true:

- The source address is in the saved list.
- The live NetBird status shows a peer with the same address and name.
- NetBird is connected to the management server the list came from.

The sender applies the same checks to the destination.

Both sides use only the network interface that has the NetBird address. A connection fails when that interface is gone, instead of leaving through another one.

Files travel over plain HTTP inside the NetBird tunnel. WireGuard encrypts the traffic and accepts a source address only from the peer that holds its key, so a second layer of TLS would need its own certificates and would add no identity.

## Consequences

- No credential that can call the NetBird API stays on a device.
- A new device is refused until the user runs `birdcp login` again on the receiving devices.
- A device removed from NetBird can no longer connect, even while it is still in the list.
- If an address moves to a peer of another user with the same name, the list is wrong until the next `birdcp login`.
- The NetBird management server is trusted: it decides which devices belong to a user, and it distributes the keys.
- Peers enrolled with a setup key have no owner and cannot take part.
