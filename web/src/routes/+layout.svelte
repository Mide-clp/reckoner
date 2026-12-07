<script lang="ts">
  import Credit from '#lib/components/Credit.svelte';
  import { APP } from '#lib/copy/app';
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
  import SignIn from '#lib/components/SignIn.svelte';

  let { children } = $props();
  let meta = $state<Meta | null>(null);
  let navOpen = $state(false);
  let theme = $state<'paper' | 'night'>(typeof document !== 'undefined' && document.documentElement.dataset.theme === 'night' ? 'night' : 'paper');

  $effect(() => {
    readMeta().then((m) => (meta = m)).catch(() => (meta = null));
  });
  // help words: the copy file
  setHelp({ ...help }, { markLabel: (l) => `About ${l}` });

  const NAV = [
    // navigation: Lists, Launchpads, Narratives, Editions, Method; only built pages are shown
    { href: '/', label: 'Lists', match: (p: string) => p === '/' || p.startsWith('/list') },
    { href: '/launchpads', label: 'Launchpads', match: (p: string) => p.startsWith('/launchpad') },
    { href: '/narratives', label: 'Narratives', match: (p: string) => p.startsWith('/narratives') },
    { href: '/editions', label: 'Editions', match: (p: string) => p.startsWith('/editions') },
    { href: '/method', label: 'How it works', match: (p: string) => p.startsWith('/method') },
    { href: '/guide', label: `A tour of ${APP}`, match: (p: string) => p.startsWith('/guide') },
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

  // the numbers are late when the tables have not changed for 90 minutes (they are counted every 30); the reader sees
  // the time, never the cause
  const late = (at: string | null | undefined) => !!at && Date.now() - new Date(at).getTime() > 90 * 60 * 1000;
  const clock = (at: string) => new Date(at).toISOString().slice(11, 16);
  // the badge: how old the figures are, in one fact
  const badge = $derived(
    !meta ? null
      : meta.paused ? { word: shell.paused, key: 'paused' }
      : { word: shell.updated(time(meta.read_at)), key: 'live' },
  );
</script>

<svelte:window onkeydown={onkey} onclick={onclick} />

<header class="np" class:navopen={navOpen}>
  <div class="wrap">
    <a class="mark" href="/" aria-label="{APP}, Lists">
      <!-- the mark: a dotted upright rule, the day something was listed, launched or called, and a line crossing it into what happened next, ending in the ember dot -->
      <svg width="24" height="24" viewBox="0 0 24 24" aria-hidden="true"><rect width="24" height="24" rx="7" fill="var(--ink)" /><path d="M8.5 5V19" stroke="var(--bg)" stroke-width="1.6" stroke-linecap="round" stroke-dasharray="0.1 3.4" /><path d="M4 12.5H8.5L11.5 9L14.5 14.5L16.5 12.5" fill="none" stroke="var(--bg)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /><circle cx="18" cy="12.5" r="1.9" fill="var(--accent)" /></svg>{APP}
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
    <SignIn />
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
{#if meta && !meta.paused && late(meta.read_at)}
  <div class="wrap"><p class="erratum" role="alert"><b>{shell.lateH(clock(meta.read_at))}</b>{shell.lateLine}</p></div>
{/if}
{#if meta?.paused}
  <div class="banner" role="status"><div class="wrap"><span><b>{shell.pausedLine}</b> {meta.paused_at ? shell.pausedAt(time(meta.paused_at)) : ''}</span></div></div>
{/if}

<main class="wrap">
  {@render children()}
  <footer class="colophon">
    <span>
      <!-- How it works credits every source in full where it names them; no second credit at its foot -->
      {#if page.url.pathname !== '/method'}<Credit inline of={['coingecko', 'geckoterminal']} />{/if}{#if meta}<span style="margin-left: 14px">{shell.asRead(time(meta.read_at))}</span>{/if}
    </span>
    {#if meta?.last_edition}
      <span><a href={`/editions/${meta.last_edition.day}`}>{shell.latestEdition(date(meta.last_edition.day))}</a></span>
    {/if}
  </footer>
</main>
