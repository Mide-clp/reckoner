<!-- A help mark (platform InfoTip) for a heading, column, axis, badge or figure. The words come from the copy file
     (#lib/copy/help.ts) through setHelp; a key with no words shows no mark. With children, the words themselves are
     the trigger, dotted (badges). -->
<script lang="ts">
  import type { Snippet } from 'svelte';
  import InfoTip from '$platform/components/tips/InfoTip.svelte';

  let { key, label, side = 'top', children }: { key: string; label: string; side?: 'top' | 'bottom'; children?: Snippet } = $props();
</script>

<InfoTip helpKey={key} {label} {side} {children} />
