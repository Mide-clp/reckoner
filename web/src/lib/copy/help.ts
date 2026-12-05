// Every help sentence the reader app shows, by key. From the designer's help-copy.js, with product review 1's wording
// table applied (rows 30, 36, 59 and 60; "verify" for editions, "check" for tokens only; "sealed", not "stamped";
// "points"). One plain sentence each. No glossary links yet: the Guide (Words) is not part of this build.
import type { HelpEntry } from '$platform/context/help.svelte';
import { APP } from './app';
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
  'meter-calls': { text: method.meter.help.calls },
  'meter-share': { text: method.meter.help.share },
  'w-list': { text: lists.w.help.list },
  'w-appeared': { text: lists.w.help.appeared },
  'list-written': { text: `Each day's list is written to Solana as a fingerprint the night after, so nobody can change it later.` },
  'list-money': { text: 'The money in the token\'s pool when it first appeared on the list. Coins listed by CoinGecko have no pool here.' },
  // Narratives (HANDOFF redraws 6 and 7, help-copy.js)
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
  'figures-from': { text: '' }, // filled in from meta.recorded_on by the layout
  example: { text: 'These numbers are made up to show how the pages work. They are not real tokens.' },
  live: { text: `These numbers are current. ${APP} checks new tokens around the clock and updates this page.` },
  paused: { text: `${APP} is not checking tokens right now. The numbers stay as they were when it stopped.` },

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
  files: { text: `The same numbers as files. Download them to check ${APP}'s work or use them yourself.` },
  rows: { text: 'How many lines of numbers the file holds.' },
};
