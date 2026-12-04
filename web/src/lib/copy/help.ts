// Every help sentence the reader app shows, by key. From the designer's help-copy.js, with product review 1's wording
// table applied (rows 30, 36, 59 and 60; "verify" for editions, "check" for tokens only; "sealed", not "stamped";
// "points"). One plain sentence each. No glossary links yet: the Guide (Words) is not part of this build.
import type { HelpEntry } from '$platform/context/help.svelte';
import { APP } from './app';
import { AGE_AFTER } from '#lib/format';

export const help: Record<string, HelpEntry> = {
  // shell badges
  'figures-from': { text: '' }, // filled in from meta.recorded_on by the layout
  example: { text: 'These figures are made up to show how the pages work. They are not readings from CoinGecko.' },
  live: { text: 'These figures come from live checks of new tokens and keep updating.' },
  paused: { text: 'Collecting is paused for now, so the figures stop where they were last read.' },
  'this-page': { text: 'This is the launchpad whose page you are on.' },

  // first read
  'still-7d': { text: 'This counts only tokens at least a week old. One is still trading if its pool held $5,000 or more 7 days after launch.' },
  'still-age': { text: 'This counts only tokens old enough to have been checked at this age. One is still trading if its pool held $5,000 or more.' },
  cohort: { text: `Tokens are grouped by the week they launched. ${APP} checks each one from its first hour.` },
  partial: { text: 'Newer tokens have not had a full week yet. The numbers settle once the last token from this week is a week old.' },
  'axis-share': { text: 'The share of the tokens still trading, starting from all of them at birth.' },
  'axis-age': { text: 'Each token is checked at 1 hour, 6 hours, 1 day, 3 days and 7 days after birth.' },
  'half-gone': { text: 'The first check by which half of the tokens were gone.' },

  // the launchpad table
  'tokens-followed': { text: `${APP} checks part of each launchpad's new tokens, not all. The fewer it checked, the less sure this row's number is.` },
  // the share column at each age it can count (bug 2: a week still running counts at the big number's age)
  ...Object.fromEntries(Object.entries(AGE_AFTER).map(([age, a]) => [`col-still-${age}`,
    { text: `A longer bar is better. It shows how many of this launchpad's tokens were still trading ${a} after launch. The small tick marks all launchpads together.` }])),
  'col-half': { text: `How long it took for half of this launchpad's tokens to fall under $5,000. ${APP} checks at 1 hour, 6 hours, 1 day, 3 days and 7 days, so the answer is a span.` },
  'col-change': { text: 'Whether this launchpad\'s tokens lasted better or worse than last week\'s. "No clear change" means the gap is small enough to be chance.' },
  avg: { text: 'A bar that passes the tick did better than all launchpads together. A bar that stops short did worse.' },
  range: { text: 'The true number is inside this band 9 times in 10. Fewer tokens checked means a wider band.' },
  'padtable-h': { text: 'Every launchpad side by side for the same week, so you can compare this one.' },
  weighted: { text: 'Every launchpad counted together. A launchpad that launches more tokens counts for more.' },

  // editions
  'editions-list': { text: "Each week's tables, frozen once and never changed afterwards." },
  headline: { text: "The share of that week's tokens still trading 7 days after birth." },
  frozen: { text: 'The figures were fixed on this date and never change.' },
  sealed: { text: "Whether the edition's fingerprint was written to Solana, so anyone can verify it." },
  fingerprint: { text: 'A short code made from a file. If one character of the file changed, this code would change too.' },
  brief: { text: "The week's main figures, exactly as frozen." },
  proof: { text: 'Verify here that this edition is the same one Half-Life sealed on Solana.' },
  files: { text: 'The frozen tables as files you can download and verify yourself.' },
  cite: { text: 'How to quote this edition, and how to verify it with your own tools.' },
  rows: { text: 'How many lines of figures the file holds.' },
  bytes: { text: "The file's exact size." },
};
