# Changelog

Every release is listed here, newest first.

## v0.16.1 "Poker Face", 2026-12-28

- The instructions for AI now ask for fair quiz answers: all about the same length and style, every wrong answer believable, and the right one in a different place each time. AI tends to make the right answer the longest, and people noticed.
- The example in those instructions no longer has the longest answer as the right one.

## v0.16.0 "Second Chance", 2026-12-24

- Undo and Redo for preparing questions: deleting, adding, moving, editing and setting timers. Each press takes back one step, the last one first, so after deleting five questions you can bring back only the last one.
- A deleted question comes back in its old place, from the bin, for a day.
- Undoing an edit puts the question back as it was when you opened it. If another device changed it since, Undo says so and changes nothing.
- Ctrl+Z (⌘Z on a Mac) and Ctrl+Shift+Z work outside text boxes; inside them they still undo typing.
- The Undo message waits while the pointer or keyboard is on its button.
- After a delete or an undo, keyboard and screen reader users stay in the list, and the result is read out.
- Cancelling the helper link asks for a second press.
- The privacy page says how long a deleted event or question can be brought back.

## v0.15.1 "Ready to Go", 2026-12-24

- Ready-made images on Docker Hub (`brqae/thunderpoll`) and GitHub (`ghcr.io/brq-ae/thunderpoll`), for ordinary and ARM servers, published with every release.
- Installing is now: download one setup file, put in your address, start it. No building on your server, and updating is one command.

## v0.15.0 "Lightning Rod", 2026-12-23

- Three ready-made setups: with Caddy on your own server (HTTPS by itself), through a Cloudflare Tunnel (no open port), or behind a proxy you already run. All of them lock the container down.
- Behind a proxy, Thunderpoll answers only that proxy, so an open port gives strangers nothing. If your proxy is refused, the page and the log say which address to add.
- Phones can no longer make up their own codes: "Stop joining" now really keeps newcomers out.
- Limits against scripts: on new people, answers, questions, likes, wrong join codes and failed sign-ins. A whole room on one Wi-Fi stays well within them.
- Nobody can keep hosts from signing in by trying many made-up names.
- The word filter now also checks word clouds and quiz names, and sees through tricks like "sh1t" or spaced-out letters.
- Helper links keep their secret out of server logs. Links already sent still work.
- Browsers are told to use HTTPS only.
- New setting `TRUSTED_PROXIES`, so limits apply per visitor behind a proxy or Cloudflare.

## v0.14.0 "Front of House", 2026-12-22

- Up next: the question the main button starts is shown above it, and the button says only what it does, such as "Start question 3".
- On a laptop, your controls stay in place on one side while the questions scroll on the other. On a phone, the main button stays at the bottom of the screen.
- The draft page starts with "Open the event" and "Rehearse".
- Start any question from the list, out of turn; it asks once. While a question runs, nothing in the list can be moved or deleted.
- The list shows which question is on the big screen and which is up next.
- Audience questions fold into one line, and the add buttons sit behind one "+ Add" during an event.
- Quiz reading time on the big screen: the question stays still, a countdown shows where the answers will appear, and they fade in there.
- Clearer words: "Let people answer now", "Show the correct answer", "Ask a quick question". "Undo start" is quieter and further from the main button.
- Screen readers hear when the big screen changes, and focus stays on the main button.

## v0.13.1 "Two Hands", 2026-12-21

- Rehearse with two devices: your other devices see the running rehearsal ("Rehearsing now", "Go to the rehearsal") on Your events and at the top of the event, instead of starting a second one.
- Starting a new rehearsal while one runs now says that it ends the one running on every device.

## v0.13.0 "Second Wind", 2026-12-21

- Your events has tabs: Events, Account, Privacy and Hosts, instead of one long page.
- A clear "← Your events" button inside each event, and an ✕ to close the AI box.
- Discard a draft event from its top, with undo. A new event you leave empty is no longer kept.
- Set timers: change the seconds and the strict rule of many quiz questions at once, before they start.
- A Strict tick on each quiz question, next to its other buttons.
- +15 s and +30 s while a quiz question runs, for every phone and the big screen at once.
- The AI now asks you how many seconds timed questions get, and whether the limit is strict.

## v0.12.0 "Ghostwriter", 2026-12-21

- Create with AI: copy the instructions, give them to any AI chat with your material, and paste its answer back. The AI suggests a plan first, and writes the event when you agree.
- See a preview before anything is made. If something is wrong, Thunderpoll says what, in words you can pass back to the AI.
- Copy for AI: any event can go to an AI with the instructions, to improve it or add to it.
- Add questions with AI, before an event starts. Questions the event has already are never changed or added twice.

## v0.11.1 "Six Shades", 2026-12-21

- New answer colours to match the logo: violet, yellow, sky, coral, mint and orange. Each letter is chosen to stay easy to read on its colour.

