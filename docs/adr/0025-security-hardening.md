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
- **The container:** the port is bound to `127.0.0.1` in the compose file, the filesystem is read-only, all capabilities are dropped except the three needed to hand the data folder to its own user, the data folder is `0700`, and logs are capped.

## Why
Three reviews (application, infrastructure, attacker) before running on a public server found that phones could invent their own codes, that made-up sign-in names could lock hosts out, and that the example setup published the port to every network.
