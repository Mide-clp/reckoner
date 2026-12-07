<!-- The wallet paste: a Solana address is 32 to 44 base58 letters and numbers. Nothing is
     signed and the address is not stored; it goes to the wallet page in the address bar. -->
<script lang="ts">
  import { goto } from '$app/navigation';
  import { lists as W } from '#lib/copy/lists';
  import Help from '#lib/components/Help.svelte';
  import ResetAt from '#lib/components/ResetAt.svelte';
  import { askSignIn, me } from '#lib/me.svelte';
  import { following as F, signin } from '#lib/copy/shell';
  const left = $derived(me.checks ? Math.max(0, me.checks.limit - me.checks.used) : 0);
  const shut = $derived(me.ready && !me.wallet && !!me.checks && left === 0);
  let { h, lead, view = '', note = W.wallet.note }: { h: string; lead: string; view?: string; note?: string } = $props();
  const OK = /^[1-9A-HJ-NP-Za-km-z]{32,44}$/;
  let v = $state('');
  let err = $state('');
  let input: HTMLInputElement;
  function submit(e: SubmitEvent) {
    e.preventDefault();
    const a = v.trim();
    if (!OK.test(a)) { err = a ? W.wallet.bad : W.wallet.empty; input.focus(); return; }
    goto(`/wallet/${a}${view ? `?view=${view}` : ''}`);
  }
</script>

<section class="wp" aria-labelledby="wp-h">
  <h2 id="wp-h">{h}<Help key={view === 'narratives' ? 'wp-narr' : 'wp-lists'} label={h} /></h2>
  <p class="lead">{lead}</p>
  <form class="paste" novalidate onsubmit={submit}>
    <label for="addr">{W.wallet.label}</label>
    <input id="addr" disabled={shut} bind:this={input} bind:value={v} oninput={() => (err = '')} autocomplete="off" spellcheck="false" placeholder={W.wallet.placeholder} aria-describedby="addr-err" aria-invalid={err ? 'true' : undefined} />
    <button class="btn accent" type="submit" disabled={shut}>{W.wallet.button}</button>
    <p class="err" id="addr-err" role="alert">{err}</p>
    <p class="pnote">{note}</p>
  </form>
  {#if me.ready && !me.wallet && me.checks}
    {#if left > 0}
      {@const l = F.limit(me.checks.limit, left)}
      <p class="lim">{l[0]} <b>{l[1]}</b> <button type="button" class="linkb" onclick={() => askSignIn(signin.reasons.checks)}>{F.limitGo}</button></p>
    {:else}
      <p class="lim full"><b>{F.atLimit}</b> {F.moreAt} <ResetAt />{F.orSignIn(me.checks.limit)} <button type="button" class="btn quiet" onclick={() => askSignIn(signin.reasons.checks)}>{F.atLimitGo}</button></p>
    {/if}
  {/if}
</section>

<style>
  .wp { margin: 36px 0 0; padding: 20px 22px; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); max-width: 46em; }
  .wp h2 { font: 600 18px/26px var(--serif); margin: 0; }
  .wp .lead { margin: 4px 0 14px; color: var(--soft); font-size: 14px; }
  .paste { display: flex; gap: 8px; margin: 0; flex-wrap: wrap; max-width: 760px; }
  .paste label { flex-basis: 100%; font: 500 13px/18px var(--sans); color: var(--soft); }
  .paste input { flex: 1 1 260px; min-width: 0; height: 40px; padding: 0 12px; font: 400 14px/20px var(--mono); color: var(--ink); background: var(--surface); border: 0; border-radius: var(--r-md); box-shadow: var(--sh-xs), inset 0 0 0 1px var(--border-strong); }
  .paste input::placeholder { color: var(--soft); font-family: var(--sans); }
  .paste input[aria-invalid='true'] { box-shadow: inset 0 0 0 1.5px var(--accent-ink); }
  .paste .btn { height: 40px; }
  .paste .err { flex-basis: 100%; margin: 0; font: 500 13px/18px var(--sans); color: var(--accent-ink); }
  .paste .err:empty { display: none; }
  .pnote { flex-basis: 100%; margin: 0; font: 400 13px/18px var(--sans); color: var(--soft); }
  @media (max-width: 1023px) { .wp { padding: 16px; } }
  .lim { margin: 12px 0 0; font: 400 14px/20px var(--sans); color: var(--soft); } .lim b { color: var(--ink); }
  .lim.full { padding: 10px 12px; background: var(--accent-soft); border-radius: var(--r); color: var(--ink); }
  .linkb { font: inherit; color: var(--ink); background: none; border: 0; padding: 0; text-decoration: underline; cursor: pointer; }
</style>
