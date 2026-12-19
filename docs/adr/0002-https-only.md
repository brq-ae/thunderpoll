# ADR-0002: HTTPS only, no LAN mode in version one

- **Status:** accepted
- **Date:** 2026-12-19
- **Deciders:** project owner
- **Supersedes:** the same-day agreement that one container would serve both LAN over plain HTTP and the internet

## Context
Publicly trusted certificates are not issued for private addresses such as 192.168.x.x, so a LAN-only mode would need plain HTTP or certificate warnings. Plain HTTP lets others on the network read what participants send.

## Decision
- Participants and hosts always use HTTPS. There is no plain HTTP LAN mode.
- The app can obtain and renew certificates itself once a domain is set. This can be turned off.
- It also works behind an existing HTTPS proxy or tunnel, and on an internal HTTPS domain whose certificate visitors' devices already trust.
- Hosting from a lecturer's laptop is out of scope for now.

## Consequences
- Rooms with no internet generally will not work unless an internal HTTPS domain already exists.
- LAN mode can be revisited. The debate favoured never sending host passwords over HTTP, and using single-use pairing codes instead.
