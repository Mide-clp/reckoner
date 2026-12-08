# Reckoner

Reckoner records what happened after a Solana token was listed, launched or named, so you can see which signals held up.

## What it does

- **Lists.** It saves CoinGecko's and GeckoTerminal's trending, most-searched, gainers, losers and new-pool lists every 15 minutes. It checks each token's price 1 hour, 6 hours and a day after it first appeared, beside random tokens of the same kind.
- **Launchpads.** For each Solana launchpad, it counts how many new tokens are still trading after an hour, a day, 3 days and a week. Every new token is read, so the ones that die are counted too. "Still trading" means the pool still holds $5,000 or more.
- **Narratives.** Once a day it names groups of coins (CoinGecko categories) that start beating Bitcoin together. Their coins and warning signs are frozen on that day, and every narrative stays in the record.
- **Daily editions.** Each night it seals the day before into one file. The file's fingerprint is written to Solana, so anyone can check that it was not changed later.
- **Your wallet.** Paste a Solana wallet address to see which of its buys were on a list, and which narratives its coins are in. Nothing is signed, and the address is not kept.

## What it looks like

The live pages on 8 December 2026, signed out.

| | |
|---|---|
| ![Lists: what happened to tokens a day after they hit each list](screenshots/lists.png) | ![Launchpads: how many new tokens still trade after each age](screenshots/launchpads.png) |
| ![One launchpad: pump.fun's launches, moves and survival](screenshots/launchpad.png) | ![Narratives: coin groups against Bitcoin since they were named](screenshots/narratives.png) |
| ![A daily edition, sealed on Solana, with its Verify button](screenshots/edition.png) | ![A launchpad page on a phone](screenshots/phone.png) |

## What you need

- Docker, and Docker Compose 2.24.4 or later. The compose files use `env_file` with `required` and `!override`, which need that version.
- A CoinGecko API key (the Analyst plan or higher). Required to collect. Get it at https://www.coingecko.com/en/api/pricing.
- A Solana mainnet RPC address, from any RPC provider. Optional for collecting. Without it Reckoner uses Solana's public node, which may refuse the calls the publisher needs. To send memos, use your own.
- A little SOL for the edition publisher. Optional. Without it, editions are still written, but no fingerprint goes to Solana.

Reckoner reads each key from a one-line file in the keys folder (`./data/keys` by default):

| File | What goes in it | Who makes it |
| --- | --- | --- |
| `coingecko_api_key` | Your CoinGecko API key. | You |
| `solana_rpc_url` | Your Solana RPC address. | You (optional) |
| `half_life_publisher.json` | The key that signs each edition's memo. Its address is in the log. Send it a little SOL. | Reckoner, once it collects and its Solana node answers |
| `halflife_admin_token` | The token for the operator controls. | Reckoner, on first start |

Reckoner reads a file again before each use, so you can add or change a key while it runs. A file wins over the same key set in `.env`. An empty file counts as missing. Until the CoinGecko key is there, Reckoner shows one setup page that names it and calls nothing. It starts collecting by itself within a minute of the key arriving.

## Run it

With the bundled Postgres, which keeps its data in `./data`:

```sh
git clone <this repo> reckoner && cd reckoner
cp .env.example .env                 # then set POSTGRES_PASSWORD in .env
mkdir -p data/keys
printf '%s' 'YOUR_COINGECKO_KEY' > data/keys/coingecko_api_key
docker compose up --build -d
```

Open http://127.0.0.1:8802. On first start Reckoner makes its database tables itself. Everything scheduled runs inside the containers: collecting, the daily edition, its memo and the nightly database dump. There is nothing to run by hand.

With your own Postgres, uncomment these two lines in `.env` and fill in your database, then run the same `docker compose up --build -d`:

```sh
COMPOSE_FILE=compose.yaml:compose.db-external.yaml
DATABASE_URL=postgres://USER:PASSWORD@HOST:5432/DBNAME?sslmode=require
```

No Postgres container starts. The database user must be able to create tables. A database on the same machine is reached as `host.docker.internal`.

Everything Reckoner keeps is in `./data`:

| Folder | What it holds |
| --- | --- |
| `postgres/` | The database (bundled Postgres only). |
| `keys/` | The keys above. |
| `editions/` | Each edition's files. |
| `records/` | The daily list and narrative files whose fingerprints go to Solana. |
| `backups/` | A database dump each night. It holds wallet addresses, so keep it private. |

To back up, copy `./data`, or keep the nightly dumps. To restore a dump into a fresh copy with the bundled Postgres:

```sh
docker compose up -d db
docker compose exec -T db pg_restore -U halflife -d halflife --clean --if-exists < data/backups/<dump file>
docker compose up -d
```

With your own Postgres, run `pg_restore --clean --if-exists -d "$DATABASE_URL" <dump file>`.

## Settings

Put these in `.env`. Docker Compose reads the ones marked *compose*. The app reads the rest.

| Variable | What it does | Default | Required |
| --- | --- | --- | --- |
| `POSTGRES_PASSWORD` | Password of the bundled Postgres. *compose* | `halflife-local-only` | No, but set your own |
| `DATA_DIR` | Folder for the database, keys, editions, records and dumps. | `./data` | No |
| `KEYS_DIR` | Folder of the key files. | `./data/keys` | No |
| `RECKONER_PORT` | Port on 127.0.0.1 that Reckoner answers on. *compose* | `8802` | No |
| `COMPOSE_PROJECT_NAME` | Compose project name. Change it, and the port, to run a second copy. *compose* | `half-life` | No |
| `COMPOSE_FILE` | Set to `compose.yaml:compose.db-external.yaml` to use your own Postgres. *compose* | bundled Postgres | No |
| `DATABASE_URL` | Your own Postgres. Used with the line above. With the bundled Postgres, compose sets it. | set by compose | With your own Postgres |
| `DATABASE_WAIT` | How long Reckoner waits for the database at start. | `2m` | No |
| `BACKUP_AT` | Time of the nightly database dump, in UTC. *compose* | `03:15` | No |
| `BACKUP_KEEP` | How many nightly dumps are kept. *compose* | `7` | No |
| `BACKUP_NOW` | Set to `1` to make one dump as soon as the backup container starts. *compose* | empty | No |
| `COINGECKO_API_KEY` | CoinGecko key, instead of the key file. | the key file | No |
| `SOLANA_RPC_URL` | Solana RPC address, instead of the key file. | `https://api.mainnet-beta.solana.com` | No |
| `RECKONER_ADMIN_TOKEN` | Admin token, instead of the key file. | made on first start | No |
| `RECKONER_DAILY_CALLS` | CoinGecko calls a day for the whole app. Lower it if your key is shared. | `12500` | No |
| `RECKONER_CLUSTER` | The Solana cluster memos are written to. The RPC must serve it. | `mainnet-beta` | No |
| `RECKONER_AUTO_ANCHOR` | Set `false` to write editions without sending their memos. | `true` | No |
| `RECKONER_BROWSER_RPC` | The public RPC the browser reads to verify an edition. | the cluster's public RPC | No |
| `PUBLISHER_KEY_FILE` | Where the publisher key is kept. | `half_life_publisher.json` in the keys folder | No |
| `RECKONER_DOMAIN` | The public name Reckoner is served under. Wallet sign-in works under that name, or on localhost when it is empty. | empty | No |
| `RECKONER_TRUST_PROXY` | Set `true` behind a reverse proxy. The visitor's address is then the last `X-Forwarded-For` entry. | `false` | No |
| `RECKONER_RECORDS` | Folder of the daily record files. | `records` in the data folder | No |

Inside the container the image also sets `RECKONER_ADDR` (`:8802`) and `RECKONER_WEB` (`/app/web/build`). You do not need to change these.

Reckoner was first called Half-Life. Settings that start with `HALFLIFE_` still work, and the database, its user and the key files keep their first names.

## Operator controls

Reckoner has no admin pages. The operator controls are API only. On first start Reckoner writes a random token to `data/keys/halflife_admin_token`, which turns them on. Send it as a bearer token. Without it, every control answers 404.

```sh
T="Authorization: Bearer $(cat data/keys/halflife_admin_token)"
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

## Data sources

- **CoinGecko and GeckoTerminal.** All market and pool data comes from the CoinGecko API: the lists, prices after a listing, new pools, liquidity, holder counts, launchpad venues, coin categories and a pasted wallet's trades and balances. Each table and chart carries its credit: "Data provided by CoinGecko" for prices, coins and coin groups, and "On-chain data provided by GeckoTerminal" for pools, trades and holders.
- **Solana.** Reckoner reads each new token's mint account, launch pool and largest holders from a Solana node. That gives the top-10 wallets' share and the creator's share, and tells apart launchpads that share one venue. What it reads there is credited "From Solana".
- **Proof on Solana.** Each day's edition gets a SHA-256 fingerprint in a Solana memo, signed by Reckoner's own publisher key. An edition's page checks the memo against the file in your browser. `GET /api/editions/<day>/memo` gives the signature and the signer.

Reckoner is a record of what happened. It is not advice.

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
