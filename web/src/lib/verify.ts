// Verify an edition in the browser: work out the SHA-256 of the file as served, and read the memo of the transaction
// Half-Life wrote to Solana, straight from a public Solana RPC. Nothing is sent to Half-Life but the file download.

export async function sha256Hex(bytes: ArrayBuffer): Promise<string> {
  const d = await crypto.subtle.digest('SHA-256', bytes);
  return [...new Uint8Array(d)].map((b) => b.toString(16).padStart(2, '0')).join('');
}

/** The memo a sealed edition carries: half-life:v1:{id}:{sha256}. */
export const expectedMemo = (id: number, sha: string) => `half-life:v1:${id}:${sha}`;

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

export type Outcome = { file: string; fileOk: boolean; memo: string | null; memoOk: boolean; blockTime: number | null; error?: string };

export async function verifyEdition(o: { id: number; sha: string; datasetHref: string; signature: string; rpc: string }): Promise<Outcome> {
  const bytes = await (await fetch(o.datasetHref, { cache: 'no-store' })).arrayBuffer();
  const file = await sha256Hex(bytes);
  const out: Outcome = { file, fileOk: file === o.sha, memo: null, memoOk: false, blockTime: null };
  try {
    const r = await fetch(o.rpc, {
      method: 'POST', headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'getTransaction', params: [o.signature, { encoding: 'jsonParsed', maxSupportedTransactionVersion: 0, commitment: 'confirmed' }] }),
    });
    const j = await r.json();
    out.memo = memoOf(j.result);
    out.blockTime = j.result?.blockTime ?? null;
    out.memoOk = out.memo === expectedMemo(o.id, file);
  } catch (e) {
    out.error = 'rpc';
  }
  return out;
}
