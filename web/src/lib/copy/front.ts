// Words for Launchpads (the old front page, PLAN-v3 redraw 5) and one launchpad. From the prototype (front.js, launchpads.js, launchpad.js,
// padtable.js) with product review 1's wording table applied (rows 4 to 6, 28 to 30, 41, 64, 81) and WORDS.md.
import type { Row } from '#lib/api';
import { AGE_LATER, AGE_OLD, AGE_WORD, FLOOR_N, n, oneIn, pct, points } from '#lib/format';

export const promise = "Launchpads: how long each one's new tokens last.";

/** The first sentence: how many are gone within an hour. "About half" when 50% is inside the 1 hour likely range (row 81). */
export function goneWithinHour(r1: Row | undefined, who = 'new Solana tokens'): string | null {
  if (!r1 || r1.survival == null) return null;
  const gone = 1 - r1.survival;
  const near = r1.lo != null && r1.hi != null && r1.lo <= 0.5 && r1.hi >= 0.5;
  const q = near ? 'About half of' : gone >= 0.6 ? 'Most' : gone >= 0.45 ? 'Half of' : gone >= 0.25 ? 'A third of' : 'Few';
  return `${q} ${who} are gone within an hour.`;
}

/** The second sentence: 1 in N still trading at the oldest age with a figure. */
export function stillLater(r: Row, age: string): string {
  const o = oneIn(r.survival);
  if (r.survival == null) return '';
  if (r.survival <= 0) return `None is still trading ${AGE_LATER[age]}.`;
  return o ? `About ${o} is still trading ${AGE_LATER[age]}.` : `${pct(r.survival)} are still trading ${AGE_LATER[age]}.`;
}

/** The verdict in the shared grammar (PLAN-v3): a dated event, then what happened afterwards.
 *  "New tokens launched 23 to 29 November 2026." + "A week later, 1 in 40 still trades." */
export const verdict = {
  launched: (p: string) => `New tokens launched ${p}.`,
  later: (r: Row, age: string): string => {
    if (r.survival == null) return '';
    const when = AGE_LATER[age].charAt(0).toUpperCase() + AGE_LATER[age].slice(1);
    if (r.survival <= 0) return `${when}, none still trades.`;
    const o = oneIn(r.survival);
    return o ? `${when}, ${o} still trades.` : `${when}, ${pct(r.survival)} still trade.`;
  },
};

export const front = {
  def: '<b>Still trading:</b> $5,000 or more is still there to trade against.',
  pickAction: 'Compare launchpads',
  noneYet: 'No token followed yet is an hour old.',
  firstDue: (age: string, when: string) => `The first ${AGE_WORD[age]} figure is due ${when}.`,
  partialTag: (p: string) => `This week so far: tokens born ${p}. The week is still running.`,
  stillAfter: (age: string) => `still trading after ${AGE_WORD[age]}`,
  foot: (base: string, p: string, partial: boolean) => `${base} · born ${p}${partial ? ', week still running' : ''}`,
  pickH: 'Pick a launchpad',
  pickLine: 'A launchpad is the site a token is made on. Click a heading to sort; click a row to open it.',
  sevenDue: (when: string) => `The first 7 day figure for this week is due ${when}.`,
  weighted: 'All launchpads together',
};

export const chart = {
  born: 'born',
  halfGone: (tick: string) => `half gone by the ${tick} check`,
  all: (v: string) => `All ${v}`,
  aria: (name: string, parts: string[]) => `Line chart: ${name} tokens still trading by age. ${parts.join(', ')}.`,
};

export const launchpads = {
  promise: 'Launchpads',
  verdict: (name: string, o: string | null, v: string) => `${name} tokens last longest this week: ${o ? `${o} still trades a week later.` : `${v} still trade a week later.`}`,
  verdictNone: 'Too few tokens are a week old yet to say which launchpad keeps its tokens longest.',
  def: (p: string) => `A <b>launchpad</b> is the site a token is made on. Each row is one launchpad's tokens born ${p}, on one scale. Sort the list, or open a row to see that launchpad.`,
  listH: (p: string) => `Every launchpad, tokens born ${p}`,
  listMeta: 'still trading means $5,000 or more to trade against',
};

