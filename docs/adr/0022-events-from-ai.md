# ADR-0022: Events written by any AI

- **Status:** accepted
- **Date:** 2026-12-21
- **Deciders:** project owner

## Decision
- A host copies instructions from Thunderpoll, gives them to any AI chat with their material, and pastes the AI's answer back. Thunderpoll does not call any AI itself and sends nothing anywhere.
- The instructions are written by the app, from the question types it has, so they never fall behind. They are in English, which every AI follows best; the AI talks to the host in the host's own language.
- The AI first replies with one short plan (title, language, number and types of questions, timers) and writes the event only after the host agrees.
- The event is one JSON code block: `thunderpoll` (format version, 1), `title`, `language` (`en` or `ar`) and `questions`. Types: poll, quiz, typed, scale, wordcloud, opentext, leaderboard, podium. A quiz names its right answer by its text.
- The instructions are strict; Thunderpoll is forgiving where it is safe: it finds the event inside surrounding words or a code block, and accepts a right answer given by its number.
- Nothing is saved before a preview. Problems are listed per question in words the host can pass back to the AI. The same limits apply as in the editor.
- Three uses: create a new draft event; copy any event out, with the instructions, for an AI to improve; add questions to an event before it starts. Adding never changes the questions already there: pasted questions the event has already (same type and wording) are left out and marked in the preview.
- Results and answers never go out with a copied event.
