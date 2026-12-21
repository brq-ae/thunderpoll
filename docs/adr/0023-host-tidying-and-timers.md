# ADR-0023: Ways back, empty events and timers

- **Status:** accepted
- **Date:** 2026-12-21
- **Deciders:** project owner

## Decision
- Your events has tabs: Events, Account, Privacy and Hosts. Events always opens first; Privacy and Hosts show only to whoever manages them.
- Inside an event, a clear "← Your events" button leads back. The AI box closes with an ✕.
- A draft event can be discarded from its top. It asks once, and can be undone straight after: it is deleted like any other event.
- A new event left empty is removed when the host leaves it: still a draft, no questions, and still the name it was given when made. The server checks all three, so nothing with content is ever removed this way.
- Timers can be set on many quiz questions at once, and each quiz question has a Strict tick. Both change only questions that have not started, in a draft or a live event; answers are kept.
- While a quiz question runs, the host can give +15 or +30 seconds. The page sends the new total, not an amount to add, so a double press counts once; a limit is never shortened this way.
- The AI instructions make the AI ask the host how many seconds timed questions get and whether the limit is strict, in plain words, before writing the event.

## Why
The host found no clear way back, empty events piling up, and timers that had to be fixed one question at a time, with no remedy for a timer found too short in front of the room.
