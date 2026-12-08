// One launchpad in depth, and launchpads compared: every word on the two pages.
import { APP } from './app';
import { longDate, n, pct, said, usd, type Share } from '#lib/format';

const MIN = 30;
const AGE: Record<string, string> = { '1h': '1 hour', '6h': '6 hours', '24h': '1 day', '3d': '3 days', '7d': '7 days', '30d': '30 days' };

// "6 December 2026, 12:00 UTC": the time only when it is not the start of the day
const fromSay = (d: string) => { const t = d.slice(11, 16); return longDate(d) + (t && t !== '00:00' ? `, ${t} UTC` : ''); };

/** A share in words: "3.1%", "None", or why there is no number yet. */
export function shareSay(s: Share | null | undefined): string {
  if (!s) return '';
  if (s.value == null) return `Too few to say (${n(s.n)} so far; ${APP} needs ${MIN})`;
  return s.k === 0 ? 'None' : pct(s.value);
}
/** The top of a zero share's likely range: "Under 0.5%", or "Under 0.01%" when pct already says under. */
export function underSay(hi: number): string {
  const p = pct(hi);
  return /^under /i.test(p) ? 'U' + p.slice(1) : `Under ${p}`;
}
/** The likely range under a share. */
export function rangeSay(s: Share | null | undefined): string {
  if (!s || s.value == null || s.lo == null || s.hi == null) return '';
  return pct(s.lo) === pct(s.hi) ? 'Likely within a tenth of a point' : `Likely between ${pct(s.lo)} and ${pct(s.hi)}`;
}
export const kOfN = (s: Share) => `${n(s.k)} of ${n(s.n)}`;

/** "1.47 times" */
const times = (v: number) => `${v.toFixed(2)} times`;

