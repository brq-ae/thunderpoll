# Thunderpoll

Live polls, quizzes and questions for any audience, on your own server. English and Arabic.

**Early development.** You can prepare, rehearse and run events with live polls, scales, word clouds, open text, quizzes and audience questions: write events with any AI from your own material, phones join by QR code or number, the host runs the questions, and a big screen shows them.

## Build and check

You need Go 1.27 and Node 26.

```sh
(cd web && npm ci && npx playwright install chromium)
scripts/check.sh
DEV=true bin/thunderpoll     # then open http://localhost:12103/host#DEVE-LOPM-ENT2
```

## Run in Docker behind a proxy or tunnel

Change `DOMAIN` in `compose.proxy.yml`, then:

```sh
docker compose -f compose.proxy.yml up -d --build
```

Point your proxy or tunnel at port 12103. The first time, the log shows a link. Open it to choose your username and password:

```sh
docker compose -f compose.proxy.yml logs app
```
Automatic HTTPS without a proxy comes later; see the [build plan](docs/build-plan.md).

After that, sign in at `/host`. To let someone else run their own events, open **Hosts** there and send them an invitation link. Open **Privacy page** there too, and add your name and a contact address for visitors. If anyone forgets their password, run this on the server:

```sh
docker compose -f compose.proxy.yml exec app /thunderpoll reset-password YOUR-USERNAME
```

## Decisions

The reasons behind the design are in [docs/adr](docs/adr).

## Licence

[Common Public Attribution License 1.0](LICENSE). Anyone may use Thunderpoll, including commercially, as long as the on-screen credit stays.
