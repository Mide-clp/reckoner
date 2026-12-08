// The one number rule for every screen.
// Headline sentences and big numbers say "1 in N"; tables and charts say percent; the big number's caption joins
// them once with the count the figure was worked from. A figure from a week other than the one in view names it.

export type Share = { k: number; n: number; value: number | null; lo: number | null; hi: number | null; reason?: string };

const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
const mon = (i: number) => MONTHS[i].slice(0, 3);

/** 1,234 */
export const n = (v: number | null | undefined) => (v == null ? '' : Math.round(v).toLocaleString('en-US'));

/** Percent with precision by size: whole from 10%, one decimal from 1% to 10%, two under 1%, words under 0.01%. */
export function pct(v: number | null | undefined): string {
  if (v == null) return '';
  const p = v * 100;
  if (v > 0 && p < 0.01) return 'under 0.01%';
  if (p > 0 && p < 1) return p.toFixed(2) + '%';
  if (p < 10) return p.toFixed(1) + '%';
  return p.toFixed(0) + '%';
}

/** "1 in 43", or null when there is no share or it is zero. */
export function oneIn(v: number | null | undefined): string | null {
  if (v == null || v <= 0) return null;
  if (v >= 0.5) return null; // above a half, "1 in 2" says less than the percent
  return `1 in ${n(Math.round(1 / v))}`;
}

export const range = (lo: number | null | undefined, hi: number | null | undefined) => (lo == null || hi == null ? '' : `${pct(lo)} to ${pct(hi)}`);

/** Points between two shares: "2.1 points", "1 point". */
export function points(d: number): string {
  const v = (Math.abs(d) * 100).toFixed(1).replace(/\.0$/, '');
  return `${v} ${v === '1' ? 'point' : 'points'}`;
}

/** A dollar amount: "$5,000", "$282 million", "$10.0 billion". */
export function usd(v: number): string {
  if (v >= 1e9) return '$' + (v / 1e9).toFixed(1) + ' billion';
  if (v >= 1e6) return '$' + Math.round(v / 1e6) + ' million';
  return '$' + n(v);
}
/** a price: three significant figures under $1 ("$0.312", "$0.00421"), two decimals under $10, whole numbers above */
export function price(v: number): string {
  if (v >= 10) return usd(v);
  if (v >= 1) return '$' + v.toFixed(2);
  if (v <= 0) return '$0';
  return '$' + Number(v.toPrecision(3)).toString();
}
/** where a memo can be read on Solana */
export const memoUrl = (sig: string, cluster?: string | null) => `https://explorer.solana.com/tx/${sig}${!cluster || cluster === 'mainnet-beta' ? '' : `?cluster=${cluster}`}`;
/** "6 Dec, 00:05 UTC" */
export function dayTime(iso: string): string {
  const d = new Date(iso), M = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  return `${d.getUTCDate()} ${M[d.getUTCMonth()]}, ${String(d.getUTCHours()).padStart(2, '0')}:${String(d.getUTCMinutes()).padStart(2, '0')} UTC`;
}

const D = (s: string) => new Date(s.length === 10 ? s + 'T00:00:00Z' : s);

