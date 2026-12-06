// The reader's own sign-in, shared by the top bar and the wallet page. Read once per page load; nothing else is kept.
export const me = $state<{ ready: boolean; wallet: string | null; admin: boolean }>({ ready: false, wallet: null, admin: false });

export async function loadMe() {
  try {
    const r = await fetch('/api/me', { headers: { accept: 'application/json' } });
    const b = r.ok ? await r.json() : null;
    me.wallet = b?.signed_in ? b.wallet : null;
    me.admin = !!b?.signed_in && b.admin === true;
  } catch { me.wallet = null; me.admin = false; }
  me.ready = true;
}

/** A change to the reader's own account: JSON, from this site only. Throws with the core's sentence when refused. */
export async function send(method: string, path: string, body?: unknown) {
  const r = await fetch(path, { method, headers: { 'content-type': 'application/json', accept: 'application/json' }, body: body === undefined ? '{}' : JSON.stringify(body) });
  const b = await r.json().catch(() => null);
  if (!r.ok) throw Object.assign(new Error(b?.error ?? `${path}: ${r.status}`), { status: r.status });
  return b;
}

export async function signOut() { await send('POST', '/api/auth/signout'); me.wallet = null; me.admin = false; }
export async function deleteMyData() { await send('DELETE', '/api/me'); me.wallet = null; me.admin = false; }
