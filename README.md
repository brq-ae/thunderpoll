# Thunderpoll

Live polls, quizzes and questions for any audience, on your own server. English and Arabic.

**Early development.** The app starts and shows a status page. Events are not ready yet.

## Build and check

You need Go 1.27 and Node 26.

```sh
(cd web && npm ci && npx playwright install chromium)
scripts/check.sh
DEV=true bin/thunderpoll     # then open http://localhost:12103
```

## Run in Docker behind a proxy or tunnel

Change `DOMAIN` in `compose.proxy.yml`, then:

```sh
docker compose -f compose.proxy.yml up -d --build
```

Point your proxy or tunnel at port 12103. Automatic HTTPS without a proxy comes later; see the [build plan](docs/build-plan.md).

## Decisions

The reasons behind the design are in [docs/adr](docs/adr).

## Licence

[Common Public Attribution License 1.0](LICENSE). Anyone may use Thunderpoll, including commercially, as long as the on-screen credit stays.
