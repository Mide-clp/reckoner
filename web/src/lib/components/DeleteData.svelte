<!-- Delete my data: the confirm dialog, opened from the Yours menu or from the reader's own wallet page. Once done it
     says so and offers the way back to reading. -->
<script lang="ts">
  import { signin as T } from '#lib/copy/shell';
  import { deleteMyData } from '#lib/me.svelte';

  let { open = $bindable(false), ondone }: { open?: boolean; ondone?: () => void } = $props();
  let busy = $state(false);
  let error = $state('');
  let done = $state(false);
  let opener: HTMLElement | null = null;

  $effect(() => {
    if (open) { opener = document.activeElement as HTMLElement | null; error = ''; done = false; }
  });
  function close() {
    if (busy) return;
    open = false;
    if (done) ondone?.(); else opener?.focus();
  }
  async function del() {
    busy = true; error = '';
    try { await deleteMyData(); done = true; } catch (e) { error = (e as Error).message; }
    busy = false;
  }
  function onkey(e: KeyboardEvent) { if (open && e.key === 'Escape') close(); }
  function autofocus(el: HTMLElement) { el.focus(); }
  // the dialog covers the whole page, so it lives on the body
  function toBody(node: HTMLElement) { document.body.appendChild(node); return { destroy() { node.remove(); } }; }
</script>

<svelte:window onkeydown={onkey} />

{#if open}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="screen" use:toBody onclick={(e) => { if (e.target === e.currentTarget) close(); }}>
    <div class="slip" role="alertdialog" aria-modal="true" aria-labelledby="del-h">
      <button type="button" class="x" onclick={close}>{T.close}</button>
      <h2 id="del-h">{T.delH}</h2>
      {#if done}
        <p role="status">{T.delDone}</p>
        <div class="acts"><button type="button" class="btn accent" use:autofocus onclick={close}>{T.keepReading}</button></div>
      {:else}
        <p>{T.delBody}</p>
        {#if error}<p class="note-g" role="alert">{error}</p>{/if}
        <div class="acts">
          <button type="button" class="btn quiet" use:autofocus onclick={close}>{T.cancel}</button>
          <button type="button" class="btn accent" disabled={busy} onclick={del}>{T.delDo}</button>
        </div>
      {/if}
    </div>
  </div>
{/if}
