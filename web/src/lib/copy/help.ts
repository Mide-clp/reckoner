// Every help sentence the reader app shows, by key. From the designer's help-copy.js, with product review 1's wording
// table applied (rows 30, 36, 59 and 60; "verify" for editions, "check" for tokens only; "sealed", not "stamped";
// "points"). One plain sentence each. No glossary links yet: the Guide (Words) is not part of this build.
import type { HelpEntry } from '$platform/context/help.svelte';
import { APP } from './app';
import { FLOOR_N } from '../format';
import { lists } from './lists';
import { narratives } from './narratives';
import { method } from './method';
import { guideHelp } from './guide';
import { AGE_AFTER } from '#lib/format';

export const help: Record<string, HelpEntry> = {
  ...guideHelp,
  // Lists (words from the copy deck, section 1)
  'list-n': { text: lists.help.n },
  'list-change': { text: lists.help.change },
  'list-range': { text: lists.help.range },
  'list-gone': { text: lists.help.gone },
  'list-random': { text: lists.help.random },
  'w-list': { text: lists.w.help.list },
  'w-appeared': { text: lists.w.help.appeared },
  'list-written': { text: `Each day's list is written to Solana as a fingerprint the night after, so nobody can change it later.` },
  'list-money': { text: 'The money in the token\'s pool when it first appeared on the list. Coins listed by CoinGecko have no pool here.' },
  // Narratives
  'narr-stage': { text: narratives.help.stage },
  'narr-named': { text: narratives.help.named },
  'narr-since': { text: narratives.help.since },
  'narr-top': { text: narratives.help.top },
  'narr-ahead': { text: narratives.help.ahead },
  'narr-signs': { text: narratives.help.signs },
  'at-naming': { text: narratives.help.atNaming },
  'last-read': { text: narratives.help.latest },
  'narr-runs': { text: narratives.help.runs },
  'narr-coins': { text: narratives.help.coins },
  'tg-vs': { text: narratives.help.tgVs },
  'tg-vol': { text: narratives.help.tgVol },
  'tg-pools': { text: narratives.help.tgPools },
  'tg-top': { text: narratives.help.tgTop },
  // shell badges
  live: { text: `When this page last changed. ${APP} checks around the clock and updates each page as new numbers arrive.` },
  paused: { text: 'Updates are paused for now. The numbers stay as they were when they stopped.' },

  // first read
  'still-7d': { text: 'This counts only tokens at least a week old. One is still trading if its pool held $5,000 or more 7 days after launch.' },
  'still-age': { text: 'This counts only tokens old enough to have been checked at this age. One is still trading if its pool held $5,000 or more.' },
  cohort: { text: `Tokens are grouped by the week they launched. ${APP} checks each one from its first hour.` },
  'cohort-edition': { text: `The week these tokens launched. ${APP} checked each one from its first hour.` },
  partial: { text: 'Newer tokens have not had a full week yet. The numbers settle once the last token from this week is a week old.' },
  'axis-share': { text: 'How many of the tokens were still trading. It starts at 100% at launch.' },
  'axis-age': { text: `${APP} checks each token 1 hour, 6 hours, 1 day, 3 days and 7 days after launch.` },
  'half-gone': { text: 'How long it took for half of the tokens to fall under $5,000.' },

  // the launchpad table
  'tokens-followed': { text: `${APP} checks part of each launchpad's new tokens, not all. The fewer it checked, the less sure this row's number is.` },
  // the share column at each age it can count (bug 2: a week still running counts at the big number's age)
  ...Object.fromEntries(Object.entries(AGE_AFTER).map(([age, a]) => [`col-still-${age}`,
    { text: `A longer bar is better. It shows how many of this launchpad's tokens were still trading ${a} after launch. The small tick marks all launchpads together.` }])),
  'col-half': { text: `How long it took for half of this launchpad's tokens to fall under $5,000. ${APP} checks at 1 hour, 6 hours, 1 day, 3 days and 7 days, so the answer is a span.` },
  'col-change': { text: 'Whether this launchpad\'s tokens lasted better or worse than last week\'s. "No clear change" means the gap is small enough to be chance.' },
  avg: { text: 'A bar that passes the tick did better than all launchpads together. A bar that stops short did worse.' },
  range: { text: 'The true number is inside this band 9 times in 10. Fewer tokens checked means a wider band.' },
  weighted: { text: 'Every launchpad counted together. A launchpad that launches more tokens counts for more.' },

  // editions
  'editions-list': { text: 'One edition per week. Its numbers are final.' },
  sealed: { text: "Sealed means a code made from this edition's file was recorded on Solana. If anyone changed the file, the code would stop matching." },
  fingerprint: { text: 'A short code made from a file. If one character of the file changed, this code would change too.' },
  proof: { text: `Verifying proves these numbers were not edited after they came out. You do not have to take ${APP}'s word for it.` },
  'ed-lists': { text: `Tokens that first appeared on each list that week, and what their price did a day later. The same rules as the Lists page.` },
  'ed-pads': { text: `New tokens launched that week, and how many were still trading a week later.` },
  'ed-narr': { text: `Every narrative ${APP} had named by the week's last day, where each one stood that day.` },
  // Section headings (operator rule 3 Dec: every heading has a tip). Designer's words where help-copy.js has them.
  rc: { text: 'Each row is one list: how its tokens did in the day after they joined it, worst first.' },
  'home-lp': { text: 'How long new tokens from each launchpad kept trading after launch.' },
  'home-na': { text: 'Groups of coins that started beating Bitcoin together, and where each one stands now.' },
  'narr-list': { text: 'Each row is one narrative: where it stands now, and how its coins have done against Bitcoin since it was named.' },
  pick: { text: 'Each row is one launchpad. Open one to see how its tokens age.' },
  'padtable-h': { text: 'Every launchpad side by side for the same week, so you can compare this one.' },
  brief: { text: "The week's main numbers, exactly as fixed." },
  cite: { text: 'How to quote this edition, and how to verify it with your own tools.' },
  days: { text: "Each day's new tokens on this list and what they did in the next 24 hours." },
  'day-tokens': { text: 'Every token that first appeared on this list that day, in the order it appeared.' },
  'w-buys': { text: "Your wallet's last 100 trades, matched against the lists on the day of each buy." },
  'w-narr-h': { text: "The coins in your wallet that are part of a named narrative's frozen coins." },
  'm-part': { text: `How ${APP} gets this part's numbers, step by step.` },
  'm-before': { text: `Some numbers need a past to compare with. Those are rebuilt from CoinGecko's own price history. Everything else ${APP} checked itself.` },
  'm-found': { text: `Every launchpad ${APP} follows. New ones are added by themselves, from CoinGecko's daily list or from Solana.` },
  'col-found-pad': { text: 'The launchpad. "Other on" holds the launchpads on a shared venue that Solana does not name.' },
  'col-found-how': { text: `Where ${APP} learned of it: CoinGecko's list of venues, or the account its pools name on Solana.` },
  'col-found-since': { text: 'The day it was added. Launchpads followed from the start have no date.' },
  'col-found-tokens': { text: `New tokens read so far. Under ${FLOOR_N}, it is too few to judge yet.` },
  'm-privacy': { text: `Everything ${APP} keeps about the people who read it, and for how long. Reading needs no account.` },
  'col-priv-who': { text: 'The kind of reader: no account, a wallet pasted into the page, or a wallet that signed in.' },
  'col-priv-what': { text: 'What the service keeps about that reader. Trades and balances are never stored.' },
  'col-priv-long': { text: 'When it is gone. Nothing here is kept longer than 30 days.' },
  'm-sources': { text: `What each part of ${APP} reads. It asks nothing else, apart from Solana for the nightly records and seals.` },
  'tg-list': { text: "GeckoTerminal's busiest Solana token groups, and how their pools did against Bitcoin." },
  'wp-lists': { text: 'Paste a wallet address to see which of its buys were on a list. Nothing is signed, and the address is not kept.' },
  'wp-narr': { text: 'Paste a wallet address to see which named narratives its coins are in. Nothing is signed, and the address is not kept.' },
  // Column headers (operator rule 3 Dec)
  'col-list': { text: 'One of the token lists on CoinGecko or GeckoTerminal. Open a row to see its tokens day by day.' },
  'col-run-day': { text: 'The UTC day of the check.' },
  'col-looked': { text: "How many of CoinGecko's coin groups were read that day." },
  'col-placed': { text: 'Groups whose coins showed at least a first sign of beating Bitcoin.' },
  'col-named': { text: 'Groups named as a new narrative that day.' },
  'col-note': { text: "Anything unusual about that day's check, such as a late run." },
  'col-narr': { text: 'The CoinGecko coin group this narrative is. Open it to see its coins and warning signs.' },
  'col-sign': { text: 'A rule set on the day it was named. On a day two are hit, the narrative fades or ends.' },
  'col-hit': { text: "Whether the sign's latest number broke its rule." },
  'col-hit-on': { text: 'The first day this sign was hit.' },
  'col-coin': { text: 'A coin frozen into this narrative on the day it was named. Only these coins count.' },
  'col-cap': { text: "The coin's market value that day, from CoinGecko." },
  'col-price-day': { text: "The coin's price that day, in US dollars." },
  'col-ed-no': { text: 'Editions are numbered in the order they were fixed.' },
  'col-ed-still': { text: "The share of that week's tokens still trading 7 days after launch." },
  'col-frozen': { text: 'When the numbers were fixed. They never change after that.' },
  'col-file': { text: "One of the edition's files. Each one can be downloaded and checked." },
  'col-bytes': { text: "The file's exact size in bytes." },
  'col-day': { text: 'The UTC day the tokens first appeared on the list.' },
  'col-token': { text: "The token's name and its pool, as GeckoTerminal shows them." },
  'col-gecko': { text: "Open the token's pool on GeckoTerminal to see its full price history." },
  'col-held': { text: "The coins from your wallet that are among this narrative's frozen coins." },
  'col-worth': { text: 'What those coins were worth when your wallet was read, in US dollars.' },
  'col-w-token': { text: 'A token your wallet bought.' },
  'col-bought': { text: 'When the buy happened, in UTC.' },
  'col-paid': { text: 'What the buy cost, in US dollars.' },
  'col-tg': { text: "One of GeckoTerminal's Solana token groups." },
  files: { text: `The same numbers as files. Download them to check ${APP}'s work or use them yourself.` },
  rows: { text: 'How many lines of numbers the file holds.' },
};
