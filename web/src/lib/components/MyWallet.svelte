<!-- Shown on the wallet page only to the wallet that is signed in: sign out, or delete my data (signed out everywhere;
     the results stay because they were never stored). -->
<script lang="ts">
  import { signin as T } from '#lib/copy/shell';
  import { me, signOut, deleteMyData } from '#lib/me.svelte';

  let { wallet }: { wallet: string } = $props();
  let confirm = $state(false);
  let busy = $state(false);
  let error = $state('');
  let done = $state(false);
  async function out() {
    busy = true; error = '';
    try { await signOut(); } catch (e) { error = (e as Error).message; }
    busy = false;
  }
  async function del() {
    busy = true; error = '';
    try { await deleteMyData(); confirm = false; done = true; } catch (e) { error = (e as Error).message; }
    busy = false;
  }
  function autofocus(el: HTMLElement) { el.focus(); }
</script>

{#if done}
  <p class="mine" role="status">{T.delDone} <a href="/">{T.keepReading}</a></p>
{:else if me.wallet === wallet}
  <div class="mine">
    <span>{T.signedAs}</span>
    <button type="button" class="btn quiet" disabled={busy} onclick={out}>{T.signOut}</button>
    <button type="button" class="btn quiet" disabled={busy} onclick={() => (confirm = true)}>{T.del}</button>
    {#if error && !confirm}<span role="alert">{error}</span>{/if}
  </div>
{/if}

{#if confirm}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="screen" onclick={(e) => { if (e.target === e.currentTarget && !busy) confirm = false; }}>
    <div class="slip" role="alertdialog" aria-modal="true" aria-labelledby="del-h">
      <button type="button" class="x" onclick={() => (confirm = false)}>{T.close}</button>
      <h2 id="del-h">{T.delH}</h2>
      <p>{T.delBody}</p>
      {#if error}<p class="note-g" role="alert">{error}</p>{/if}
      <div class="acts">
        <button type="button" class="btn quiet" use:autofocus onclick={() => (confirm = false)}>{T.cancel}</button>
        <button type="button" class="btn accent" disabled={busy} onclick={del}>{T.delDo}</button>
      </div>
    </div>
  </div>
{/if}

<style>
  .mine { display: flex; flex-wrap: wrap; gap: 8px 12px; align-items: center; margin: 8px 0 24px; padding: 12px 14px; border-radius: var(--r-lg); background: var(--surface-2); font: 400 14px/20px var(--sans); }
  .mine span { flex: 1 1 16em; }
</style>
