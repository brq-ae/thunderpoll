# ADR-0012: Accounts and signing in

- **Status:** accepted
- **Date:** 2026-12-20
- **Deciders:** project owner

## Decision
- Hosts sign in with a username and password they choose on a sign-up page. No email address is asked for.
- A setup code from the app's log is needed only for the first account, which becomes the admin. Without it, a stranger could claim a new public server first.
- Other hosts will join through an invitation link and the same kind of page (ADR-0003).
- People joining an event never need an account.

## How it is protected
- Usernames: 3 to 30 letters or digits of any language, and . _ - with upper and lower case treated the same.
- Passwords: at least 10 characters, stored only as a salted Argon2id hash.
- Five free tries per name, then a wait that grows to 30 seconds. Devices that signed in before are counted separately, so a stranger cannot keep the real person out. Never per internet address, because a whole room can share one.
- A browser stays signed in for 30 days. Changing the password signs out every other device.
- A forgotten password is reset with a command on the server.
