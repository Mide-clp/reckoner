<!-- A help mark (platform InfoTip) for a heading, column, axis, badge or figure. The words come from the copy file
     (#lib/copy/help.ts) through setHelp; a key with no words shows no mark. With children, the words themselves are
     the trigger, dotted (badges). tabbable false keeps a table header's mark out of the tab order (HANDOFF, design
     review findings 2 and 3); protect is the figure the bubble must never cover. -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import InfoTip from '$platform/components/tips/InfoTip.svelte';

  let { key, label, side = 'top', tabbable = true, protect = null, children }: {
    key: string; label: string; side?: 'top' | 'bottom' | 'left' | 'right'; tabbable?: boolean; protect?: HTMLElement | null; children?: Snippet;
  } = $props();
</script>

<InfoTip helpKey={key} {label} {side} {tabbable} {protect} {children} />
