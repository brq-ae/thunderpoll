# Thunderpoll

**Every voice, in a flash.** Live polls, quizzes and audience questions for any audience, on your own server. English and Arabic.

![The big screen shows live results while a phone shows the answer just sent](https://raw.githubusercontent.com/brq-ae/thunderpoll/main/docs/images/hero-en.png)

Polls, scales, word clouds, open text, quizzes with a leaderboard and audience questions. Write events with any AI from your own material; phones join by QR code or number; the host runs the questions and a big screen shows them. Everything stays on your server.

## Start

Pick a ready-made setup from the [repository](https://github.com/brq-ae/thunderpoll#run-it-in-docker):

- `compose.caddy.yml`: a server of your own, with HTTPS by itself. Only ports 80 and 443 open.
- `compose.tunnel.yml`: through a Cloudflare Tunnel. Nothing open.
- `compose.proxy.yml`: behind a proxy you already run.

```sh
mkdir thunderpoll && cd thunderpoll
curl -fsSLO https://raw.githubusercontent.com/brq-ae/thunderpoll/main/compose.caddy.yml
nano compose.caddy.yml       # your address
docker compose -f compose.caddy.yml up -d
docker compose -f compose.caddy.yml logs app     # the link to create your account
```

## Tags

- `latest`: the newest release
- `0.15`: the newest 0.15.x
- `0.15.1`: exactly that release

For `linux/amd64` and `linux/arm64`. The image is built from scratch: one program, no shell, running as an ordinary user.

## Settings

| Setting | Meaning |
|---|---|
| `DOMAIN` | Your address, such as `quiz.example.com` |
| `BEHIND_PROXY` | `true` when a proxy or tunnel handles HTTPS |
| `TRUSTED_PROXIES` | The proxies the app answers: `private`, `cloudflare`, addresses or ranges |

Data lives in `/data`. Back it up.

## Licence

[Common Public Attribution License 1.0](https://github.com/brq-ae/thunderpoll/blob/main/LICENSE). Anyone may use Thunderpoll, including commercially, as long as the on-screen credit stays.
