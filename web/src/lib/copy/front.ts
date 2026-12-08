// Words for Launchpads and one launchpad.
import type { Row } from '#lib/api';
import { AGE_AFTER, AGE_LATER, AGE_OLD, AGE_WORD, FLOOR_N, longDate, n, oneIn, pct, points } from '#lib/format';
import { APP } from './app';

export const promise = 'How long do new tokens last on each launchpad?';

/** How many were gone within the first hour, as the percent the page already has. */
export function goneWithinHour(r1: Row | undefined): string | null {
  if (!r1 || r1.survival == null) return null;
  return `${pct(1 - r1.survival)} were gone within the first hour.`;
}

/** The second sentence: 1 in N still trading at the oldest age with a figure. */
export function stillLater(r: Row, age: string): string {
  const o = oneIn(r.survival);
  if (r.survival == null) return '';
  if (r.survival <= 0) return `None is still trading ${AGE_LATER[age]}.`;
  return o ? `About ${o} is still trading ${AGE_LATER[age]}.` : `${pct(r.survival)} are still trading ${AGE_LATER[age]}.`;
}

/** The big sentence: the answer first, then the dates on a smaller line.
 *  "Only 1 in 47 new Solana tokens was still trading a day after launch." + "These tokens launched 23 to 29 November 2026." */
export const verdict = {
  /** A full week names its days; a week still running names its first launch "until today" (bug 1). */
  /** "Reckoner checks every launch from 6 December 2026." */
  every: (from: string) => `${APP} checks every launch from ${longDate(from)}${from.slice(11, 16) && from.slice(11, 16) !== '00:00' ? `, ${from.slice(11, 16)} UTC` : ''}.`,
  launched: (p: string, first?: string | null) => (first ? `These tokens launched from ${longDate(first)} until today.` : `These tokens launched ${p}.`),
  later: (r: Row, age: string): string => {
    if (r.survival == null) return '';
    if (r.survival <= 0) return `No new Solana token was still trading ${AGE_AFTER[age]} after launch.`;
    const o = oneIn(r.survival);
    return o ? `Only ${o} new Solana tokens was still trading ${AGE_AFTER[age]} after launch.` : `${pct(r.survival)} of new Solana tokens were still trading ${AGE_AFTER[age]} after launch.`;
  },
};

export const front = {
  def: "<b>Still trading</b> means the token's pool holds $5,000 or more, enough to buy or sell. <b>Gone</b> means it holds less.",
  pickAction: 'Compare launchpads',
  noneYet: `${APP} has only just started checking new tokens.`,
  firstDue: (when: string) => `The first numbers arrive on ${when}.`,
  /** before any token is an hour old: the card and the line in place of the table */
  firstCard: (day: string) => `UTC, ${day}: the first results, how many new tokens are still trading 1 hour after launch`,
  noTable: (when: string) => `No launchpad has a number yet. The table fills in ${when ? `from ${when}` : 'soon'}, one row for each launchpad.`,
  partialTag: 'This week is not over, so these numbers will change.',
  stillAfter: (age: string) => `new tokens still trading ${AGE_WORD[age]} after launch`,
  /** "Counted from 3,543 tokens at least a day old." or "36 of 1,830 tokens at least a day old." */
  foot: (base: string) => `${base.charAt(0).toUpperCase()}${base.slice(1)}.`,
  pickH: 'Compare launchpads',
  pickLine: 'A launchpad is the site where a token is created, such as pump.fun. Choose one to see how its tokens did.',
  weekDue: (when: string) => `The first one-week number arrives on ${when}.`,
  sevenDue: (when: string) => `No token from this week is a week old yet. The first one-week number arrives on ${when}.`,
  weighted: 'All launchpads together',
};

export const chart = {
  born: 'launch',
  halfGone: (tick: string) => `half were gone within ${tick}`,
  all: (v: string) => `All ${v}`,
  apart: 'A dot off the line is an age only the earliest tokens have reached. It can sit above the line until more tokens are that old.',
  aria: (name: string, parts: string[]) => `Line chart: ${name} tokens still trading by age. ${parts.join(', ')}.`,
};

export const launchpads = {
  promise: 'Launchpads',
  verdict: (name: string, o: string | null, v: string) => `${name} tokens last longest this week: ${o ? `${o} still trades a week later.` : `${v} still trade a week later.`}`,
  verdictNone: 'Too few tokens are a week old yet to say which launchpad keeps its tokens longest.',
  def: (p: string) => `A <b>launchpad</b> is the site a token is made on. Each row is one launchpad's tokens launched ${p}, on one scale. Sort the list, or open a row to see that launchpad.`,
  listH: (p: string) => `All launchpads, tokens launched ${p}`,
  listMeta: 'still trading means $5,000 or more to trade against',
};

