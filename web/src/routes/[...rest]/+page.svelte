<!-- Any other address. A screen not in this build is not shown: its address goes to the home page, Lists (product review 1, rows
     1 to 3), and the old singular addresses go to their lists. Anything else is a plain not-found page. -->
<script lang="ts">
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { shell } from '#lib/copy/shell';
  import { APP } from '#lib/copy/app';

  const UNBUILT = ['method', 'guide', 'you', 'embed', 'narratives', 'buyers', 'collect', 'operator', 'pool', 'figure'];
  const MOVED: Record<string, string> = { launchpad: '/launchpads', edition: '/editions' };
  const first = $derived(page.url.pathname.split('/').filter(Boolean)[0]?.replace(/\.html$/, '') ?? '');
  const to = $derived(MOVED[first] ?? (UNBUILT.includes(first) || first === 'index' ? '/' : null));
  $effect(() => { if (to) goto(to, { replace: true }); });
</script>

<svelte:head><title>{APP}</title></svelte:head>

{#if !to}
  <section class="err"><h1>{shell.notFound}</h1><p><a href="/">{shell.backHome}</a></p></section>
{/if}
