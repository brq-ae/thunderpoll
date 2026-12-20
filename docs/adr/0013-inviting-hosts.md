# ADR-0013: Inviting hosts, and what the admin can see

- **Status:** accepted
- **Date:** 2026-12-20
- **Deciders:** project owner
- **Amends:** ADR-0003 and ADR-0012

## Decision
- The admin can invite and remove hosts, but cannot see their events, questions or results. People answer more honestly when only their own host sees the results.
- The admin sees each host's username and the day they joined, nothing more.
- The app says openly that whoever runs the server could still reach the data.

## How invitations work
- An invitation is a link. It works once, for 7 days, and can be cancelled.
- The secret part comes after the # in the link, so it never reaches a proxy's log. The server keeps only a hash, so the link is shown once.
- Removing a host signs them out, ends any event they have live, and deletes their account, events and results for good. The admin's own account cannot be removed.

## Not built yet
- Open sign-up, the option mentioned in ADR-0003.
