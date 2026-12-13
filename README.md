# Reckoner

Reckoner records what happened after a Solana token was listed, launched or named, so you can see which signals held up.

**Live:** https://reckoner.35.238.233.75.sslip.io

**Video:** https://www.loom.com/share/9fe3d10be290481cb4d0279f0565d43e

## Run it

1. Copy the settings file:

   ```sh
   cp .env.example .env
   ```

2. Put your keys in `.env`, after each equals sign:

   | Key | What it is | Where to get it | Needed? |
   | --- | --- | --- | --- |
   | `COINGECKO_API_KEY` | CoinGecko API key, Analyst plan or higher. | https://www.coingecko.com/en/api/pricing | Yes, to collect |
   | `SOLANA_RPC_URL` | Solana mainnet RPC address. | Any Solana RPC provider. | Optional, but recommended. Without it Reckoner uses Solana's public node, which may refuse the calls that send each edition's memo. |
   | `RECKONER_ADMIN_TOKEN` | Token for the operator controls. | Any long random string, for example from `openssl rand -hex 32`. | Optional. Empty: Reckoner makes one on first start. |

3. Start Reckoner:

   ```sh
   docker compose up -d
   ```

   Open http://127.0.0.1:8802.

The first start builds the image, which takes a few minutes, and makes the database tables. Postgres runs in Docker beside Reckoner and keeps its data in `./data`. Without the CoinGecko key, Reckoner shows one setup page that names it and calls nothing. Everything scheduled runs inside the containers: collecting, the daily edition, its memo and the nightly database dump. If you change a key in `.env` later, run `docker compose up -d` again.

**A fresh copy starts empty.** Reckoner records what happens from the moment it starts, so its pages fill as time passes: the first lists within 15 minutes, the hour and 6-hour results the same day, the day-later results after 24 hours, the first edition at 00:20 UTC the next night, and launch survival at 3 days and a week. The pictures below are from a copy that has recorded since 4 December 2026.

**Your own Postgres.** Uncomment these two lines in `.env`, fill in your database, and run `docker compose up -d`. No Postgres container starts. The database user must be able to create tables. A database on the same machine is reached as `host.docker.internal`.

```sh
COMPOSE_FILE=compose.yaml:compose.db-external.yaml
DATABASE_URL=postgres://USER:PASSWORD@HOST:5432/DBNAME?sslmode=require
```

**Keys as files.** You can leave a key empty in `.env` and put it in a one-line file in `./data/keys` instead: `coingecko_api_key`, `solana_rpc_url` or `reckoner_admin_token`. A value in `.env` wins over its file. Reckoner reads a file again before each use, so a key added while it runs is picked up within a minute.

**The edition publisher.** Reckoner makes its own key, `reckoner_publisher.json` in `./data/keys`, once it collects and its Solana node answers. It signs each edition's memo. Its address is in the log. Send it a little SOL. Without SOL, editions are still written, but no fingerprint goes to Solana.

**After an update.** Run `docker compose up -d --build` to rebuild the image.

**A second copy.** Set another `RECKONER_PORT` and `COMPOSE_PROJECT_NAME` in its `.env`.

## What it does

- **Lists.** It saves CoinGecko's and GeckoTerminal's trending, most-searched, gainers, losers and new-pool lists every 15 minutes. It checks each token's price 1 hour, 6 hours and a day after it first appeared, beside random tokens of the same kind.
- **Launchpads.** For each Solana launchpad, it counts how many new tokens are still trading after an hour, a day, 3 days and a week. Every new token is read, so the ones that die are counted too. "Still trading" means the pool still holds $5,000 or more.
- **Narratives.** Once a day it names groups of coins (CoinGecko categories) that start beating Bitcoin together. Their coins and warning signs are frozen on that day, and every narrative stays in the record.
- **Daily editions.** Each night it seals the day before into one file. The file's fingerprint is written to Solana, so anyone can check that it was not changed later.
- **Your wallet.** Paste a Solana wallet address to see which of its buys were on a list, and which narratives its coins are in. Nothing is signed, and the address is not kept.

## What it looks like

The live app on 9 December 2026, signed out.

![Lists: what happened to tokens a day after they hit each list, beside random tokens](screenshots/lists.png)

![Launchpads: how many new tokens still trade after each age](screenshots/launchpads.png)

![Narratives: coin groups against Bitcoin since they were named](screenshots/narratives.png)