/** Tables: "30 Nov 2026". */
export function date(s: string): string {
  const d = D(s);
  return `${d.getUTCDate()} ${mon(d.getUTCMonth())} ${d.getUTCFullYear()}`;
}
/** Sentences: "30 November 2026". */
export function longDate(s: string): string {
  const d = D(s);
  return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${d.getUTCFullYear()}`;
}
/** "Monday 14 December 2026" */
export function dayDate(s: string): string {
  const d = D(s);
  return `${['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'][d.getUTCDay()]} ${longDate(s)}`;
}
/** "30 Nov 2026, 00:30 UTC" */
export function time(s: string | null | undefined): string {
  if (!s) return '';
  const d = D(s);
  const hh = String(d.getUTCHours()).padStart(2, '0'), mm = String(d.getUTCMinutes()).padStart(2, '0');
  return `${date(s)}, ${hh}:${mm} UTC`;
}

/** A week of births, named once: "23 to 29 Nov 2026", "30 Nov to 6 Dec 2026", "29 Dec 2026 to 4 Jan 2027".
 *  long: "23 to 29 November 2026", for sentences. */
export function period(from: string, to: string, long = false): string {
  const a = D(from), b = D(to);
  const m = long ? (i: number) => MONTHS[i] : mon;
  // one day is named once: "4 December 2026", never "4 to 4 December 2026"
  if (a.getTime() === b.getTime()) return `${a.getUTCDate()} ${m(a.getUTCMonth())} ${a.getUTCFullYear()}`;
  if (a.getUTCFullYear() !== b.getUTCFullYear()) return `${a.getUTCDate()} ${m(a.getUTCMonth())} ${a.getUTCFullYear()} to ${b.getUTCDate()} ${m(b.getUTCMonth())} ${b.getUTCFullYear()}`;
  if (a.getUTCMonth() !== b.getUTCMonth()) return `${a.getUTCDate()} ${m(a.getUTCMonth())} to ${b.getUTCDate()} ${m(b.getUTCMonth())} ${b.getUTCFullYear()}`;
  return `${a.getUTCDate()} to ${b.getUTCDate()} ${m(b.getUTCMonth())} ${b.getUTCFullYear()}`;
}

// ---- ages ----
export const AGE_WORD: Record<string, string> = { '1h': '1 hour', '6h': '6 hours', '24h': '1 day', '3d': '3 days', '7d': '7 days', '30d': '30 days' };
export const AGE_TICK: Record<string, string> = { '1h': '1 hour', '6h': '6 hours', '24h': '1 day', '3d': '3 days', '7d': '7 days', '30d': '30 days' };
/** "at least a week old": the tokens a number counts */
export const AGE_OLD: Record<string, string> = { '1h': 'at least an hour old', '6h': 'at least 6 hours old', '24h': 'at least a day old', '3d': 'at least 3 days old', '7d': 'at least a week old', '30d': 'at least 30 days old' };
/** "a day" in "still trading a day after launch" */
export const AGE_AFTER: Record<string, string> = { '1h': 'an hour', '6h': '6 hours', '24h': 'a day', '3d': '3 days', '7d': 'a week', '30d': 'a month' };
/** "a week later", "a day later" */
export const AGE_LATER: Record<string, string> = { '1h': 'an hour later', '6h': '6 hours later', '24h': 'a day later', '3d': '3 days later', '7d': 'a week later', '30d': 'a month later' };

/**
 * The count a share was worked from, beside it. A share weighted by launchpad (all launchpads together) is not k of n,
 * so it never prints as one: it says how many tokens it is based on. weighted is also inferred when k/n is not the value,
 * for editions frozen before the API said so.
 */
export function base(s: Share, age: string, weighted?: boolean): string {
  const w = weighted || (s.value != null && s.n > 0 && Math.abs(s.k / s.n - s.value) > 1e-9);
  return w ? `counted from ${n(s.n)} tokens ${AGE_OLD[age]}` : `${n(s.k)} of ${n(s.n)} tokens ${AGE_OLD[age]}`;
}

/** The big number's caption, joining the forms once: "1 in 43 (2.3%, counted from 767 tokens at least a week old)". */
export function joined(s: Share, age: string, weighted?: boolean): string {
  const o = oneIn(s.value);
  return `${o ? o + ' (' + pct(s.value) + ', ' : pct(s.value) + ' ('}${base(s, age, weighted)})`;
}

/** Half gone by as the checks drawn support it: the 30 day check is not drawn, so a span reaching it is
 *  "over 7 days". */
export const halfSpan = (s: string | null | undefined) => (!s ? '' : /30 days/.test(s) ? 'over 7 days' : s);

/** The fewest tokens a share needs (the API's own floor). */
export const FLOOR_N = 30;

// ---- changes (Lists): tables take a sign, sentences say "down 15%" ----
const MINUS = '−';
const abs1 = (a: number) => (a < 0.0001 ? 'under 0.01%' : a < 0.01 ? (a * 100).toFixed(2) + '%' : (a * 100).toFixed(1) + '%');
/** "+4.2%", "−15.0%" */
export const chg = (v: number | null | undefined) => (v == null ? '' : Math.abs(v) < 0.00005 ? '0.0%' : Math.abs(v) < 0.0001 ? 'under 0.01%' : (v > 0 ? '+' : MINUS) + abs1(Math.abs(v)));
/** the size of a change in words: "15%", "4.2%" */
export const said = (v: number) => { const a = Math.abs(v) * 100; return a >= 99.5 && a < 100 ? a.toFixed(1) + '%' : Math.round(a * 10) / 10 >= 10 ? Math.round(a) + '%' : Math.round(a * 100) / 100 >= 1 ? a.toFixed(1) + '%' : a.toFixed(2) + '%'; };
/** "down 15%", "up 4.2%" */
export const chgSay = (v: number) => (v >= 0 ? `up ${said(v)}` : `down ${said(v)}`);
/** "18% down", "4.2% up" */
export const sizeSay = (v: number) => `${said(v)} ${v < 0 ? 'down' : 'up'}`;
/** "between 18% down and 12% down" */
export const rangeSay = (lo: number, hi: number) => `between ${said(lo)} ${lo < 0 ? 'down' : 'up'} and ${said(hi)} ${hi < 0 ? 'down' : 'up'}`;

/** The day after a 'YYYY-MM-DD' (or a timestamp's) day, as 'YYYY-MM-DD'. */
export const nextDay = (d: string) => new Date(Date.parse(d.slice(0, 10) + 'T00:00:00Z') + 864e5).toISOString().slice(0, 10);
