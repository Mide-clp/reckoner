<!-- Sign-in in the top bar: "Sign in" opens the slip (choose a wallet, read the message, sign it); signed in, the button reads
     "Your wallet" and opens that wallet's page. The wallet signs a message, never a transaction; nothing asks for a key. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { page } from '$app/state';
  import { signin as T } from '#lib/copy/shell';
  import { ask, me, loadMe, send } from '#lib/me.svelte';
  import { findWallets, connect, sign, refused, type Found } from '#lib/wallets';

  type Step = 'choose' | 'none' | 'connecting' | 'message' | 'signing' | 'refused' | 'failed' | 'limit';
  let open = $state(false);
  let step = $state<Step>('choose');
  let wallets = $state<Found[]>([]);
  let chosen: Found | null = null;
  let address = '';
  let message = $state('');
  let expires = $state(0);
  let expired = $state(false);
  let left = $state(0);
  let why = $state('');
  let opener: HTMLElement | null = null;
  let timer: ReturnType<typeof setInterval> | undefined;

  $effect(() => { loadMe(); });

  const short = (w: string) => `${w.slice(0, 4)}…${w.slice(-4)}`;
  const mine = $derived(!!me.wallet && page.url.pathname === `/wallet/${me.wallet}`);

  // a page may ask for the dialog (a sign-in offer beside what signing in gives)
  $effect(() => {
    const ask = () => start(null);
    window.addEventListener('sign-in', ask);
    return () => window.removeEventListener('sign-in', ask);
  });
  // the dialog covers the whole page, so it lives on the body, not inside the top bar
  function toBody(node: HTMLElement) { document.body.appendChild(node); return { destroy() { node.remove(); } }; }
  function start(e: MouseEvent | null) {
    if (e) { ask.reason = ''; ask.then = null; }
    opener = (e?.currentTarget ?? document.activeElement) as HTMLElement | null;
    wallets = findWallets();
    step = wallets.length ? 'choose' : 'none';
    expired = false;
    open = true;
  }
  function close() {
    open = false;
    clearInterval(timer);
    opener?.focus();
  }
  async function choose(f: Found) {
    chosen = f;
    step = 'connecting';
    try {
      address = await connect(f);
      await fresh();
    } catch (e) { fail(e); }
  }
  async function fresh() {
    const r = await fetch(`/api/auth/nonce?address=${encodeURIComponent(address)}`, { headers: { accept: 'application/json' } });
    const b = await r.json().catch(() => null);
    if (!r.ok) throw Object.assign(new Error(b?.error ?? ''), { status: r.status });
    message = b.message;
    expires = new Date(b.expires_at).getTime();
    tick();
    clearInterval(timer);
    timer = setInterval(tick, 1000);
    step = 'message';
  }
  function tick() {
    left = Math.max(0, Math.round((expires - Date.now()) / 1000));
    if (left === 0 && step === 'message') { expired = true; clearInterval(timer); fresh().catch(fail); }
  }
  async function signIt() {
    if (!chosen || step === 'signing') return;
    step = 'signing';
    clearInterval(timer);
    try {
      const signature = await sign(chosen, message);
      await send('POST', '/api/auth/verify', { address, message, signature });
      await loadMe();
      open = false;
      // signed in from a page's own offer: stay there and do what was asked
      if (ask.then) { const then = ask.then; ask.then = null; ask.reason = ''; then(); } else goto(`/wallet/${address}`);
    } catch (e) { fail(e); }
  }
  function fail(e: unknown) {
    clearInterval(timer);
    if (refused(e)) { step = 'refused'; return; }
    const st = (e as { status?: number }).status;
    why = (e as Error)?.message && st ? (e as Error).message : '';
    step = st === 429 ? 'limit' : 'failed';
  }
  const n = $derived(step === 'choose' || step === 'none' || step === 'connecting' ? 1 : step === 'message' ? 2 : 3);
  const mmss = $derived(`${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}`);
  function onkey(e: KeyboardEvent) { if (open && e.key === 'Escape') close(); }
  function autofocus(el: HTMLElement) { el.focus(); }
</script>

<svelte:window onkeydown={onkey} />

