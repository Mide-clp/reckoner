<script lang="ts">
  import '#lib/styles/hl.css';
  import '#lib/styles/app.css';
  import { page } from '$app/state';
  import { afterNavigate } from '$app/navigation';
  import { setHelp } from '$platform/context/help.svelte';
  import { help } from '#lib/copy/help';
  import { shell } from '#lib/copy/shell';
  import { meta as readMeta, type Meta } from '#lib/api';
  import { longDate, date, time } from '#lib/format';
  import Help from '#lib/components/Help.svelte';

  let { children } = $props();
  let meta = $state<Meta | null>(null);
  let navOpen = $state(false);
  let theme = $state<'paper' | 'night'>(typeof document !== 'undefined' && document.documentElement.dataset.theme === 'night' ? 'night' : 'paper');

  $effect(() => {
    readMeta().then((m) => (meta = m)).catch(() => (meta = null));
  });
  // help words: the copy file, plus the one sentence that needs the date the figures were saved
  $effect(() => {
    const entries = { ...help };
    if (meta) entries['figures-from'] = { text: shell.figuresFromHelp(longDate(meta.recorded_on ?? meta.as_of)) };
    setHelp(entries, { markLabel: (l) => `About ${l}` });
  });

  const NAV = [
    // PLAN-v3 navigation: Lists, Launchpads, Narratives, Editions, Method; only built pages are shown
    { href: '/launchpads', label: 'Launchpads', match: (p: string) => p.startsWith('/launchpad') },
    { href: '/editions', label: 'Editions', match: (p: string) => p.startsWith('/editions') },
  ];

  function setTheme(t: 'paper' | 'night') {
    theme = t;
    document.documentElement.dataset.theme = t;
    try { localStorage.setItem('halflife.theme', t); } catch { /* private mode */ }
  }
  afterNavigate(() => (navOpen = false));
  let menuBtn = $state<HTMLButtonElement | null>(null);
  function onkey(e: KeyboardEvent) { if (e.key === 'Escape' && navOpen) { navOpen = false; menuBtn?.focus(); } }
  function onclick(e: MouseEvent) { if (navOpen && !(e.target as Element).closest('.np')) navOpen = false; }

  // the badge: how old the figures are, in one fact (product review 1, finding 12)
  const badge = $derived(
    !meta ? null
      : meta.mode === 'replay' ? (meta.data_kind === 'synthetic' ? { word: shell.example, key: 'example' } : { word: shell.figuresFrom(date(meta.recorded_on ?? meta.as_of)), key: 'figures-from' })
      : meta.paused ? { word: shell.paused, key: 'paused' }
      : { word: shell.live, key: 'live' },
  );
</script>

<svelte:window onkeydown={onkey} onclick={onclick} />

<header class="np" class:navopen={navOpen}>
  <div class="wrap">
    <a class="mark" href="/launchpads" aria-label="Half-Life, Launchpads">
      <svg width="24" height="24" viewBox="0 0 24 24" aria-hidden="true"><rect width="24" height="24" rx="7" fill="var(--ink)" /><path d="M5 6.5H9.5V11H13V15H16.5V17.5H19" fill="none" stroke="var(--bg)" stroke-width="2" stroke-linejoin="round" /><circle cx="19" cy="17.5" r="1.6" fill="var(--accent)" /></svg>Half-Life
    </a>
    <nav aria-label="Pages">
      {#each NAV as n (n.href)}
        <a href={n.href} aria-current={n.match(page.url.pathname) ? 'page' : undefined}>{n.label}</a>
      {/each}
      {#if badge}<span class="state state-m"><i></i>{badge.word}</span>{/if}
    </nav>
    {#if badge}
      <span class="state" class:live={badge.key === 'live'}><i></i><Help key={badge.key} label={badge.word}>{badge.word}</Help></span>
    {/if}
    <div class="theme">
      <button type="button" data-t="night" aria-label={shell.dark} onclick={() => setTheme('night')}>
        <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M13 9.5A5.5 5.5 0 0 1 6.5 3 5.5 5.5 0 1 0 13 9.5z" /></svg>
      </button>
      <button type="button" data-t="paper" aria-label={shell.light} onclick={() => setTheme('paper')}>
        <svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="3" /><path d="M8 1v2M8 13v2M1 8h2M13 8h2" /></svg>
      </button>
    </div>
    <button type="button" class="contents" bind:this={menuBtn} aria-expanded={navOpen} onclick={(e) => { e.stopPropagation(); navOpen = !navOpen; }}>{navOpen ? shell.close : shell.menu}</button>
  </div>
</header>
{#if meta?.paused}
  <div class="banner" role="status"><div class="wrap"><span><b>{shell.pausedLine}</b> {meta.paused_at ? shell.pausedAt(time(meta.paused_at)) : ''}</span></div></div>
{/if}

<main class="wrap">
  {@render children()}
  <footer class="colophon">
    <span>
      {#if meta}<a href={meta.attribution_url} rel="noopener"><b>{meta.attribution}</b></a>. {shell.asRead(time(meta.read_at))}{:else}<b>Data by CoinGecko API</b>{/if}
    </span>
    {#if meta?.last_edition}
      <span><a href={`/editions/${meta.last_edition.id}`}>{shell.latestEdition(date(meta.last_edition.week_of))}</a></span>
    {/if}
  </footer>
</main>