![A daily edition, after Verify: your browser read the day's record on Solana itself](screenshots/edition.png)

## How CoinGecko API is used

All market and pool data comes from the CoinGecko API (`pro-api.coingecko.com/api/v3`). The `/onchain` calls are GeckoTerminal's on-chain data. Reckoner saves the lists as they were at each moment, then reads the same tokens again later to see what happened.

| Endpoint | What Reckoner uses it for |
| --- | --- |
| `/onchain/networks/solana/trending_pools` | Solana's trending list, saved every 15 minutes. |
| `/onchain/pools/trending_search` | GeckoTerminal's most-searched pools. |
| `/onchain/networks/solana/new_pools` | The newest Solana pools: the "Newly launched" list. |
| `/search/trending` | CoinGecko's trending coins. |
| `/coins/top_gainers_losers` | CoinGecko's biggest gainers and losers, once an hour. |
| `/onchain/pools/megafilter` | Every new token on each launchpad, hour by hour, so none are missed. |
| `/onchain/networks/solana/pools/multi/{pools}` | Price and pool money of listed tokens and new launches later on. This says if a token is still trading. |
| `/simple/price` | Prices of coins from CoinGecko's lists, which have no single pool. |
| `/onchain/networks/solana/tokens/{token}/info` | A new token's details soon after launch, such as holders. |
| `/onchain/networks/solana/dexes` | Solana's trading venues, to find each launchpad. |
| `/coins/list` | Matches CoinGecko coins to their Solana token addresses. |
| `/coins/categories` | Every coin group's size and volume each day, to spot narratives. |
| `/onchain/categories` and `/onchain/categories/{id}/pools` | GeckoTerminal's token groups and their Solana pools, for the Solana view of narratives. |
| `/coins/markets` and `/coins/{id}/market_chart` | The coins in each narrative, their price history, and Bitcoin's and SOL's prices to compare with. |
| `/global`, `/global/market_cap_chart` and `/global/fear_and_greed_chart` | The whole market's size, history and mood, saved with each day's record. |
| `/onchain/networks/solana/wallets/{wallet}/trades` | A pasted wallet's last 100 trades, to show which buys were on a list. |
| `/onchain/wallets/{wallet}/balances` | A pasted wallet's holdings, to show which narratives its coins are in. |
| `/key` | How many calls are left this month. |

Each table and chart carries its credit: "Data provided by CoinGecko" for prices, coins and coin groups, and "On-chain data provided by GeckoTerminal" for pools, trades and holders, linked.

## How Solana is used

- It watches the launchpads pump.fun, Meteora DBC, Raydium LaunchLab and the sites built on it, plus Stonk, Bags, LetsBonk, Moonshot and Moonit.
- For every launch it reads the token and its pool straight from Solana (`getMultipleAccounts`). The pool names the wallet that made the token, and tells apart launchpads that share one venue.
- It reads the largest holders (`getTokenLargestAccounts`), to show when the creator or ten wallets hold too much, and checks the Token and Token-2022 programs for risky powers: minting more, freezing holders or taxing transfers.
- Each night it writes the day's SHA-256 fingerprint to Solana as a memo, signed by Reckoner's own publisher key.
- The Verify button on each edition reads that memo from your own browser (`getTransaction`) and checks it against the file. Nothing goes to Reckoner. `GET /api/editions/<day>/memo` gives the signature and the signer.

Reckoner is a record of what happened. It is not advice.

## What you need

- Docker, and Docker Compose 2.24.4 or later. The compose files use `env_file` with `required` and `!override`, which need that version.
- The keys listed in Run it.
- A little SOL for the edition publisher, if you want each edition's fingerprint on Solana.

## Keeping data

Everything Reckoner keeps is in `./data`:

| Folder | What it holds |
| --- | --- |
| `postgres/` | The database (bundled Postgres only). |
| `keys/` | Key files, and the keys Reckoner makes. |
| `editions/` | Each edition's files. |
| `records/` | The daily list and narrative files whose fingerprints go to Solana. |
| `backups/` | A database dump each night. It holds wallet addresses, so keep it private. |

To back up, copy `./data`, or keep the nightly dumps. To restore a dump into a fresh copy with the bundled Postgres:

```sh
docker compose up -d db
docker compose exec -T db sh -c 'pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists' < data/backups/<dump file>
docker compose up -d
```

With your own Postgres, run `pg_restore --clean --if-exists -d "$DATABASE_URL" <dump file>`.

## Settings

Put these in `.env`. Docker Compose reads the ones marked *compose*. The app reads the rest.

| Variable | What it does | Default | Required |
| --- | --- | --- | --- |
| `COINGECKO_API_KEY` | CoinGecko API key. Empty: the file `coingecko_api_key` in the keys folder. | none | Yes, to collect |
| `SOLANA_RPC_URL` | Solana mainnet RPC address. Empty: the file `solana_rpc_url`, else Solana's public node. | `https://api.mainnet-beta.solana.com` | No |
| `RECKONER_ADMIN_TOKEN` | Token for the operator controls. Empty: the file `reckoner_admin_token`, which Reckoner makes on first start. | made on first start | No |
| `POSTGRES_PASSWORD` | Password of the bundled Postgres. `.env.example` sets one that works. *compose* | a local-only password | No |
| `DATA_DIR` | Folder for the database, keys, editions, records and dumps. | `./data` | No |
| `KEYS_DIR` | Folder of the key files. | `./data/keys` | No |
| `RECKONER_PORT` | Port on 127.0.0.1 that Reckoner answers on. *compose* | `8802` | No |
| `COMPOSE_PROJECT_NAME` | Compose project name. Change it, and the port, to run a second copy. *compose* | set in `compose.yaml` | No |
| `COMPOSE_FILE` | Set to `compose.yaml:compose.db-external.yaml` to use your own Postgres. *compose* | bundled Postgres | No |
| `DATABASE_URL` | Your own Postgres. Used with the line above. With the bundled Postgres, compose sets it. | set by compose | With your own Postgres |
| `DATABASE_WAIT` | How long Reckoner waits for the database at start. | `2m` | No |
| `BACKUP_AT` | Time of the nightly database dump, in UTC. *compose* | `03:15` | No |
| `BACKUP_KEEP` | How many nightly dumps are kept. *compose* | `7` | No |
| `BACKUP_NOW` | Set to `1` to make one dump as soon as the backup container starts. *compose* | empty | No |
| `RECKONER_DAILY_CALLS` | CoinGecko calls a day for the whole app. Lower it if your key is shared. | `12500` | No |
| `RECKONER_CLUSTER` | The Solana cluster memos are written to. The RPC must serve it. | `mainnet-beta` | No |
| `RECKONER_AUTO_ANCHOR` | Set `false` to write editions without sending their memos. | `true` | No |
| `RECKONER_BROWSER_RPC` | A public RPC the browser may read to verify an edition, after Reckoner's own read. | a public node that answers browsers | No |
| `PUBLISHER_KEY_FILE` | Where the publisher key is kept. | `reckoner_publisher.json` in the keys folder | No |
| `RECKONER_DOMAIN` | The public name Reckoner is served under. Wallet sign-in works under that name, or on localhost when it is empty. | empty | No |
| `RECKONER_TRUST_PROXY` | Set `true` behind a reverse proxy. The visitor's address is then the last `X-Forwarded-For` entry. | `false` | No |
| `RECKONER_RECORDS` | Folder of the daily record files. | `records` in the data folder | No |

Inside the container the image also sets `RECKONER_ADDR` (`:8802`) and `RECKONER_WEB` (`/app/web/build`). You do not need to change these.

## Operator controls

Reckoner has no admin pages. The operator controls are API only. They use `RECKONER_ADMIN_TOKEN` from `.env`. When that is empty, Reckoner writes a random token to `data/keys/reckoner_admin_token` on first start and uses that. Send the token as a bearer token. Without it, every control answers 404.

```sh
T="Authorization: Bearer $(cat data/keys/reckoner_admin_token)"   # or the value of RECKONER_ADMIN_TOKEN
curl -H "$T" http://127.0.0.1:8802/api/ops                         # loops, CoinGecko calls today, keys in place, publisher balance
curl -H "$T" http://127.0.0.1:8802/api/pipeline                    # what each part has collected
curl -H "$T" -X POST http://127.0.0.1:8802/api/collect/pause       # pause collecting
curl -H "$T" -X POST http://127.0.0.1:8802/api/collect/resume      # start again
```

## Daily limits

Reading Reckoner's pages never calls CoinGecko or Solana. The limits are on wallet checks, which do.

- **Signed out:** 3 wallet checks a day. Every browser on one network address shares 5.
- **Signed in:** 25 wallet checks a day. You also see each list's whole history, not only the newest 7 days, and you can follow lists and keep notes.
- **One wallet:** its trades and its holdings can each be read 10 times a day, by everyone together.
- A check counts only when it answers. Opening a wallet read in the last 10 minutes costs nothing.
- The limits reset at 00:00 UTC.

## Development

Go 1.26 and Node 22.17 or later.

```sh
make check    # gofmt, go vet, every test against a throwaway Postgres, and a scan for secrets
make test     # the tests only
make drill    # the memo path on a local Solana test validator
```

`make test` starts a throwaway Postgres on 127.0.0.1:5542 and removes it after. `make drill` sends memos to a local test validator. To run the drill against another node, set `RECKONER_DRILL_RPC` (default `http://127.0.0.1:5892`). `RECKONER_DRILL_WAIT` sets how long it waits for the key to be funded when an airdrop fails (default 15m).

The web pages are a SvelteKit app in `web/`. Its dev server runs on http://127.0.0.1:18803 and sends `/api` to a core on 127.0.0.1:18802 (`RECKONER_DEV_CORE` changes that address):

```sh
cd web && npm ci && npm run dev
cd web && npm run check && npm test
```

## Licence

Apache License 2.0. See [LICENSE](LICENSE).

Fonts: Source Serif 4, Inter and JetBrains Mono, each under the SIL Open Font License 1.1 (`web/static/fonts/OFL-*.txt`).
