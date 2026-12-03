// What the first read of This week, Launchpads and one launchpad says, worked out once from the API's figures.
import type { Meta, Row, Table } from './api';
import type { Share } from './format';

/** The ages the first read draws: the ones /api/meta lists, born to 7 days. */
export const firstReadAges = (m: Meta) => m.ages.map((a) => a.key).filter((k) => k !== '30d');

/** The oldest age with a share, and its row: 7 days in a full week, earlier while the week is young. */
export function latest(t: Table, ages: string[]): { age: string; row: Row } | null {
  for (let i = ages.length - 1; i >= 0; i--) {
    const row = t.rows.find((r) => r.age === ages[i]);
    if (row && row.survival != null) return { age: ages[i], row };
  }
  return null;
}

export const shareOf = (r: Row): Share => ({ k: r.alive, n: r.at_risk, value: r.survival, lo: r.lo, hi: r.hi });

/** When the week's first 7 day figure can be read: a week after its first day, and not before the first token followed is
 *  a week old. */
export function sevenDayDue(from: string, m: Meta): string {
  const a = new Date(from + 'T00:00:00Z').getTime() + 7 * 864e5;
  const b = m.first_figure?.['7d'] ? new Date(m.first_figure['7d']).getTime() : 0;
  return new Date(Math.max(a, b)).toISOString();
}

export const rowAt = (t: Table, age: string) => t.rows.find((r) => r.age === age);
