# ADR-0019: Quick questions, join codes, downloads and new-password links

- **Status:** accepted
- **Date:** 2026-12-21
- **Deciders:** project owner
- **Builds on:** ADR-0005, decision 10, and the approved mockup

## Quick questions
- "Ask now" offers four types: yes or no, A to D, a 1 to 5 scale, and a word cloud. The host says the question aloud, and it starts at once, right after the one before it in the list.
- It works in rehearsals too, so hosts can try it.

## Join codes
- Stopping joining turns away newcomers. People already in stay in.
- A new code replaces the old one for newcomers. Old codes keep working for people already in.
- "New code and clear the room" retires every earlier code, so everyone joins again. Their answers so far are kept.

## Downloads
- Results download as a CSV file with a byte order mark, so Excel shows Arabic correctly. Anything typed that a spreadsheet could run as a formula is made harmless.

## New-password links
- The admin makes a link for one host. It works once, for 7 days, and works like an invitation. Using it signs that host out everywhere else.
- The admin can't make one for themselves: they use the command on the server.
