<!-- Follow: keeps a launchpad, a narrative or a wallet for the signed-in reader. Signed out, it opens the sign-in
     dialog with its reason and follows once the reader is in. -->
<script lang="ts">
  import { askSignIn, follows, me, setFollow, type Kind } from '#lib/me.svelte';
  import { following as W, signin } from '#lib/copy/shell';

  let { kind, id, name }: { kind: Kind; id: string; name: string } = $props();
  let said = $state('');
  let busy = $state(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  const on = $derived(follows(kind, id));

  async function set(to: boolean) {
    busy = true;
    try { await setFollow(kind, id, name, to); said = to ? W.now(name) : W.off(name); }
    catch (e) { said = (e as Error)?.message || W.failed; }
    busy = false;
    clearTimeout(timer); timer = setTimeout(() => (said = ''), 4000);
  }
  function press() {
    if (!me.wallet) { askSignIn(signin.reasons.follow(name), () => set(true)); return; }
    set(!on);
  }
</script>

{#if me.ready}
  <button type="button" class="fw" class:on aria-pressed={on} aria-label={W.label(name, on)} disabled={busy} onclick={press}>
    <svg viewBox="0 0 16 16" aria-hidden="true">{#if on}<path d="m3 8 3.5 3.5L13 5" />{:else}<path d="M8 3v10M3 8h10" />{/if}</svg>{on ? W.on : W.follow}
  </button>
{/if}
<p class="toast" role="status">{said}</p>

<style>
  .fw { display: inline-flex; align-items: center; gap: 6px; height: 32px; padding: 0 12px; font: 500 14px/20px var(--sans); color: var(--ink); background: var(--surface); border: 1px solid var(--border); border-radius: var(--r); cursor: pointer; }
  .fw.on { background: var(--accent-soft); border-color: transparent; }
  .fw:disabled { opacity: 0.6; cursor: default; }
  .fw svg { width: 14px; height: 14px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
  .toast { position: fixed; left: 50%; bottom: 20px; transform: translateX(-50%); z-index: 30; margin: 0; max-width: min(92vw, 520px); padding: 10px 14px; background: var(--ink); color: var(--surface); border-radius: var(--r-md); font: 400 14px/20px var(--sans); }
  .toast:empty { display: none; }
</style>