export const pad = {
  title: (name: string) => `${name} · ${APP}`,
  crumb: 'Launchpads',
  pick: 'Choose a launchpad',
  ages: AGE,
  h1: (name: string, s: Share) => (s.value == null ? `Too few of ${name}'s tokens are a day old to say how many still trade.` : s.k === 0 ? `Of tokens launched on ${name}, none still trades a day later.` : `Of tokens launched on ${name}, ${pct(s.value)} still trade a day later.`),
  moved: (s: Share) => (s.value == null ? '' : s.k === 0 ? 'None moved to an open pool.' : `${pct(s.value)} moved to an open pool.`),
  power: (k: number) => (k === 0 ? 'None kept the power to make more tokens or freeze holders.' : `${n(k)} kept the power to make more tokens or freeze holders.`),
  site: 'Its site',
  every: `${APP} checks every launch`,
  since: (d: string) => `On record since ${longDate(d)}`,
  through: (name: string) => `Launches through ${name}`,
  links: { trading: 'Still trading', moved: 'Moved to an open pool', big: 'Biggest tokens', best: 'Best price', week: 'This week', trending: 'On the trending list', safety: 'Safety', creators: 'Creators', latest: 'Latest launches', counted: 'How this is counted' },
  tiles: {
    day: 'Launches a day',
    dayOf: (d: string) => `launched on ${longDate(d)}`,
    dayRange: (lo: number, hi: number) => `Lowest ${n(lo)} and highest ${n(hi)} a day this week`,
    firstOn: (d: string) => `First number on ${longDate(d)}`,
    moved: 'Moved to an open pool',
    trading: 'Still trading after a day',
    few: 'Too few to say',
    soFar: (k: number) => `${n(k)} so far; ${APP} needs ${MIN}`,
    big: 'Worth $14 million or more today',
    bigOf: (d: string) => `of its tokens, on ${longDate(d)}`,
    bigGo: 'See them',
  },
  big: {
    h: 'Its biggest tokens',
    counts: (k14: number, k140: number) => [k14 === 0 ? 'None' : n(k14), 'worth $14 million or more', k140 === 0 ? 'None' : n(k140), 'worth $140 million or more'] as const,
    on: (d: string) => `On ${longDate(d)}.`,
    none: (name: string) => `None of ${name}'s tokens is worth $14 million or more today.`,
    cols: { token: 'Token', now: 'Worth today', high: 'Highest worth', on: 'Reached on', age: 'Age' },
    showAll: (k: number) => `Show all ${n(k)}`,
    everH: 'How far its new tokens got',
    ever: (line: number) => `ever worth ${usd(line)}`,
    everFrom: (d: string) => `Of the tokens launched since ${fromSay(d)}.`,
    ratio: (k: number, of: number, d: string) => (k === 0 ? `None of the ${n(of)} launches since ${fromSay(d)} is worth $14 million or more today.` : `1 in ${n(Math.round(of / k))} launches since ${fromSay(d)} is worth $14 million or more today (${n(k)} of ${n(of)}).`),
    ratioOn: (k: number, of: number, on: string) => `${k === 0 ? 'None' : n(k)} of ${n(of)} launches so far ${k === 1 ? 'is' : 'are'} worth $14 million or more today. From ${longDate(on)} this shows as 1 in so many launches.`,
    note: `Worth is a token's price times its supply, from CoinGecko's daily read of Solana pools. It counts only from a pool holding $10,000 or more, with 50 or more buyers that day, and up to 1,000 times what that pool holds.`,
    age: (days: number) => (days < 1 ? 'Under a day' : days === 1 ? '1 day' : days < 60 ? `${n(days)} days` : days < 730 ? `${n(Math.round(days / 30))} months` : `${n(Math.round(days / 365))} years`),
  },
  best: {
    h: 'Best price reached',
    // 1.005 shows as 1.00 times: the token never rose above its 1-hour price
    line: (mid: number, top: number) =>
      top < 1.005 ? 'Nine in 10 of its tokens never rose above their price at 1 hour.'
      : mid < 1.005 ? `Most of its tokens never rose above their price at 1 hour. The best 1 in 10 reached ${times(top)}.`
      : `The middle token's best price was ${times(mid)} its price at 1 hour. The best 1 in 10 reached ${times(top)}.`,
    // days before every launch was read: a set number of launches a day was checked
    partDays: (from: string) => `Before ${fromSay(from)}, a set number of launches was checked each day.`,
    never: 'Never rose',
    when: 'Prices are checked at 1 hour, 6 hours, 1 day, 3 days and 7 days after launch.',
    few: (k: number) => `Too few to say (${n(k)} so far; ${APP} needs ${MIN}).`,
    cols: { day: 'Launched', n: 'Tokens', mid: 'Middle token', top: 'Best 1 in 10' },
  },
  week: {
    h: 'This week',
    first: (d: string) => `First results on ${longDate(d)}.`,
    up: 'Up the most',
    down: 'Down the most',
    say: (c: number) => (c >= 0 ? `Up ${n(Math.round(c * 100))}%` : `Down ${n(Math.round(-c * 100))}%`),
    worth: (v: number) => `worth ${usd(v)} today`,
    none: 'None of its tokens was big enough on both days to compare.',
    noneSide: 'None',
  },
  trading: {
    h: 'Still trading at each age',
    floor: 'A token is still trading while its pool holds',
    floors: { '1k': '$1,000', '5k': '$5,000', '25k': '$25,000' } as Record<string, string>,
    cols: { age: 'Age', share: 'Still trading', range: 'Likely range', n: 'Tokens that old', all: 'All launchpads' },
    aria: (name: string) => `The share of ${name}'s tokens still trading at each age, beside all launchpads.`,
    key: (name: string) => name,
    keyAll: 'All launchpads',
    keyBandOf: (name: string) => `Pale band: where ${name}'s true number probably is`,
    /** a launchpad whose pools start above the line passes more of them over it */
    above: (name: string, first: string, line: string) => `${name}'s pools start with ${first}, more than the ${line} line. So more of its tokens pass that line, and its share is not like for like with the others.`,
  },
  movedSec: {
    h: 'Moved to an open pool',
    lead: (name: string, to: string[]) => (to.length ? `A token on ${name} starts on the launchpad's own curve. When the curve is bought out it moves to an open pool on ${to.join(' or ')}.` : `A token on ${name} starts on the launchpad's own curve, and moves to an open pool when the curve is bought out.`),
    of: (s: Share) => `${kOfN(s)} tokens at least a day old`,
    histH: 'How long it took',
    whyH: 'Why so many?',
    why: (name: string, k: number, of: number) => `On ${name} most tokens get an open pool within minutes of launch: ${n(k)} of the ${n(of)} that moved did so in under 10 minutes. A move here says less than it does on a launchpad where few tokens ever move.`,
    bins: ['Under 10 minutes', '10 minutes to 1 hour', '1 to 6 hours', '6 hours to a day', 'Over a day'],
    few: (k: number) => `Too few to say (${n(k)} so far; ${APP} needs ${MIN})`,
    tokens: (k: number) => `${n(k)} ${k === 1 ? 'token' : 'tokens'}`,
  },
  trending: {
    h: 'On the trending list',
    share: (name: string, k: number, total: number) => `${n(k)} of the ${n(total)} tokens on Solana's trending list this week launched on ${name}.`,
    none: (name: string) => `No token from ${name} was on Solana's trending list this week.`,
    cols: { when: 'After it appeared', mine: (name: string) => `${name}'s tokens`, all: 'All trending tokens' },
    when: { '1h': '1 hour later', '6h': '6 hours later', '24h': 'A day later' } as Record<string, string>,
    few: (k: number) => `Too few to say (${n(k)} so far; ${APP} needs ${MIN})`,
    of: (k: number) => `${n(k)} tokens`,
  },
  safety: {
    h: 'Safety',
    lead: `Read from each token's own account on Solana, within three hours of its launch.`,
    facts: { mint: 'Creator can still make more tokens', freeze: 'Creator can freeze holders', extensions: 'Someone else can move, freeze or tax', creator: 'Creator held over 10% at launch' } as Record<string, string>,
    cols: { fact: 'What was checked', share: 'Share of tokens', range: 'Likely range', n: 'Tokens', all: 'All launchpads' },
  },
  creators: {
    h: 'Creators who launch again',
    line: (repeat: number, wallets: number, from: string) => (repeat === 0 ? `No creator launched more than once since ${longDate(from)}.` : `${n(repeat)} of ${n(wallets)} creators launched more than once since ${longDate(from)}.`),
    busiest: (k: number) => `The busiest one launched ${n(k)} tokens.`,
    split: ['Launched 2', 'Launched 3 to 5', 'Launched 6 or more'],
    note: 'Creators are counted, never named.',
    creators: (k: number) => `${n(k)} ${k === 1 ? 'creator' : 'creators'}`,
  },
  latest: {
    h: 'Latest launches',
    cols: { token: 'Token', launched: 'Launched', holds: 'Pool holds', state: 'State' },
    state: { curve: 'On the curve', open: 'Open pool', gone: 'Gone' } as Record<string, string>,
    notYet: 'Not known yet',
    // a token under an hour old: its pool is first checked at 1 hour
    firstCheck: 'First checked at 1 hour',
    showAll: (k: number) => `Show all ${n(k)}`,
    ago: (mins: number) => (mins < 1 ? 'Just now' : mins < 60 ? `${n(mins)} ${mins === 1 ? 'minute' : 'minutes'} ago` : mins < 1440 ? `${n(Math.floor(mins / 60))} ${Math.floor(mins / 60) === 1 ? 'hour' : 'hours'} ago` : `${n(Math.floor(mins / 1440))} ${Math.floor(mins / 1440) === 1 ? 'day' : 'days'} ago`),
  },
  counted: {
    h: 'How this is counted',
    lines: [
      `${APP} checks every new token on this launchpad 1 hour, 6 hours, 1 day, 3 days and 7 days after its launch.`,
      'A share counts only the tokens old enough to have been checked at that age.',
      'Under 30 tokens there is no number, because a share of so few would mislead.',
    ],
    go: 'How tokens are counted',
  },
  quiet: {
    h1: (name: string, k: number, since: string) => `${name} has launched ${n(k)} ${k === 1 ? 'token' : 'tokens'} since ${longDate(since)}. That is too few to say how they do.`,
    box: (k: number) => `Too few launches yet to say anything about survival. ${n(k)} so far; ${APP} needs ${MIN}.`,
  },
  said,
};