{#if me.ready}
  {#if me.wallet}
    <a class="who" href={`/wallet/${me.wallet}`} title={T.yoursTitle(short(me.wallet))} aria-current={mine ? 'page' : undefined}><span class="av" aria-hidden="true">{me.wallet.slice(0, 2)}</span><span class="addr">{T.yours}</span></a>
    {#if me.admin}<a class="who adm" href="/admin" aria-current={page.url.pathname === '/admin' ? 'page' : undefined}>{T.admin}</a>{/if}
  {:else}
    <button type="button" class="who in" onclick={start}>{T.button}</button>
  {/if}
{/if}

{#if open}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="screen" use:toBody onclick={(e) => { if (e.target === e.currentTarget) close(); }}>
    <div class="slip" role="dialog" aria-modal="true" aria-labelledby="slip-h">
      <button type="button" class="x" onclick={close}>{T.close}</button>
      <span class="lab">{T.kicker}</span>
      {#if step === 'none'}
        <h2 id="slip-h">{T.noneH}</h2>
      {:else if step === 'message' || step === 'signing'}
        <h2 id="slip-h">{expired ? T.expiredH : T.messageH}</h2>
      {:else if step === 'refused'}
        <h2 id="slip-h">{T.refusedH}</h2>
      {:else if step === 'failed'}
        <h2 id="slip-h">{T.failedH}</h2>
      {:else if step === 'limit'}
        <h2 id="slip-h">{T.limitH}</h2>
      {:else}
        <h2 id="slip-h">{T.title}</h2>
      {/if}
      <div class="sb">
        {#if step !== 'limit'}
          <ol class="steps">
            {#each T.steps as s, i (s)}<li aria-current={i + 1 === n ? 'step' : undefined} class:done={i + 1 < n}><i>{i + 1}</i>{s}</li>{/each}
          </ol>
        {/if}
        {#if step === 'choose' || step === 'connecting' || step === 'none'}
          {#if ask.reason}<p style="margin: 0 0 12px; padding: 8px 12px; background: var(--accent-soft); border-radius: var(--r); font: 500 14px/20px var(--sans)">{ask.reason}</p>{/if}
          <h3 style="font: 600 14px/20px var(--sans); margin: 0 0 6px">{T.givesH}</h3>
          <ul class="adds">{#each T.adds as [b, t] (b)}<li><b>{b}</b> {t}</li>{/each}</ul>
        {/if}
        {#if step === 'choose'}
          <div class="rows">
            {#each wallets as w (w.name)}
              <button type="button" class="wrow" onclick={() => choose(w)}><b>{w.name}</b><span>{T.found}</span><span class="go">{T.choose}</span></button>
            {/each}
          </div>
        {:else if step === 'connecting'}
          <p role="status">{T.connecting}</p>
        {:else if step === 'none'}
          {#each T.none as p (p)}<p>{p}</p>{/each}
        {:else if step === 'message' || step === 'signing'}
          <pre class="msg">{message}</pre>
          <p class="clock"><span>{T.single}</span> <span>{T.expiresIn} <b>{mmss}</b>.</span></p>
          {#if step === 'signing'}<p role="status">{T.signing}</p>{/if}
        {:else if step === 'refused'}
          <p class="note-g" role="alert"><b>{T.refused}</b> {T.refusedLine}</p>
        {:else if step === 'limit'}
          <p class="note-g" role="alert">{T.limit}</p>
        {:else if step === 'failed'}
          <p class="note-g" role="alert">{why || T.refusedLine}</p>
        {/if}
        {#if step !== 'none' && step !== 'limit'}<p class="never">{T.never}</p>{/if}
      </div>
      <div class="acts">
        {#if step === 'message' || step === 'signing'}
          <button type="button" class="btn quiet" onclick={close}>{T.cancel}</button>
          <button type="button" class="btn accent" use:autofocus disabled={step === 'signing'} onclick={signIt}>{T.signIt}</button>
        {:else if step === 'refused' || step === 'failed'}
          <button type="button" class="btn quiet" onclick={close}>{T.notNow}</button>
          <button type="button" class="btn accent" use:autofocus onclick={() => (chosen ? choose(chosen) : (step = 'choose'))}>{T.tryAgain}</button>
        {:else if step === 'none' || step === 'limit'}
          <button type="button" class="btn accent" use:autofocus onclick={close}>{T.keepReading}</button>
        {:else}
          <button type="button" class="btn quiet" use:autofocus onclick={close}>{T.notNow}</button>
        {/if}
      </div>
    </div>
  </div>
{/if}
