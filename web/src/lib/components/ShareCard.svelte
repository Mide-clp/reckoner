<!-- Share one number as a picture: the share link, which shows the card when pasted
     into a post or chat, and the picture itself. Shown only where the card exists.
     The reader may add a note of their own: checked as they type, drawn in quotes on the picture, carried in the link. -->
<script lang="ts">
  import { shell } from '#lib/copy/shell';
  let { kind, id, label }: { kind: 'list' | 'narrative' | 'edition'; id: string | number; label: string } = $props();
  const MAX = 120;
  let copied = $state(false);
  let draft = $state('');
  // the note on the picture and in the link: the draft once it is checked
  let note = $state('');
  let error = $state('');
  let timer: ReturnType<typeof setTimeout> | undefined;
  const q = $derived(note ? `&note=${encodeURIComponent(note)}` : '');
  const img = $derived(`/api/cards/${kind}/${id}.png?size=wide${q}`);
  const link = $derived(typeof location === 'undefined' ? '' : `${location.origin}/s/${kind}/${id}${note ? `?note=${encodeURIComponent(note)}` : ''}`);
  const left = $derived(MAX - [...draft.trim()].length);

  function typed() {
    clearTimeout(timer);
    const t = draft.trim().replace(/\s+/g, ' ');
    if (!t) { note = ''; error = ''; return; }
    timer = setTimeout(async () => {
      try {
        const r = await fetch(`/api/cards/note?note=${encodeURIComponent(t)}`, { headers: { accept: 'application/json' } });
        if (r.ok) { note = t; error = ''; return; }
        const b = await r.json().catch(() => null);
        note = ''; error = b?.error ?? shell.noteCheckFailed;
      } catch { note = ''; error = shell.noteCheckFailed; }
    }, 350);
  }
  async function copy() {
    try { await navigator.clipboard.writeText(link); copied = true; setTimeout(() => (copied = false), 2500); } catch { copied = false; }
  }
</script>

<div class="share" aria-label={label}>
  <img src={img} alt="" width="600" height="315" loading="lazy" />
  <div class="note">
    <label for={`note-${kind}-${id}`}>{shell.noteLabel} <span>{shell.noteOptional}</span></label>
    <textarea id={`note-${kind}-${id}`} rows="2" bind:value={draft} oninput={typed} aria-describedby={`note-${kind}-${id}-h`} aria-invalid={error ? 'true' : undefined}></textarea>
    <p class="hint" id={`note-${kind}-${id}-h`}>{#if error}<span class="err" role="alert">{error}</span>{:else}{shell.noteHint} <span class:over={left < 0}>{shell.noteLeft(Math.max(0, left))}</span>{/if}</p>
  </div>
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
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
</style>
