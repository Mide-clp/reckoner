<!-- The credit beside a data set: who the numbers came from, in the source's own words. `of` names every source the
     data set draws on: "coingecko" for prices, coins and coin groups, "geckoterminal" for pools, trades and holders,
     "solana" for what is read from Solana itself. -->
<script lang="ts">
  import Attribution, { type AttributionWords } from '$platform/components/Attribution.svelte';
  import { APP } from '#lib/copy/app';

  type Source = 'coingecko' | 'geckoterminal' | 'solana';
  let { of, words = 'provided', logo = false, variant = 'compact', inline = false }:
    { of: Source[]; words?: AttributionWords; logo?: boolean; variant?: 'compact' | 'full'; inline?: boolean } = $props();
  const app = APP.toLowerCase();
</script>

<svelte:element this={inline ? 'span' : 'p'} class="credit" class:inline data-credit={of.join(' ')}>
  {#each of as s (s)}
    {#if s === 'solana'}<span class="sol" class:full={variant === 'full'}>From Solana</span>
    {:else}<Attribution source={s} {words} {logo} {variant} {app} />{/if}
  {/each}
</svelte:element>

<style>
  .credit { display: flex; flex-wrap: wrap; align-items: center; gap: 2px 14px; margin: 8px 0 0; font: 400 12px/16px var(--sans); color: var(--soft); }
  .credit.inline { display: inline-flex; margin: 0; }
  .credit:has(.full) { margin: 12px 0 16px; }
  .sol { display: inline-flex; align-items: center; min-height: 24px; white-space: nowrap; }
  .sol.full { min-height: 28px; padding: 0 12px; border: 1px solid var(--line, currentColor); border-radius: 999px; }
  .credit :global([data-component='Attribution']) { font: inherit; }
</style>
