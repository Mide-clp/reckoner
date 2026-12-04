import { describe, expect, it } from 'vitest';
import { base, date, joined, longDate, n, oneIn, pct, period, points, time, usd } from './format';

describe('the number rule', () => {
  it('prints percent by size', () => {
    expect(pct(0.4794)).toBe('48%');
    expect(pct(0.02345)).toBe('2.3%');
    expect(pct(0.0042)).toBe('0.42%');
    expect(pct(0.00005)).toBe('under 0.01%');
    expect(pct(0)).toBe('0.0%');
    expect(pct(null)).toBe('');
  });
  it('says 1 in N for small shares only', () => {
    expect(oneIn(0.02345)).toBe('1 in 43');
    expect(oneIn(0.25)).toBe('1 in 4');
    expect(oneIn(0.6)).toBeNull();
    expect(oneIn(0)).toBeNull();
  });
  it('never prints a weighted share as k of n', () => {
    const s = { k: 22, n: 767, value: 0.02345, lo: 0.013, hi: 0.034 };
    expect(base(s, '7d', true)).toBe('counted from 767 tokens at least a week old');
    // frozen before the API said "weighted": k/n is not the value, so it is weighted all the same
    expect(base(s, '7d')).toBe('counted from 767 tokens at least a week old');
    expect(base({ k: 9, n: 412, value: 9 / 412, lo: 0, hi: 0 }, '7d')).toBe('9 of 412 tokens at least a week old');
    expect(joined(s, '7d', true)).toBe('1 in 43 (2.3%, counted from 767 tokens at least a week old)');
  });
  it('spells out points and money', () => {
    expect(points(0.021)).toBe('2.1 points');
    expect(points(-0.01)).toBe('1 point');
    expect(usd(5000)).toBe('$5,000');
    expect(usd(282.2e6)).toBe('$282 million');
    expect(usd(10.04e9)).toBe('$10.0 billion');
    expect(n(10681)).toBe('10,681');
  });
  it('names dates and periods the one way', () => {
    expect(date('2026-11-30')).toBe('30 Nov 2026');
    expect(longDate('2026-11-30T00:30:00Z')).toBe('30 November 2026');
    expect(time('2026-11-30T00:30:00Z')).toBe('30 Nov 2026, 00:30 UTC');
    expect(period('2026-11-23', '2026-11-29')).toBe('23 to 29 Nov 2026');
    expect(period('2026-11-30', '2026-12-06')).toBe('30 Nov to 6 Dec 2026');
    expect(period('2026-12-28', '2027-01-03', true)).toBe('28 December 2026 to 3 January 2027');
  });
});
