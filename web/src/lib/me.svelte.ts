// The reader's own sign-in, shared by the top bar and the pages that add to it. Read once per page load.
export type Followed = { id: string; name?: string };
export type Kind = 'launchpad' | 'narrative' | 'wallet';
export const me = $state<{
  ready: boolean; wallet: string | null; admin: boolean;
  following: Record<Kind, Followed[]>; lastVisit: string | null; checks: { used: number; limit: number } | null; maxWallets: number;
}>({ ready: false, wallet: null, admin: false, following: { launchpad: [], narrative: [], wallet: [] }, lastVisit: null, checks: null, maxWallets: 10 });

const none = (): Record<Kind, Followed[]> => ({ launchpad: [], narrative: [], wallet: [] });

export async function loadMe() {
  try {
    const r = await fetch('/api/me', { headers: { accept: 'application/json' } });
    const b = r.ok ? await r.json() : null;
    me.wallet = b?.signed_in ? b.wallet : null;
    me.admin = !!b?.signed_in && b.admin === true;
    me.following = { ...none(), ...(b?.following ?? {}) };
    me.lastVisit = b?.last_visit ?? null;
    me.checks = b?.wallet_checks ?? null;
    me.maxWallets = b?.max_wallets ?? 10;
  } catch { me.wallet = null; me.admin = false; me.following = none(); }
  me.ready = true;
}

/** A change to the reader's own account: JSON, from this site only. Throws with the core's sentence when refused. */
export async function send(method: string, path: string, body?: unknown) {
  const r = await fetch(path, { method, headers: { 'content-type': 'application/json', accept: 'application/json' }, body: body === undefined ? '{}' : JSON.stringify(body) });
  const b = await r.json().catch(() => null);
  if (!r.ok) throw Object.assign(new Error(b?.error ?? `${path}: ${r.status}`), { status: r.status });
  return b;
}

const forget = () => { me.wallet = null; me.admin = false; me.following = none(); me.lastVisit = null; };
export async function signOut() { await send('POST', '/api/auth/signout'); forget(); }
export async function deleteMyData() { await send('DELETE', '/api/me'); forget(); }

export const follows = (kind: Kind, id: string) => me.following[kind].some((f) => f.id === id);
/** Follow or stop following one thing; answers whether it is followed now. */
export async function setFollow(kind: Kind, id: string, name: string, on: boolean): Promise<boolean> {
  await send(on ? 'PUT' : 'DELETE', `/api/me/following/${kind}/${encodeURIComponent(id)}`);
  me.following[kind] = on ? [...me.following[kind].filter((f) => f.id !== id), { id, name }] : me.following[kind].filter((f) => f.id !== id);
  return on;
}

/** Ask the top bar's dialog to open, with the reason on its first line and something to do once signed in. */
export const ask = $state<{ reason: string; then: (() => void) | null }>({ reason: '', then: null });
export function askSignIn(reason = '', then: (() => void) | null = null) {
  ask.reason = reason; ask.then = then;
  window.dispatchEvent(new Event('sign-in'));
}
