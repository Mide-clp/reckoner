<!-- Share one number as a picture: the share link, which shows the card when pasted
     into a post or chat, and the picture itself. Shown only where the card exists.
     A signed-in reader may add a note of their own: checked as they type, saved, drawn in quotes on the
     picture, and named in the link by its number. -->
<script lang="ts">
  import { shell } from '#lib/copy/shell';
  import { askSignIn, me, send } from '#lib/me.svelte';
  let { kind, id, label }: { kind: 'list' | 'narrative' | 'edition'; id: string | number; label: string } = $props();
  const MAX = 120;
  let copied = $state(false);
  let draft = $state('');
  // the saved note's number, and the note it holds
  let n = $state('');
  let saved = $state('');
  let error = $state('');
  let busy = $state(false);
  let timer: ReturnType<typeof setTimeout> | undefined;
  const img = $derived(`/api/cards/${kind}/${id}.png?size=wide${n ? `&n=${n}` : ''}`);
  const link = $derived(typeof location === 'undefined' ? '' : `${location.origin}/s/${kind}/${id}${n ? `?n=${n}` : ''}`);
  const clean = (t: string) => t.trim().replace(/\s+/g, ' ');
  const left = $derived(MAX - [...clean(draft)].length);
  const changed = $derived(clean(draft) !== saved);

  function typed() {
    clearTimeout(timer);
    const t = clean(draft);
    if (!t) { error = ''; return; }
    timer = setTimeout(async () => {
      try {
        const r = await fetch(`/api/me/notes/check?note=${encodeURIComponent(t)}`, { headers: { accept: 'application/json' } });
        if (r.ok) { error = ''; return; }
        const b = await r.json().catch(() => null);
        error = b?.error ?? shell.noteCheckFailed;
      } catch { error = shell.noteCheckFailed; }
    }, 350);
  }
  async function save() {
    busy = true;
    try { const b = await send('POST', '/api/me/notes', { kind, id: String(id), note: draft }); n = b.n; saved = b.note; error = ''; }
    catch (e) { error = (e as Error).message || shell.noteCheckFailed; }
    busy = false;
  }
  function remove() { n = ''; saved = ''; draft = ''; error = ''; }
  async function copy() {
    try { await navigator.clipboard.writeText(link); copied = true; setTimeout(() => (copied = false), 2500); } catch { copied = false; }
  }
</script>

<div class="share" aria-label={label}>
  <img src={img} alt="" width="600" height="315" loading="lazy" />
  {#if me.ready && me.wallet}
    <div class="note">
      <label for={`note-${kind}-${id}`}>{shell.noteLabel} <span>{shell.noteOptional}</span></label>
      <textarea id={`note-${kind}-${id}`} rows="2" bind:value={draft} oninput={typed} aria-describedby={`note-${kind}-${id}-h`} aria-invalid={error ? 'true' : undefined}></textarea>
      <p class="hint" id={`note-${kind}-${id}-h`}>
        {#if error}<span class="err" role="alert">{error}</span>
        {:else if saved && !changed}<span role="status">{shell.noteSaved}</span>
        {:else}{shell.noteHint} <span>{shell.noteLeft(Math.max(0, left))}</span>{/if}
      </p>
      <p class="nacts">
        <button class="btn quiet" type="button" disabled={busy || !clean(draft) || !!error || !changed || left < 0} onclick={save}>{shell.noteSave}</button>
        {#if saved}<button class="linkb" type="button" onclick={remove}>{shell.noteRemove}</button>{/if}
      </p>
    </div>
  {:else if me.ready}
    <p class="out">{shell.noteOut} <button class="linkb" type="button" onclick={() => askSignIn(shell.noteReason)}>{shell.noteOutGo}</button></p>
  {/if}
  <p>
    <button class="btn quiet" type="button" onclick={copy}>{copied ? shell.shareCopied : shell.shareCopy}</button>
    <a class="btn quiet" href={img} download={`${kind}-${id}.png`}>{shell.shareDownload}</a>
  </p>
  <span role="status" class="sr">{copied ? shell.shareCopied : ''}</span>
</div>

<style>
  .share { margin: 16px 0 0; max-width: 600px; }
  .share img { display: block; width: 100%; height: auto; border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); }
  .share p { display: flex; gap: 10px; flex-wrap: wrap; margin: 12px 0 0; }
  .note { margin: 14px 0 0; }
  .note label { display: block; font: 600 14px/20px var(--sans); margin-bottom: 6px; }
  .note label span { font-weight: 400; color: var(--soft); }
  .note textarea { width: 100%; box-sizing: border-box; padding: 8px 10px; font: 400 15px/22px var(--sans); color: var(--ink); background: var(--surface); border: 1px solid var(--border); border-radius: var(--r); resize: vertical; }
  .note textarea[aria-invalid="true"] { border-color: var(--accent); }
  .note .hint { display: block; margin: 6px 0 0; font: 400 13px/18px var(--sans); color: var(--soft); }
  .note .err { color: var(--accent-ink); }
  .note .nacts { align-items: center; margin-top: 8px; }
  .share .out { display: block; font: 400 14px/20px var(--sans); color: var(--soft); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
</style>
