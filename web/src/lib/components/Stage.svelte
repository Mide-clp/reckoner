<!-- A narrative's stage: a glyph plus a word, so it reads without colour; ember only for fading and ended (HANDOFF redraw 6). -->
<script lang="ts">
  import { STAGE } from '#lib/copy/narratives';
  let { stage }: { stage: string } = $props();
  const PATH: Record<string, string[]> = {
    emerging: ['M2 12.5H9V8.5H14'],
    building: ['M2 13H6V9H10V5H14'],
    fading: ['M2 5H6V9H10V13H14'],
    ended: ['M2 8H12', 'M13.5 4.5v7'],
  };
</script>

<span class="stg {stage}"><svg viewBox="0 0 16 16" aria-hidden="true">{#each PATH[stage] ?? [] as d (d)}<path {d} />{/each}</svg>{STAGE[stage] ?? stage}</span>
