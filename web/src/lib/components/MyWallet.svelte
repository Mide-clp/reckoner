<!-- Shown on the wallet page only to the wallet that is signed in: sign out, or delete my data (signed out everywhere;
     the results stay because they were never stored). -->
<script lang="ts">
  import { signin as T } from '#lib/copy/shell';
  import { me, signOut } from '#lib/me.svelte';
  import DeleteData from './DeleteData.svelte';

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
</script>

{#if done}
  <p class="mine" role="status">{T.delDone} <a href="/">{T.keepReading}</a></p>
{:else if me.wallet === wallet}
  <div class="mine">
    <span>{T.signedAs}</span>
    <button type="button" class="btn quiet" disabled={busy} onclick={out}>{T.signOut}</button>
    <button type="button" class="btn quiet" disabled={busy} onclick={() => (confirm = true)}>{T.del}</button>
    {#if error}<span role="alert">{error}</span>{/if}
  </div>
{/if}

<DeleteData bind:open={confirm} ondone={() => (done = true)} />

<style>
  .mine { display: flex; flex-wrap: wrap; gap: 8px 12px; align-items: center; margin: 8px 0 24px; padding: 12px 14px; border-radius: var(--r-lg); background: var(--surface-2); font: 400 14px/20px var(--sans); }
  .mine span { flex: 1 1 16em; }
</style>