export const launchpad = {
  crumb: 'Launchpads',
  pickLabel: 'Launchpad',
  // the verdict: two sentences, then the rank as its own short sentence
  how: (rank: 'fastest' | 'longest' | 'faster' | 'longer' | null) =>
    rank === 'fastest' ? "No launchpad's tokens went faster this week." : rank === 'longest' ? "No launchpad's tokens lasted longer this week."
      : rank === 'faster' ? 'That is worse than all launchpads together.' : rank === 'longer' ? 'That is better than all launchpads together.' : '',
  /** "Half of pump.fun's new tokens were gone within an hour." ages: the oldest age with a number, for "fewer than half". */
  half: (name: string, span: string, age: string) =>
    !span ? `Fewer than half of ${name}'s new tokens were gone within ${AGE_AFTER[age]}.`
      : `Half of ${name}'s new tokens were gone ${span === 'within 1 hour' ? 'within an hour' : span.replace(/^(\S+) to (.+)$/, 'between $1 and $2').replace(/^over (.+)$/, 'after $1')}.`,
  /** "Only 1 in 51 was still trading a day after launch." */
  end: (r: Row, age: string) =>
    r.survival == null ? '' : r.survival <= 0 ? `None was still trading ${AGE_AFTER[age]} after launch.`
      : oneIn(r.survival) ? `Only ${oneIn(r.survival)} was still trading ${AGE_AFTER[age]} after launch.` : `${pct(r.survival)} were still trading ${AGE_AFTER[age]} after launch.`,
  /** No number at any age (bug 4). */
  early: (name: string) => `Too early to say how ${name}'s new tokens do.`,
  earlyWhy: (k: number) => `${APP} has checked ${n(k)} so far and needs at least ${FLOOR_N} of the same age.`,
  tooFew: (r: Row) => (r.at_risk ? 'Too few' : 'Too early'),
  tooFewWhat: (name: string, r: Row) => (r.at_risk ? `Only ${n(r.at_risk)} ${name} tokens are a week old. ${APP} needs at least ${FLOOR_N}.` : `No ${name} token is a week old yet.`),
  title: (name: string) => `${name}: how long its tokens last · ${APP}`,
  vsAll: 'Dashed line: all launchpads.',
  checkedSoFar: (k: number) => `${n(k)} tokens checked so far.`,
  allLink: 'See all launchpads',
};

// the launchpad table (padtable.js)
export const table = {
  cols: { name: 'Launchpad', n: 'New tokens checked', half: 'Time until half were gone', delta: 'Change from last week' },
  /** The share column, at the age the table counts (7 days, or the big number's age while the week runs: bug 2). */
  colV: (age: string) => `Still trading ${AGE_AFTER[age]} after launch`,
  all: 'All launchpads',
  sortBy: 'Sort by',
  sortLabel: 'Sort launchpads by',
  asc: (k: string) => (k === 'name' ? 'A to Z' : k === 'half' ? 'shortest first' : 'lowest first'),
  desc: (k: string) => (k === 'name' ? 'Z to A' : k === 'half' ? 'longest first' : 'highest first'),
  caption: (p: string, col: string, dir: string) => `Launchpads, tokens launched ${p}. Sorted by ${col.toLowerCase()}, ${dir === 'asc' ? 'lowest' : 'highest'} first. Each row opens its launchpad.`,
  base: (k: number, age = '7d') => `from ${n(k)} tokens ${AGE_OLD[age]}`,
  tooFew: (old: number, all: number, age = '7d') => `Too few to say. Only ${n(old)} of its ${n(all)} tokens are ${AGE_AFTER[age]} old. ${APP} needs at least ${FLOOR_N}.`,
  tooYoung: (all: number, age = '7d') => `Too early to say. None of its ${n(all)} tokens is ${AGE_AFTER[age]} old yet.`,
  noPrev: 'No number last week',
  same: 'Same',
  unclear: 'No clear change',
  up: (d: number) => `Up ${points(d)}`,
  down: (d: number) => `Down ${points(d)}`,
  changeTip: (prev: string, now: string, unclear: boolean) => `Last week ${prev}, this week ${now}.${unclear ? ' The gap is small enough to be chance.' : ''}`,
  svTip: (v: string, base: string, lo: string, hi: string, wide: boolean, age = '7d') =>
    `${v} were still trading ${AGE_AFTER[age]} after launch, ${base}. The true number is probably between ${lo} and ${hi}.` +
    (wide ? ` That is a wide gap, because few of its tokens are ${AGE_AFTER[age]} old yet.` : ''),
  keyAll: (v: string) => `Tick: all launchpads together, ${v}`,
  keyRange: 'Pale band: where the true number probably is',
  keyWhat: (p: string) => `Tokens launched ${p}. Still trading means the pool holds $5,000 or more.`,
  pinnedHere: 'You are here',
  foldShow: (k: number) => `${n(k)} more ${k === 1 ? 'launchpad has' : 'launchpads have'} too few tokens to say yet. Show ${k === 1 ? 'it' : 'them'}`,
  foldHide: (k: number) => `Hide the ${n(k)} ${k === 1 ? 'launchpad' : 'launchpads'} with too few tokens to say`,
  /** One column per age: the ages already due with their count and range, the rest with their date. */
  colAge: (age: string) => `After ${AGE_WORD[age]}`,
  due: (when: string) => `Due ${when}`,
  dueSoon: 'Due soon',
  /** Its tokens were added after this age had passed, so none was checked then (launchpads split off later). */
  unchecked: 'Not checked at this age',
  fewShort: (old: number) => `Too few to say (${n(old)} so far)`,
  from: (k: number) => `from ${n(k)}`,
};
