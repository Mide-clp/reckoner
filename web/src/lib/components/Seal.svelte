<!-- The seal: an edition's fingerprint drawn as n by n squares, one hex character each, in 16 densities of ink
     (prototype editions.js). Hollow when the edition was never sealed on Solana. Decorative: the fingerprint is printed
     beside it in words. -->
<script lang="ts">
  let { hex, n = 4, cell = 16, hollow = false }: { hex: string; n?: number; cell?: number; hollow?: boolean } = $props();
  const size = $derived(n * cell + 12);
  const cells = $derived(Array.from({ length: n * n }, (_, i) => ({ i, v: parseInt(hex[i] ?? '0', 16), x: 6 + (i % n) * cell, y: 6 + Math.floor(i / n) * cell })));
</script>

<svg class="seal bigseal" width={size} height={size} viewBox="0 0 {size} {size}" aria-hidden="true">
  <rect x="3.5" y="3.5" width={n * cell + 4} height={n * cell + 4} class={hollow ? 'fn sf' : 'si1'} stroke-dasharray={hollow ? '3 2' : undefined} />
  {#each cells as c (c.i)}
    {#if hollow}<rect x={c.x + 0.5} y={c.y + 0.5} width={cell - 2} height={cell - 2} class="sh" />
    {:else}<rect x={c.x} y={c.y} width={cell - 1} height={cell - 1} class="fi" fill-opacity={((c.v + 1) / 16).toFixed(3)} />{/if}
  {/each}
</svg>
