// Every help sentence the reader app shows, by key. From the designer's help-copy.js, with product review 1's wording
// table applied (rows 30, 36, 59 and 60; "verify" for editions, "check" for tokens only; "sealed", not "stamped";
// "points"). One plain sentence each. No glossary links yet: the Guide (Words) is not part of this build.
import type { HelpEntry } from '$platform/context/help.svelte';

export const help: Record<string, HelpEntry> = {
  // shell badges
  'figures-from': { text: '' }, // filled in from meta.recorded_on by the layout
  example: { text: 'These figures are made up to show how the pages work. They are not readings from CoinGecko.' },
  live: { text: 'These figures come from live checks of new tokens and keep updating.' },
  paused: { text: 'Collecting is paused for now, so the figures stop where they were last read.' },
  'this-page': { text: 'This is the launchpad whose page you are on.' },

  // first read
  'still-7d': { text: 'Of the tokens a week old, the share whose pool still held $5,000 or more to trade against 7 days after birth.' },
  'still-age': { text: 'Of the tokens that reached this age, the share whose pool still held $5,000 or more to trade against.' },
  cohort: { text: 'The week the tokens were born. Each is followed from its first hour.' },
  partial: { text: 'This week is still running, so its figures grow as its tokens age. Its tables are frozen once all its tokens are a week old.' },
  'axis-share': { text: 'The share of the tokens still trading, starting from all of them at birth.' },
  'axis-age': { text: 'Each token is checked at 1 hour, 6 hours, 1 day, 3 days and 7 days after birth.' },
  'half-gone': { text: 'The first check by which half of the tokens were gone.' },

  // the launchpad table
  pick: { text: 'Each row is one launchpad. Open one to see how its tokens age.' },
  launchpad: { text: 'The site a token was made on, such as pump.fun.' },
  'tokens-followed': { text: "How many of this launchpad's new tokens Half-Life followed that week. The fewer, the less certain its figure." },
  'col-still': { text: 'The share still trading a week after birth, on one scale for every row, with a tick at the all launchpads share.' },
  'col-half': { text: 'The first check by which half of its tokens were gone. Tokens are checked at 1 hour, 6 hours, 1 day, 3 days and 7 days.' },
  'col-change': { text: "How far the share moved from the week before, in points, or No clear change when last week's figure is inside this week's likely range." },
  avg: { text: 'The share for every launchpad together, so you can see which do better or worse.' },
  range: { text: 'Where the true share probably lies, 9 times in 10. It is wide when few tokens have reached this age.' },
  'padtable-h': { text: 'Every launchpad side by side for the same week, so you can compare this one.' },
  weighted: { text: 'All launchpads together, each weighted by how many tokens it made, since Half-Life follows a different share of each.' },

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
