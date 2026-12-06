import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

// Words a reader should never see: they describe how the app is built or run, not their tokens or results.
const NEVER = [/\bno AI\b/, /\bin memory\b/i, /\bcookie/i, /\bthe service\b/i, /\bserver\b/i, /\bCollecting\b/];

describe('the words on the pages', () => {
  const dir = dirname(fileURLToPath(import.meta.url));
  for (const f of readdirSync(dir).filter((x) => x.endsWith('.ts') && !x.endsWith('.test.ts'))) {
    it(`${f} keeps to the reader's words`, () => {
      const lines = readFileSync(join(dir, f), 'utf8').split('\n').filter((l) => !/^\s*(\/\/|\/\*|\*)/.test(l)).map((l) => l.replace(/\s\/\/.*$/, ''));
      for (const re of NEVER) expect(lines.filter((l) => re.test(l))).toEqual([]);
    });
  }
});