export const launchpad = {
  crumb: 'Launchpads',
  pickLabel: 'Launchpad',
  // the verdict: how this launchpad compares, then the hour, then the week
  how: (rank: 'fastest' | 'longest' | 'faster' | 'longer' | null) =>
    rank === 'fastest' ? ' go fastest' : rank === 'longest' ? ' last longest' : rank === 'faster' ? ' go faster than most' : rank === 'longer' ? ' last longer than most' : '',
  half: (span: string) => (!span ? 'fewer than half are gone within a week' : span === 'within 1 hour' ? 'half are gone within an hour' : `half are gone ${span.replace(/^(\S+) to (.+)$/, 'between $1 and $2').replace(/^over (.+)$/, 'after $1')}`),
  end: (r: Row) => (r.survival == null ? (r.at_risk ? 'too few are a week old to say more' : 'none is a week old yet') : r.survival <= 0 ? 'none still trades a week later' : `${oneIn(r.survival) ?? pct(r.survival)} still trades a week later`),
  endAt: (r: Row, age: string) => (r.survival == null ? '' : r.survival <= 0 ? `none still trades ${AGE_LATER[age]}` : `${oneIn(r.survival) ?? pct(r.survival)} still trades ${AGE_LATER[age]}`),
  tooFew: (r: Row) => (r.at_risk ? 'Too few' : 'Too young'),
  tooFewWhat: (name: string, r: Row) => (r.at_risk ? `${name} tokens a week old (${n(r.at_risk)}) to give a share` : `no ${name} token is a week old yet`),
  title: (name: string) => `${name}: how long its tokens last · Half-Life`,
  vsAll: 'All launchpads, dashed',
};

// the launchpad table (padtable.js)
export const table = {
  cols: { name: 'Launchpad', n: 'Tokens followed', v: 'Still trading after 7 days', half: 'Half gone by', delta: 'Since last week' },
  all: 'All launchpads',
  sortBy: 'Sort by',
  sortLabel: 'Sort launchpads by',
  asc: (k: string) => (k === 'name' ? 'A to Z' : k === 'half' ? 'shortest first' : 'lowest first'),
  desc: (k: string) => (k === 'name' ? 'Z to A' : k === 'half' ? 'longest first' : 'highest first'),
  caption: (p: string, col: string, dir: string) => `Launchpads, tokens born ${p}. Sorted by ${col.toLowerCase()}, ${dir === 'asc' ? 'lowest' : 'highest'} first. Each row opens its launchpad.`,
  base: (k: number) => `based on ${n(k)} tokens ${AGE_OLD['7d']}`,
  tooFew: (old: number, all: number) => `Too few to say: ${n(old)} of its ${n(all)} tokens are a week old, and a figure needs ${FLOOR_N}.`,
  tooYoung: (all: number) => `Too young: none of its ${n(all)} tokens is a week old yet.`,
  noPrev: 'No figure last week',
  same: 'Same',
  unclear: 'No clear change',
  up: (d: number) => `Up ${points(d)}`,
  down: (d: number) => `Down ${points(d)}`,
  changeTip: (prev: string, now: string, unclear: boolean) => `Last week ${prev}, this week ${now}.${unclear ? " Last week's figure is inside this week's likely range, so the move could be chance." : ''}`,
  svTip: (base: string, lo: string, hi: string, wide: boolean) => `Still trading after 7 days, ${base}. Likely between ${lo} and ${hi}${wide ? ', a wide range because few of its tokens are a week old yet' : ''}.`,
  keyAll: (v: string) => `All launchpads, ${v}`,
  keyRange: 'Likely range: wide when few tokens are a week old',
  keyWhat: (p: string) => `Tokens born ${p} · a token is still trading if $5,000 or more is there to trade against`,
  pinnedHere: 'This page',
};
