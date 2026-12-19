# ADR-0006: Controlling join codes and ending events

- **Status:** accepted
- **Date:** 2026-12-19
- **Deciders:** project owner
- **Amends:** ADR-0004. Links still stay open until the event closes by default, with optional expiry, subject to the exceptions below.

## Decision
- **Stop code:** nobody new can join. Everyone already in stays in.
- **New code:** creates a fresh link at any time. People already in are not disturbed.
- **New code and clear the room:** for emergencies, after confirmation. Everyone must scan again; returning phones keep their quiz name and score.
- The app does not trace who shared a code, because that would work against anonymity.
- A started event ends by itself after 24 hours with no host action and nobody connected. Prepared events that never started are unaffected.
- Ending an event closes its link and erases the connection between people and their questions and votes.
- An ended event can be reopened for 24 hours with quiz names and scores intact.
