# ADR-0008: Technology stack

- **Status:** accepted
- **Date:** 2026-12-19
- **Deciders:** project owner

## Guiding rule
Installing and running the app must be as frictionless as possible.

## Decisions
1. **Packaging and data:** one container with built-in SQLite and one data folder. Rejected: a separate PostgreSQL container (more to install and maintain); supporting both (everything built and tested twice).
2. **Server language:** Go, shipped as one self-contained file. Rejected: TypeScript/Node.js (larger, more dependencies), Elixir (fewer contributors), Rust (equally capable, slower to build and harder for newcomers).
3. **Screens:** Svelte with TypeScript. The first page arrives with the current question already in it. Phones download only participant screens. Rejected: React (too heavy for the 50 KB join-page code limit), no framework (hard to maintain).
4. **Live updates:** one-way live channel (SSE) plus normal requests, with regular checking as the automatic backup. Rejected as the main route: WebSocket (often needs extra proxy settings). The server holds the truth, every vote carries its own ID, and "Saved" appears only once the server has the vote.
5. **Install and HTTPS:** Docker Compose file first, with the web address as the only value to fill in. Two versions:
   - Plain server: ports 80 and 443; the app gets its own certificate.
   - Behind a proxy or tunnel: port 12103 and BEHIND_PROXY; the proxy or tunnel handles certificates. The app tells proxies not to buffer live updates, sends a regular keep-alive, and refuses logins that skip the proxy.
   - A single docker run command stays in the instructions as an alternative.

Port 12103 rarely clashes with other apps. 8080 was rejected because it often does.
6. **Updates:** the admin page announces new versions and the installer updates by hand. Security fixes get a more visible notice. The app checks the public release page once a day, sends nothing about events or users, and the check can be turned off. Rejected: an in-app update button and automatic updates (both need control over Docker, and so over the whole server).

## Testing and backups (recommended defaults, no objection raised by the owner)
- Every change: full event in English and Arabic, light and dark; accessibility checks; 300 simulated phones; upgrade from an older version with realistic data. A person tests with a screen reader before major releases.
- Nightly backup, last 7 kept, plus one before any update that changes stored data. Download and Restore in the admin page, with a reminder that these backups share the server's disk.

## Evidence needed before release
- Load test showing SQLite handles 300 people voting within seconds.
- Real-phone tests through Nginx Proxy Manager, Cloudflare Tunnel, and a plain server with its own certificate.

## Proposed, not yet agreed
Templates for home servers and cloud providers, and a compose file generator on the project page.
