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

## On a public server

`compose.proxy.yml` already keeps the app safe by default: only the server itself can reach port 12103, the container cannot change its own files, and the data folder is closed to other users. Around it:

1. **Firewall:** allow only ports 22, 80 and 443 (only 22 with a Cloudflare Tunnel). Docker's published ports skip ufw, which is why the compose file binds to `127.0.0.1`.
2. **A proxy with HTTPS on the same server,** for example Caddy. Live updates must not be buffered:
   ```
   quiz.example.com {
       reverse_proxy 127.0.0.1:12103 {
           flush_interval -1
       }
   }
   ```
3. **`TRUSTED_PROXIES`** tells the app whose note about a visitor's address to believe, so its limits apply per visitor: `private` for a proxy or tunnel on the same server or network, plus `cloudflare` if the site goes through Cloudflare. Without it, limits per address are left out.
4. **SSH:** keys only, no passwords. Turn on automatic security updates.
5. **Backups:** copy the `data` folder off the server every night, encrypted, and try a restore once. It holds every event and account.

## Decisions

The reasons behind the design are in [docs/adr](docs/adr).

## Licence

[Common Public Attribution License 1.0](LICENSE). Anyone may use Thunderpoll, including commercially, as long as the on-screen credit stays.