## v0.11.0 "True Colours", 2026-12-21

- The final logo: a lightning bolt and a speech-bubble P, in violet and yellow.
- New colours from the logo, everywhere. Violet leads in light mode and yellow in dark mode, so both stay easy to read.

## v0.10.0 "In Their Words", 2026-12-21

- Open text: people answer in their own words, up to 200 characters. Only you see the answers until you show them, and you can hide any of them.
- Answers with rude words stay hidden unless you show them.
- The big screen shows six answers at a time and turns the page by itself.
- Ask now can start an open text question too.
- Tested: another device can take over the event if your laptop fails.

## v0.9.0 "Ready Room", 2026-12-21

- Ask now: say a question aloud, tap yes or no, A to D, a scale or a word cloud, and it starts at once.
- Download the results as a spreadsheet, in English or Arabic.
- Stop new people joining, or give the event a new join code. People already in stay in, unless you clear the room.
- A new password link for each host on the admin page, so nobody needs the server to get back in.

## v0.8.0 "Open Floor", 2026-12-21

- Audience questions: people send questions from their phones and like the ones they want answered most. You choose "Open to everyone" or "Approve first".
- Questions with rude words always wait for approval, and you see why.
- Put one question big on the screen, and take it off again.
- A helper link: someone else can approve and hide questions from their own phone, without an account. Cancel it at any time; it stops when the event ends.
- The results list the questions everyone saw, with their likes.

## v0.7.0 "Word Play", 2026-12-21

- Scales: people choose a point from 1 to anywhere up to 10, with a label at each end. The results show the average and one column for each point.
- Word clouds: everyone sends a word or two. Only you see the words as they come in, and you can hide any of them before the room does.
- The same word counts once, whatever capitals, accents or Arabic letter forms people used.

## v0.6.1 "New Spark", 2026-12-21

- A new app icon: a speech bubble with a lightning bolt. It stands in until the final logo is chosen.

## v0.6.0 "Game On", 2026-12-20

- Quiz questions, with a timer and points for being right and fast. People choose an answer or type it.
- A leaderboard whenever you want one, and a podium at the end.
- Everyone gets a made-up name, which they can change. You see the top names first and can replace any of them.
- "More time" for anyone who needs it, and strict quizzes that close when the time is up.
- A wrong answer can be put right afterwards: choose another, accept one more, or don't count the question. The scores follow.
- The app deletes its own backups after 30 days.

## v0.5.2 "Plain Words", 2026-12-20

- A privacy page in plain words, in English and Arabic, linked from the front page, the join page and the host pages.
- The admin fills in who runs the site and how to reach them, under "Privacy page" on the host page.

## v0.5.1 "Way Out", 2026-12-20

- The big screen's closing page has a small "Exit full screen" button.

## v0.5.0 "Good Company", 2026-12-20

- The admin can invite other hosts with a link. Each link works for one person, for 7 days, and can be cancelled.
- Every host has private events. Not even the admin can open another host's events or results.
- The admin can remove a host. This deletes their account and events, and ends anything they have live.

## v0.4.0 "Dress Rehearsal", 2026-12-20

- Rehearse an event before the day, on a separate copy with its own code.
- The phones, the big screen and the host's page all say it is a rehearsal.
- Finishing erases its answers at once, and the copy soon after. The real event is not touched.

## v0.3.0 "Your Own Events", 2026-12-20

- A home page with all your events: live now, ready to run, and finished.
- Make an event, name it, and choose the language of its big screen. A sample event is there to try.
- Write, change, reorder and delete questions. Everything saves by itself, also after a lost connection.
- People who scan the code early wait, and are let in when you open the event.
- End an event to see all its results. Ending also erases who gave which answer. It can be opened again for 24 hours.
- Copy an event without its answers, or delete it, with Undo.
- An event left alone for a day, with nobody connected, ends by itself.
- A calmer front page.
- The trial event from earlier versions moves into your list.

## v0.2.0 "Your Own Account", 2026-12-20

- Create your account on a sign-up page, with a username and password you choose.
- A setup code is needed only for that first account. The log shows a link with it filled in.
- Sign in and out, and change your password. Changing it signs out your other devices.
- Guessing passwords is slowed down, without locking out the real person.
- Forgotten password: one command on the server makes a new one.
- The code that used to sign the host in is gone.

## v0.1.0 "First Live Poll", 2026-12-20

- Join by QR code or six-digit number, with nothing to install.
- Run a trial event: start a question, show or hide the results, undo a start, add questions.
- The big screen and every phone reveal the results together.
- Answers survive lost signal, a refresh and an app restart.
- English and Arabic, light and dark.
- Runs in one container behind a proxy or tunnel.

Not included yet: accounts, saved events, word clouds, quizzes, audience questions, and automatic HTTPS without a proxy.
