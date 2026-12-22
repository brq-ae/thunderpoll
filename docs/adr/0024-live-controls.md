# ADR-0024: Clearer live controls

- **Status:** accepted
- **Date:** 2026-12-22
- **Deciders:** project owner

## Decision
- The question the main button starts is shown above it in an "Up next" card ("Up next · 3 of 6"). The button says only what it does: "Start question 3", "Let people answer now", "Show results", "Show the correct answer". Its spoken name still includes the question. When every question is done, "End the event" becomes the main button.
- There is still one main button. It is the same element in every step, so focus stays on it, and a press within 700 ms of it changing is still ignored. A screen reader is told once when what is on the big screen changes.
- "Undo start" is a quiet text button, away from the main button.
- The draft page starts with "Open the event" and "Rehearse"; the questions follow.
- The live page: what is on the big screen, Up next, the main button and the small buttons, then joining, audience questions (folded to one line until opened), the question list, "+ Add" (the add buttons behind one button), and "End the event".
- The question list tags "On the big screen" and "Up next". Any other question can be started from its row; that asks once. While a question runs, nothing in the list can be moved or deleted.
- On a laptop (64rem and wider) the controls are a column of their own that stays in place, and the rest scrolls beside it. On a phone the main button stays at the bottom of the screen, except while typing or when text is so large that it would cover too much.
- On the big screen the question stays where it will be from the first moment of a quiz's reading time; a countdown stands where the answers will appear, and they fade in there.

## Why
The host read "Start: <question>" as something about the question to find and press, the controls were mixed with the list, and the big screen moved the question just as people were reading it. Three reviews (a live host, a designer and a critic) agreed on the core of this.
