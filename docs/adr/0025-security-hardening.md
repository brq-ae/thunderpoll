# ADR-0025: Security before a public server

- **Status:** accepted
- **Date:** 2026-12-23
- **Deciders:** project owner

## Decision
- **Participant codes are signed.** The server signs the code it gives each phone, per event. A made-up code is a stranger: it cannot get past "stop joining" or an old join code.
- **Limits.** New people: generous per address (a whole room may share one) and per event, and at most 3,000 per event. Answers, questions and likes: 60 a minute per person, with bursts. Audience questions: at most 1,000 per event. Join codes that lead nowhere and failed sign-in, sign-up and reset tries: limited per address. Tries that work cost nothing.
- **A visitor's address** comes from X-Forwarded-For only when the request came from a proxy named in `TRUSTED_PROXIES` (`private`, `cloudflare`, addresses or ranges), read from the right so a visitor's own entry is skipped. Without named proxies, limits per address are left out rather than shared by everyone.
- **Sign-in tries** forget the oldest name when their list is full, instead of making every newcomer wait, so made-up names cannot lock real hosts out.
- **HTTPS only:** `Strict-Transport-Security` for a year. Slow requests are cut off after 20 seconds; live channels lift that limit.
- **Word filter:** also on word-cloud words (hidden until the host shows them) and quiz names (refused). It sees through digits and look-alike letters and letters spaced apart. Zero-width characters are removed from names; control and direction characters are removed from a host's text.
- **Helper links** carry their secret after `#`, so proxies never log it. The page hands it to the server once, which keeps it in a cookie. Older links still work.
- **Behind a proxy, the app answers only its proxies:** the addresses in `TRUSTED_PROXIES`, or private networks when none are named, plus the container itself for its health check. Anyone else gets a 403 that names their address and the setting to change, and the log names it too, at most once in ten minutes per address. Most self-hosted apps leave this to the firewall; we do it in the app as well, so a port left open by mistake gives a stranger nothing, at home or on a server.
- **Three ready-made setups**, so nobody has to work out the safe one: Caddy on the same server (only 80 and 443 open, automatic HTTPS), a Cloudflare Tunnel (nothing open), or a proxy the owner already runs (the app's port open, answering only that proxy).
- **The container:** the filesystem is read-only, all capabilities are dropped except the three needed to hand the data folder to its own user, the data folder is `0700`, processes and logs are capped.

## Why
Three reviews (application, infrastructure, attacker) before running on a public server found that phones could invent their own codes, that made-up sign-in names could lock hosts out, and that the example setup published the port to every network.
