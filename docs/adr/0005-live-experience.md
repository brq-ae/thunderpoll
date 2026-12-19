# ADR-0005: The live experience

- **Status:** accepted
- **Date:** 2026-12-19
- **Deciders:** project owner
- **Input:** three-round debate by six expert reviewers (UI/UX, speed, reliability, security, accessibility, Apple design). Paper walkthroughs only; nothing has been tested with real people or devices.

## Decided by the owner
1. **Poll results** are hidden until the host shows them, which also closes voting. The host can switch any poll to live results. Live bars stay hidden below 5 votes. Typed answers are never live.
2. **Quiz timer.** At zero only the speed bonus ends; a correct answer can still be given until the host reveals. 800 points for correct, up to 200 for speed. Anyone can privately tap "More time" for up to 3 times the limit in total. The host can override it with a second, confirming press. A strict option closes at zero; "More time" still applies. The host sets the time per question; default 30 seconds.
3. **The host always reveals** the quiz answer, including in strict quizzes.
4. **Leaderboard** steps sit inside the quiz, halfway and at the end by default. The host can move, remove or add them, and previews the top five names privately first.
5. **Word cloud** stays hidden until the host shows it, which closes entry.
6. **Nicknames appear only in quizzes.** Questions are anonymous unless the person adds their name. Votes never carry a name, including on host screens and in exports. The app never claims to be completely anonymous: whoever runs the server could still find out, and small groups can give people away.
7. **Q&A approval** is chosen when opening Q&A: "Open to everyone" or "Approve first". Filter matches always wait. Nothing typed reaches the big screen until the host shows it.
8. **Helper (moderator) link** in version one: no account, can approve, hide and suggest questions, cannot run polls or end the event, can be cancelled at any time.
9. **Rehearse mode** is a separate, clearly marked copy with its own link. Everything in it is discarded.
10. **Wrong quiz answer.** The host can correct it and scores update, accept an extra typed answer, or cancel the question.
11. **Finished polls stay final.** Once results are shown, voting never reopens; the host runs a fresh copy.

## Supporting rules from the debate, presented to the owner without objection
- Phones carry everything the big screen shows. "Saved" appears only when true. Refresh or a locked phone returns the person to the same place.
- At most six permanent live controls: main button, Undo, Ask now, Questions, Screen, People. The main button names its effect and ignores accidental double presses.
- Any signed-in device can take over from a failed one. The big screen never shows an error.
- Polls and quizzes share one list; a quiz is one item holding its questions. There is no "Advanced" section.
- Poll types: multiple choice, Scale (replacing rating and sliding scale), word cloud, open text.
- Signature moment: the answer count climbs, the host presses once, and the big screen and phones reveal together.
- No glass or blur effects.

## Later
Team quizzes, separate Arabic and English versions of each question, show-of-hands counts, automatic advance, stream-delay switch.

## Release conditions
Test with a keyboard, screen readers and native Arabic speakers, on real phones, and with at least five first-time hosts. Load test 300 people joining and voting together.
