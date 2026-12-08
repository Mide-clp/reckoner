// Verify an edition in the browser: work out the SHA-256 of the file as served, and read the memo of the transaction
// Reckoner wrote to Solana, straight from a public Solana RPC. Nothing is sent to Reckoner but the file download.

export async function sha256Hex(bytes: ArrayBuffer): Promise<string> {
  const d = await crypto.subtle.digest('SHA-256', bytes);
  return [...new Uint8Array(d)].map((b) => b.toString(16).padStart(2, '0')).join('');
}


/** The memo text in a getTransaction answer (jsonParsed): the Memo program's parsed instruction, or its log line. */
export function memoOf(tx: unknown): string | null {
  const t = tx as { transaction?: { message?: { instructions?: { program?: string; parsed?: unknown }[] } }; meta?: { logMessages?: string[] } } | null;
  for (const ix of t?.transaction?.message?.instructions ?? []) {
    if ((ix.program === 'spl-memo' || ix.program === 'memo') && typeof ix.parsed === 'string') return ix.parsed;
  }
  for (const l of t?.meta?.logMessages ?? []) {
    const m = /Memo \(len \d+\): "(.*)"$/.exec(l);
    if (m) return m[1].replace(/\\"/g, '"');
  }
  return null;
}

/** What a check found. state says which sentence the page shows:
 *  - ok: the file's fingerprint is the one in the memo read from Solana;
 *  - file: the file was downloaded whole, twice, and its fingerprint is not the edition's;
 *  - memo: the memo was read from Solana and names another fingerprint;
 *  - unreachable: the file or the memo could not be read. That is never a mismatch. */
export type Outcome = { state: 'ok' | 'file' | 'memo' | 'unreachable'; file: string; memo: string | null; blockTime: number | null;
  /** where the memo was read: a public Solana node asked by this browser, or the app's own read after none answered */
  via?: 'direct' | 'relay' };

/** Public Solana RPCs a browser may ask, tried in order. Solana's own public address refuses browsers (403), so
 *  it is not here. */
export const PUBLIC_RPCS: Record<string, string[]> = {
  'mainnet-beta': ['https://solana-rpc.publicnode.com', 'https://solana-mainnet.gateway.tatum.io'],
  devnet: ['https://api.devnet.solana.com'],
};

/** Nodes that refuse every browser: asking them only costs the reader time. */
export const REFUSES_BROWSERS = ['https://api.mainnet-beta.solana.com'];

type Fetch = typeof fetch;

/** The file's SHA-256, or null when it could not be downloaded whole. */
async function fileHash(href: string, f: Fetch): Promise<string | null> {
  try {
    const r = await f(href, { cache: 'no-store' });
    if (!r.ok) return null;
    const bytes = await r.arrayBuffer();
    const want = Number(r.headers.get('content-length') ?? '');
    if (want > 0 && !r.headers.get('content-encoding') && bytes.byteLength !== want) return null;
    return await sha256Hex(bytes);
  } catch {
    return null;
  }
}

/** The transaction from one source, or null when it did not answer with one. */
async function readTx(src: { relay: string } | { rpc: string }, signature: string, f: Fetch): Promise<unknown | null> {
  try {
    const r = 'relay' in src
      ? await f(src.relay, { cache: 'no-store' })
      : await f(src.rpc, {
          method: 'POST', headers: { 'content-type': 'application/json' },
          body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'getTransaction', params: [signature, { encoding: 'jsonParsed', maxSupportedTransactionVersion: 0, commitment: 'confirmed' }] }),
        });
    if (!r.ok) return null;
    const j = await r.json();
    return j && !j.error && j.result ? j.result : null;
  } catch {
    return null;
  }
}

/** prefix is the memo's text before the fingerprint: a sealed edition's memo is the prefix, then its file's SHA-256.
 *  The memo is read from each public RPC in order, so the check does not rest on the app. Only when none of them
 *  answers is it read through relay (the app's own read of Solana), and the outcome says so. The first source
 *  that gives a transaction with a memo is used. A source that fails, or answers without a memo, is passed
 *  over. Only a memo that was read and differs is "memo"; only a file read whole twice and differing is "file". */
export async function verifyEdition(o: { prefix: string; sha: string; datasetHref: string; signature: string; relay?: string; rpcs: string[]; fetch?: Fetch }): Promise<Outcome> {
  const f = o.fetch ?? fetch;
  const out: Outcome = { state: 'unreachable', file: '', memo: null, blockTime: null };
  let file = await fileHash(o.datasetHref, f);
  if (file == null) return out;
  if (file !== o.sha) {
    // a cut-off or stale download is not tampering: the file is read once more before it is called different
    const again = await fileHash(o.datasetHref, f);
    if (again == null) return out;
    file = again;
  }
  out.file = file;
  if (file !== o.sha) return { ...out, state: 'file' };
  const sources: ({ relay: string } | { rpc: string })[] = [...o.rpcs.map((rpc) => ({ rpc })), ...(o.relay ? [{ relay: o.relay }] : [])];
  for (const src of sources) {
    const tx = await readTx(src, o.signature, f);
    const memo = tx ? memoOf(tx) : null;
    if (memo == null) continue;
    out.memo = memo;
    out.blockTime = (tx as { blockTime?: number }).blockTime ?? null;
    return { ...out, state: memo === o.prefix + file ? 'ok' : 'memo', via: 'relay' in src ? 'relay' : 'direct' };
  }
  return out;
}
