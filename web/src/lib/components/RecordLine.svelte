<!-- The record line (HANDOFF redraw 4, 5 Dec 00:53): a 7 px filled square, drawn not coloured, then one sentence. Matches
     the platform's RecordingSince mark; the sentence is the page's own. Never animated. -->
<script lang="ts">
  let { text }: { text: string } = $props();
</script>

<p class="rsince"><span class="mark" aria-hidden="true"></span><span>{text}</span></p>

<style>
  .rsince { display: flex; align-items: baseline; gap: 8px; margin: 12px 0 0; font: 400 14px/20px var(--sans); color: var(--soft); max-width: 46em; }
  .mark { flex: none; width: 7px; height: 7px; background: var(--ink); align-self: center; }
</style>
