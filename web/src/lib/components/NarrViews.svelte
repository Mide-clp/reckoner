<!-- The switch between the two Narratives views (HANDOFF 5 Dec 01:54): plain links, so it never reloads and the address says which. -->
<script lang="ts">
  import { narratives as T } from '#lib/copy/narratives';
  let { solana }: { solana: boolean } = $props();
</script>

<nav class="views" aria-label={T.views.label}>
  <a href="/narratives" aria-current={solana ? undefined : 'page'} data-sveltekit-noscroll>{T.views.all}<span class="v-desk">{T.views.allLong}</span></a>
  <a href="/narratives?view=solana" aria-current={solana ? 'page' : undefined} data-sveltekit-noscroll>{T.views.sol}<span class="v-desk">{T.views.solLong}</span></a>
</nav>

<style>
  .views { display: flex; flex-wrap: wrap; gap: 4px; margin: 4px 0 18px; padding: 3px; border-radius: 10px; background: var(--surface-2); box-shadow: inset 0 0 0 1px var(--border); width: fit-content; max-width: 100%; }
  .views a { font: 500 14px/20px var(--sans); color: var(--soft); text-decoration: none; padding: 6px 12px; border-radius: 8px; }
  .views a[aria-current] { background: var(--surface); color: var(--ink); box-shadow: var(--sh-card), 0 0 0 1px var(--border); }
  @media (max-width: 760px) { .views .v-desk { display: none; } }
</style>
