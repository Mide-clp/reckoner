<!-- Share one number as a picture (PLAN-v3.1 Thu 10, HANDOFF redraw 11): the share link, which shows the card when pasted
     into a post or chat, and the picture itself. Shown only where the card exists. -->
<script lang="ts">
  import { shell } from '#lib/copy/shell';
  let { kind, id, label }: { kind: 'list' | 'narrative'; id: string | number; label: string } = $props();
  let copied = $state(false);
  const link = $derived(typeof location === 'undefined' ? '' : `${location.origin}/s/${kind}/${id}`);
  async function copy() {
    try { await navigator.clipboard.writeText(link); copied = true; setTimeout(() => (copied = false), 2500); } catch { copied = false; }
  }
</script>

<div class="share" aria-label={label}>
  <img src={`/api/cards/${kind}/${id}.png?size=wide`} alt="" width="600" height="315" loading="lazy" />
  <p>
    <button class="btn quiet" type="button" onclick={copy}>{copied ? shell.shareCopied : shell.shareCopy}</button>
    <a class="btn quiet" href={`/api/cards/${kind}/${id}.png?size=wide`} download={`${kind}-${id}.png`}>{shell.shareDownload}</a>
  </p>
  <span role="status" class="sr">{copied ? shell.shareCopied : ''}</span>
</div>

<style>
  .share { margin: 16px 0 0; max-width: 600px; }
  .share img { display: block; width: 100%; height: auto; border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); }
  .share p { display: flex; gap: 10px; flex-wrap: wrap; margin: 12px 0 0; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
</style>
