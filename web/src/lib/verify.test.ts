import { describe, expect, it } from 'vitest';
import { memoOf, sha256Hex, verifyEdition } from './verify';

const FILE = new TextEncoder().encode('{"day":"2026-12-07"}');
const PREFIX = 'reckoner:v1:edition:2026-12-07:';
const RELAY = '/api/editions/2026-12-07/record';
const RPC = 'https://rpc.example';
const RPC2 = 'https://rpc2.example';
const tx = (memo: string) => ({ blockTime: 1, transaction: { message: { instructions: [{ program: 'spl-memo', parsed: memo }] } } });
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'content-type': 'application/json' } });

/** A fetch whose answers are set per address; a function answer is called each time. */
function net(routes: Record<string, () => Response | Promise<Response>>) {
  const asked: string[] = [];
  const f = (async (u: RequestInfo | URL) => {
    asked.push(String(u));
    const h = routes[String(u)];
    if (!h) throw new TypeError('Failed to fetch');
    return h();
  }) as typeof fetch;
  return { f, asked };
}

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

describe('verifyEdition', async () => {
  const sha = await sha256Hex(FILE.buffer as ArrayBuffer);
  const file = () => new Response(FILE);
  const run = (routes: Record<string, () => Response | Promise<Response>>) => {
    const n = net(routes);
    return verifyEdition({ prefix: PREFIX, sha, datasetHref: '/file', signature: 'sig', relay: RELAY, rpcs: [RPC, RPC2], fetch: n.f }).then((out) => ({ out, asked: n.asked }));
  };

  it('reads a public node directly and never asks the app when one answers', async () => {
    const { out, asked } = await run({ '/file': file, [RPC]: () => json({ result: tx(PREFIX + sha) }), [RELAY]: () => json({ result: tx(PREFIX + sha) }) });
    expect(out).toMatchObject({ state: 'ok', via: 'direct' });
    expect(asked).toEqual(['/file', RPC]);
  });
  it('asks the second public node when the first fails', async () => {
    const { out, asked } = await run({ '/file': file, [RPC]: () => json({}, 403), [RPC2]: () => json({ result: tx(PREFIX + sha) }) });
    expect(out).toMatchObject({ state: 'ok', via: 'direct' });
    expect(asked).toEqual(['/file', RPC, RPC2]);
  });
  it('goes through the app only when no public node answers, and says so', async () => {
    const { out, asked } = await run({ '/file': file, [RPC]: () => json({}, 403), [RPC2]: () => json({}, 429), [RELAY]: () => json({ result: tx(PREFIX + sha) }) });
    expect(out).toMatchObject({ state: 'ok', via: 'relay' });
    expect(asked).toEqual(['/file', RPC, RPC2, RELAY]);
  });
  it('is unreachable, never a mismatch, when every Solana read fails', async () => {
    for (const bad of [() => json({}, 403), () => json({ error: { code: -32005 } }), () => json({ result: null }), () => new Response('<html>', { status: 200 }), () => { throw new TypeError('Failed to fetch'); }]) {
      const { out } = await run({ '/file': file, [RELAY]: bad, [RPC]: bad, [RPC2]: bad });
      expect(out.state).toBe('unreachable');
    }
  });
  it('is unreachable when a source answers with a transaction that has no memo', async () => {
    const { out } = await run({ '/file': file, [RELAY]: () => json({ result: { transaction: { message: { instructions: [] } } } }), [RPC]: () => json({}, 403) });
    expect(out.state).toBe('unreachable');
  });
  it('is unreachable when the file cannot be downloaded', async () => {
    for (const bad of [() => new Response('Bad Gateway', { status: 502 }), () => { throw new TypeError('Failed to fetch'); }]) {
      const { out, asked } = await run({ '/file': bad, [RELAY]: () => json({ result: tx(PREFIX + sha) }) });
      expect(out.state).toBe('unreachable');
      expect(asked).not.toContain(RELAY);
    }
  });
  it('reads the file once more before calling it different', async () => {
    let k = 0;
    const { out } = await run({ '/file': () => (k++ === 0 ? new Response('cut off') : file()), [RELAY]: () => json({ result: tx(PREFIX + sha) }) });
    expect(out.state).toBe('ok');
  });
  it('says the file differs only when it was read whole twice and differs', async () => {
    const { out } = await run({ '/file': () => new Response('another file'), [RELAY]: () => json({ result: tx(PREFIX + sha) }) });
    expect(out.state).toBe('file');
  });
  it('says the memo differs only when a memo was read and names another fingerprint', async () => {
    const { out } = await run({ '/file': file, [RELAY]: () => json({ result: tx(PREFIX + 'ab'.repeat(32)) }) });
    expect(out.state).toBe('memo');
    expect(out.memo).toBe(PREFIX + 'ab'.repeat(32));
  });
});