export const compare = {
  cols: { name: 'Launchpad', day: 'Launches a day', moved: 'Moved to an open pool', d1: 'Still trading after a day', d7: 'Still trading after 7 days', trend: 'Share of trending', held: 'Creator held over 10% at launch', power: 'Creator can make more or freeze' } as Record<string, string>,
  few: 'Too few to say',
  fewHover: (k: number) => `${n(k)} so far; ${APP} needs ${MIN}`,
  from: (d: string) => `From ${longDate(d).replace(/ \d{4}$/, '')}`,
  d7From: (d: string) => `Still trading after 7 days, from ${longDate(d).replace(/ \d{4}$/, '').replace(/ (\w{3})\w*$/, ' $1')}`,
  notShown: 'Being checked',
  above: (first: string) => `Its pools start with ${first}, more than the $5,000 line, so this is not like for like.`,
  aboveNote: '† Its pools start with more than $5,000, so more of its tokens pass that line. It is not like for like with the others.',
  draw: (name: string) => `Draw ${name} on the chart`,
  drawH: 'Draw',
  drawFull: 'Three are drawn. Untick one to draw another.',
  quiet: (k: number) => `Quiet (${n(k)}): launchpads with no launch in the last 7 days.`,
  show: 'Show them',
  hide: 'Hide them',
  sortBy: 'Sort by',
  sorted: (col: string, up: boolean) => `Sorted by ${col}, ${up ? 'lowest first' : 'highest first'}`,
  chartAria: (names: string[]) => `The share of tokens still trading at each age: ${names.join(', ')}.`,
  all: 'All launchpads',
  open: (name: string) => `See ${name} in depth`,
  trendOf: (k: number, total: number) => `${n(k)} of ${n(total)}`,
};
