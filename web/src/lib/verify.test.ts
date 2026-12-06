import { describe, expect, it } from 'vitest';
import { memoOf, sha256Hex } from './verify';

describe('verify', () => {
  it('works out SHA-256 as hex', async () => {
    expect(await sha256Hex(new TextEncoder().encode('abc').buffer as ArrayBuffer)).toBe('ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad');
  });
  it('reads the memo from the parsed instruction or the log', () => {
    const m = 'half-life:v1:edition:2026-12-05:' + 'ab'.repeat(32);
    expect(memoOf({ transaction: { message: { instructions: [{ program: 'system' }, { program: 'spl-memo', parsed: m }] } } })).toBe(m);
    expect(memoOf({ meta: { logMessages: ['Program MemoSq4gqABAXKb96qnH8TysNcWxMyWCqXgDLGmfcHr invoke [1]', `Program log: Memo (len ${m.length}): "${m}"`] } })).toBe(m);
    expect(memoOf(null)).toBeNull();
    expect(memoOf({ transaction: { message: { instructions: [] } } })).toBeNull();
  });
});
