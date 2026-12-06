<!-- NotFound: no page at this address. With `what`, the form for a list, narrative, launchpad, edition or wallet
     that was not found: one sentence and one button. Otherwise the three features as rows. The address stays in
     the bar, and is shown, so the reader can correct it. -->
<script lang="ts">
  import { page } from '$app/state';
  import { shell } from '#lib/copy/shell';
  import { APP } from '#lib/copy/app';

  let { what = null }: { what?: 'list' | 'narrative' | 'launchpad' | 'edition' | 'wallet' | null } = $props();
  const N = shell.nf;
  const T = $derived(what ? N.what[what] : null);
</script>

<svelte:head><title>{N.title} · {APP}</title></svelte:head>

<section class="nf">
  <span class="lab">{N.label}</span>
  {#if T}
    <h1>{T[0]} <span>{T[1]}</span></h1>
  {:else}
    <h1>{N.head} <span>{N.sub}</span></h1>
  {/if}
  <p class="addr">{decodeURIComponent(page.url.pathname)}</p>
  {#if T}
    <p class="acts"><a class="btn accent" href={T[2]}>{T[3]}</a></p>
  {:else}
    <ul>
      {#each N.features as f (f[0])}
        <li><a href={f[0]}><b>{f[1]}</b><span>{f[2]}</span><i aria-hidden="true">›</i></a></li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .nf { max-width: 44em; padding: 40px 0 24px; }
  .nf h1 { font: 500 34px/42px var(--serif); letter-spacing: -0.02em; margin: 6px 0 10px; text-wrap: balance; }
  .nf h1 span { color: var(--soft); }
  .nf .addr { font: 400 13px/20px var(--mono); color: var(--soft); overflow-wrap: anywhere; margin: 0 0 22px; }
  .nf ul { list-style: none; margin: 0; padding: 0; border-top: 1px solid var(--border); }
  .nf li a { display: grid; grid-template-columns: 9em 1fr auto; gap: 4px 16px; padding: 14px 0; border-bottom: 1px solid var(--border); text-decoration: none; color: inherit; font: 400 15px/22px var(--sans); }
  .nf li a b { font-weight: 600; }
  .nf li a span { color: var(--soft); }
  .nf li a i { font-style: normal; }
  .nf li a:hover b { text-decoration: underline; }
  @media (max-width: 1023px) {
    .nf h1 { font-size: 26px; line-height: 33px; }
    .nf li a { grid-template-columns: 1fr auto; }
    .nf li a span { grid-column: 1; }
  }
</style>
