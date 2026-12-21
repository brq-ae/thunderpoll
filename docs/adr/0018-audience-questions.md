# ADR-0018: Audience questions and the helper link

- **Status:** accepted
- **Date:** 2026-12-21
- **Deciders:** project owner
- **Builds on:** ADR-0005, decisions 6, 7 and 8, and the approved mockup

## Decision
- The host opens questions in one of two ways: "Open to everyone" shows them at once, and "Approve first" holds each one. The host can switch or close at any time.
- People ask up to 160 characters, anonymously unless they add a name of up to 30. One person can send at most 20 questions to an event.
- A short word list in English and Arabic holds questions back for approval, even when questions are open to everyone. It only holds: a person always decides, and sees why a question waits. The list is in `internal/live/filter.go`.
- Everyone sees approved questions, most liked first, and can like each one once.
- The host can put one approved question big on the screen. Hiding it takes it off.
- The helper link has no account. With it, a helper can approve, hide and suggest questions to the host. A helper can't put questions on screen, run polls or end the event. The host can cancel the link at any time, and it stops working when the event ends.

## After the event
- Questions lose their link to phones and keep their number of likes. Questions that were hidden or never approved are left out of the results. Names added to questions are deleted after 30 days, like quiz names.

## Not built yet
- Marking a question as answered, replies, and editing a question.
