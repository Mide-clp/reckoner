// What the first read of This week, Launchpads and one launchpad says, worked out once from the API's figures.
import type { Meta, Row, Table } from './api';
import type { Share } from './format';

/** The ages the first read draws: the ones /api/meta lists, born to 7 days. */
export const firstReadAges = (m: Meta) => m.ages.map((a) => a.key).filter((k) => k !== '30d');

/** The oldest age with a share that is not above an earlier age's share, and its row: 7 days in a full week,
 *  earlier while the week is young. Each age is counted from the tokens old enough to reach it, so a later age can
 *  come out above an earlier one while few tokens are that old; such an age does not lead the page. */
export function latest(t: Table, ages: string[]): { age: string; row: Row } | null {
  let out: { age: string; row: Row } | null = null, low = Infinity;
  for (const age of ages) {
    const row = t.rows.find((r) => r.age === age);
    if (!row || row.survival == null) continue;
    if (row.survival <= low) { out = { age, row }; low = row.survival; }
  }
  return out;
}

export const shareOf = (r: Row): Share => ({ k: r.alive, n: r.at_risk, value: r.survival, lo: r.lo, hi: r.hi });

/** When the week's first 7 day figure can be read: the day after its first day's tokens are all a week old (the launchpad
 *  pages' own date), and not before the first token followed is a week old. */
export function sevenDayDue(from: string, m: Meta): string {
  const a = new Date(from + 'T00:00:00Z').getTime() + 8 * 864e5;
  // the day after the first tokens are a week old, as on the launchpad pages
  const b = m.first_figure?.['7d'] ? Math.floor(new Date(m.first_figure['7d']).getTime() / 864e5 + 1) * 864e5 : 0;
  return new Date(Math.max(a, b)).toISOString();
}

export const rowAt = (t: Table, age: string) => t.rows.find((r) => r.age === age);
