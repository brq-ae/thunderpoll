# ADR-0009: Licence and on-screen credit

- **Status:** accepted
- **Date:** 2026-12-19
- **Deciders:** project owner

## Decision
- The app is open source under the Common Public Attribution License 1.0 (CPAL), which is OSI approved.
- Anyone may use it, including commercially, but credit must always be kept.
- Credit line: "Powered by Thunderpoll · by Brq.ae", linking to https://brq.ae. It appears on the phone's join page, the big screen's welcome and closing screens, the host and admin pages, and exported results. It stays off live questions and results.
- A host's own logo may still appear. This replaces the credit placement in ADR-0007.

## Consequences
- Anyone running a changed version for other people must make their changed source available.
- CPAL guarantees a clear credit each time the app is opened, limited to a copyright notice, up to 10 words, one image and one link. It does not require it on every screen at every moment.
- GPL code cannot be mixed in, so dependencies must be checked for compatible licences.

## Rejected
- MIT: the on-screen credit could be removed.
- AGPL: less direct about on-screen credit.
- PolyForm Noncommercial: bans commercial use, so it is not open source.

## To do before launch
A lawyer checks the final credit wording.
