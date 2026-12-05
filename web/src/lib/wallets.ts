// Solana wallets the browser offers, found without a wallet library: each extension puts its provider on window.
// Only connect and signMessage are used; nothing asks for a key, and no transaction is ever built.
type Provider = {
  connect: () => Promise<{ publicKey?: { toString(): string } } | void>;
  signMessage: (m: Uint8Array, enc?: string) => Promise<{ signature: Uint8Array } | Uint8Array>;
  publicKey?: { toString(): string } | null;
};
export type Found = { name: string; p: Provider };

export function findWallets(): Found[] {
  if (typeof window === 'undefined') return [];
  const w = window as unknown as Record<string, any>;
  const out: Found[] = [];
  const add = (name: string, p: any) => { if (p?.connect && p?.signMessage && !out.some((f) => f.p === p)) out.push({ name, p }); };
  add('Phantom', w.phantom?.solana);
  add('Solflare', w.solflare);
  add('Backpack', w.backpack?.solana ?? w.backpack);
  add('Glow', w.glowSolana);
  add('A Solana wallet', w.solana);
  return out;
}

export async function connect(f: Found): Promise<string> {
  const r = await f.p.connect();
  const k = (r && 'publicKey' in r && r.publicKey) || f.p.publicKey;
  if (!k) throw new Error('no address');
  return k.toString();
}

/** The signature, base64, for the core's /api/auth/verify. */
export async function sign(f: Found, message: string): Promise<string> {
  const r = await f.p.signMessage(new TextEncoder().encode(message), 'utf8');
  const sig = r instanceof Uint8Array ? r : r.signature;
  let s = '';
  for (const b of sig) s += String.fromCharCode(b);
  return btoa(s);
}

/** The wallet said no: code 4001, or a message saying so. */
export const refused = (e: unknown) => {
  const x = e as { code?: number; name?: string; message?: string } | null;
  return x?.code === 4001 || /reject|cancel|denied|declined/i.test(`${x?.name ?? ''} ${x?.message ?? ''}`);
};
