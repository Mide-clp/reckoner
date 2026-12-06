import { describe, expect, it } from 'vitest';
import { latest } from './week';
import type { Table } from './api';

const table = (v: (number | null)[]) => ({ rows: ['1h', '6h', '24h', '3d', '7d'].map((age, i) => ({ age, survival: v[i] })) }) as unknown as Table;
const AGES = ['1h', '6h', '24h', '3d', '7d'];

describe('latest', () => {
  it('takes the oldest age with a share', () => {
    expect(latest(table([0.03, 0.02, 0.015, 0.01, null]), AGES)?.age).toBe('3d');
  });
  it('does not lead with an age above an earlier one', () => {
    expect(latest(table([0.023, 0.019, 0.016, 0.023, null]), AGES)?.age).toBe('24h');
  });
  it('skips an age with no share', () => {
    expect(latest(table([0.03, null, 0.02, null, null]), AGES)?.age).toBe('24h');
    expect(latest(table([null, null, null, null, null]), AGES)).toBeNull();
  });
});
