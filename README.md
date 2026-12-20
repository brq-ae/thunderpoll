# Thunderpoll

Live polls, quizzes and questions for any audience, on your own server. English and Arabic.

**Early development.** You can run a trial event with live polls: phones join by QR code or number, the host runs the questions, and a big screen shows them. Accounts, saved events, word clouds, quizzes and audience questions come later.

## Build and check

You need Go 1.27 and Node 26.

```sh
(cd web && npm ci && npx playwright install chromium)
scripts/check.sh
DEV=true bin/thunderpoll     # then open http://localhost:12103/host, code DEVE-LOPM-ENT2
```

## Run in Docker behind a proxy or tunnel

Change `DOMAIN` in `compose.proxy.yml`, then:

```sh
docker compose -f compose.proxy.yml up -d --build
```

Point your proxy or tunnel at port 12103. To run the trial event, open `/host` on your web address and enter the host code from the log:

```sh
docker compose -f compose.proxy.yml logs app
```
 Automatic HTTPS without a proxy comes later; see the [build plan](docs/build-plan.md).

## Decisions

The reasons behind the design are in [docs/adr](docs/adr).

## Licence

[Common Public Attribution License 1.0](LICENSE). Anyone may use Thunderpoll, including commercially, as long as the on-screen credit stays.
