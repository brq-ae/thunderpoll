# Thunderpoll

**Every voice, in a flash.** Live polls, quizzes and questions for any audience, on your own server. English and Arabic.

![The big screen shows live results while a phone shows the answer just sent](docs/images/hero-en.png)

**Early development.** You can prepare, rehearse and run events with live polls, scales, word clouds, open text, quizzes and audience questions: write events with any AI from your own material, phones join by QR code or number, the host runs the questions, and a big screen shows them.

| Running an event | A word cloud from the room | In Arabic |
|---|---|---|
| ![The host's controls during a question: who is here, who answered, and the next step](docs/images/host-live.png) | ![A word cloud on the big screen, the most common word largest](docs/images/word-cloud.png) | ![The same poll in Arabic, right to left, on the big screen and a phone](docs/images/hero-ar.png) |

## Build and check

You need Go 1.27 and Node 26.

```sh
(cd web && npm ci && npx playwright install chromium)
scripts/check.sh
DEV=true bin/thunderpoll     # then open http://localhost:12103/host#DEVE-LOPM-ENT2
```

## Run it in Docker

Ready-made images for ordinary and ARM servers: [`brqae/thunderpoll`](https://hub.docker.com/r/brqae/thunderpoll) on Docker Hub, also at `ghcr.io/brq-ae/thunderpoll`. Choose the setup that fits, download it, change the lines its first comments point to, and start it:

| Setup | For | Open to the internet |
|---|---|---|
| [`compose.caddy.yml`](compose.caddy.yml) | A server of your own, such as a cloud server. HTTPS comes by itself. | Ports 80 and 443 only |
| [`compose.tunnel.yml`](compose.tunnel.yml) | Anywhere, through a Cloudflare Tunnel | Nothing at all |
| [`compose.proxy.yml`](compose.proxy.yml) | A proxy you already run, maybe on another machine | Port 12103, which answers only your proxy |

```sh
mkdir thunderpoll && cd thunderpoll
curl -fsSLO https://raw.githubusercontent.com/brq-ae/thunderpoll/main/compose.caddy.yml
nano compose.caddy.yml       # your address
docker compose -f compose.caddy.yml up -d
```

The first time, the log shows a link. Open it to choose your username and password:

```sh
docker compose -f compose.caddy.yml logs app
```

After that, sign in at `/host`. To let someone else run their own events, open **Hosts** there and send them an invitation link. Open **Privacy page** there too, and add your name and a contact address for visitors. If anyone forgets their password, run this on the server:

```sh
docker compose -f compose.caddy.yml exec app /thunderpoll reset-password YOUR-USERNAME
```

To update to the newest version:

```sh
docker compose -f compose.caddy.yml pull && docker compose -f compose.caddy.yml up -d
```

To build it yourself from this repository instead, run `docker build -t brqae/thunderpoll:latest .` first.

### Keeping it safe

All three setups lock the container down: it cannot change its own files, has no extra powers, and keeps its data folder to itself.

- **`TRUSTED_PROXIES`** names the proxies the app answers. Anyone else is refused, and the log names the address it refused, so a proxy left off the list is easy to add. It also tells the app whose note about a visitor's real address to believe, so its limits apply per visitor. Use `private` for any machine on your own network, your proxy's own address to be stricter, and add `cloudflare` if your site goes through Cloudflare. Without it, the app answers machines on private networks only.
- **With your own proxy**, give the proxy's machine a fixed address in your router, and make sure the proxy does not buffer live updates.
- **Firewall:** on a server of your own, allow only ports 22, 80 and 443 (only 22 with a tunnel). Use SSH keys, not passwords, and turn on automatic security updates.
- **Backups:** copy the `data` folder off the server every night, encrypted, and try a restore once. It holds every event and account.

## Decisions

The reasons behind the design are in [docs/adr](docs/adr).

## Licence

[Common Public Attribution License 1.0](LICENSE). Anyone may use Thunderpoll, including commercially, as long as the on-screen credit stays.
