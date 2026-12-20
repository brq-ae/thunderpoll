# ADR-0015: The privacy page

- **Status:** accepted
- **Date:** 2026-12-20
- **Deciders:** project owner

## Decision
- Every installation has a privacy page at /privacy, in plain words, in English and Arabic. The front page, the join page and the host pages link to it.
- The admin fills in who runs the site, a contact address, and whether it goes through Cloudflare. Nobody's details are in the code, so a copy never shows another person's name.
- The text describes what the app really does. A change to what is stored, or for how long, must change this text too.
- Backups the app makes before updates are deleted after 30 days, so deleted events do not live on in them.

## Still open
- A lawyer has not checked the wording.
