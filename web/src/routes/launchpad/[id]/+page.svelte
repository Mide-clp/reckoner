<!-- One launchpad: how its tokens end. First read (clarity round A): a verdict, one card with the big number and its
     curve against all launchpads, then every launchpad in the shared table with this one marked. Prototype launchpad.js. -->
<script lang="ts">
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { meta as readMeta, weekPair, type Meta, type Pair } from '#lib/api';
  import { base, halfSpan, oneIn, pct, period } from '#lib/format';
  import { front, launchpad as W, launchpads as LW } from '#lib/copy/front';
  import { shell } from '#lib/copy/shell';
  import { firstReadAges, latest, rowAt, shareOf } from '#lib/week';
  import HeroChart from '#lib/components/HeroChart.svelte';
  import LaunchpadTable from '#lib/components/LaunchpadTable.svelte';
  import Help from '#lib/components/Help.svelte';

  let data = $state<{ m: Meta; p: Pair } | null>(null);
  let failed = $state(false);
  let bigEl = $state<HTMLElement | null>(null);
  function load() { failed = false; Promise.all([readMeta(), weekPair()]).then(([m, p]) => (data = { m, p })).catch(() => (failed = true)); }
  load();

  const id = $derived(page.params.id ?? '');
  const v = $derived.by(() => {
    if (!data) return null;
    const { m, p } = data, w = p.week, t = w.tables.find((x) => x.launchpad === id);
    if (!t) return { missing: true as const };
    const r = rowAt(t, '7d')!, a = rowAt(w.all, '7d');
    const ranked = w.tables.filter((x) => rowAt(x, '7d')?.survival != null).sort((x, y) => rowAt(x, '7d')!.survival! - rowAt(y, '7d')!.survival!);
    const rank = r?.survival == null ? null : ranked[0] === t ? 'fastest' : ranked.at(-1) === t ? 'longest' : a?.survival != null && r.survival < a.survival ? 'faster' : 'longer';
    const last = latest(t, firstReadAges(m));
    return { missing: false as const, m, p, w, t, r, last, label: period(w.cohort.from, w.cohort.to), ages: firstReadAges(m), how: W.how(rank as never), half: W.half(halfSpan(t.half_gone_by)), end: r?.survival == null && last ? W.endAt(last.row, last.age) : W.end(r) };
  });
</script>

<svelte:head><title>{v && !v.missing ? W.title(v.t.name) : 'Launchpad · Half-Life'}</title></svelte:head>

{#if failed}
  <section class="err"><h1>{shell.errorLine}</h1><p><button class="btn quiet" onclick={load}>{shell.tryAgain}</button></p></section>
{:else if v?.missing}
  <section class="err"><h1>{shell.notFound}</h1><p><a href="/launchpads">{LW.promise}</a></p></section>
{:else if !v}
  <section class="hero" aria-busy="true"><div><div class="sk sk-h"></div><div class="sk sk-h short"></div></div><div class="hero-card"><div class="sk sk-chart"></div></div></section>
{:else}
  <section class="hero" aria-labelledby="verdict">
    <div>
      <p class="eyebrow">
        <a href="/launchpads">{W.crumb}</a> ›
        <span class="padpick">
          <select aria-label={W.pickLabel} value={v.t.launchpad} onchange={(e) => goto(`/launchpad/${(e.currentTarget as HTMLSelectElement).value}${page.url.search}`, { reset: false })}>
            {#each v.w.tables as x (x.launchpad)}<option value={x.launchpad}>{x.name}</option>{/each}
          </select>
          <svg viewBox="0 0 12 12" aria-hidden="true"><path d="M3 4.5 6 7.5 9 4.5" /></svg>
        </span>
      </p>
      {#if v.p.partial}<p class="example-tag"><Help key="partial" label={front.partialTag(v.label)}>{front.partialTag(v.label)}</Help></p>{/if}
      <h1 id="verdict">{v.t.name} tokens{v.how}: {v.half}, <span>and {v.end}.</span></h1>
      <p class="hero-def">{@html front.def}</p>
    </div>
    <figure class="hero-card" aria-labelledby="hc-cap">
      <figcaption id="hc-cap">
        {#if v.last}
          <span class="hc-big" bind:this={bigEl}>{oneIn(v.last.row.survival) ?? pct(v.last.row.survival)}</span>
          <span class="hc-what">{front.stillAfter(v.last.age)} ({pct(v.last.row.survival)})<Help key={v.last.age === '7d' ? 'still-7d' : 'still-age'} label={front.stillAfter(v.last.age)} protect={bigEl} /></span>
        {:else}
          <span class="hc-big">{W.tooFew(v.r)}</span><span class="hc-what">{W.tooFewWhat(v.t.name, v.r)}</span>
        {/if}
      </figcaption>
      <HeroChart rows={v.t.rows} ages={v.ages} name={v.t.name} compare={v.w.all.rows} half={v.t.half_life} />
      <p class="hc-foot">{v.last ? base(shareOf(v.last.row), v.last.age, v.t.weighted) : `${v.t.n.toLocaleString('en-US')} tokens followed`} · born {v.label}{v.p.partial ? ', week still running' : ''} · {W.vsAll}</p>
    </figure>
  </section>

  <section class="sib" aria-labelledby="sib-h">
    <div class="sec-head"><h2 id="sib-h" class="small">{LW.listH(v.label)}<Help key="padtable-h" label={LW.listH(v.label)} /></h2></div>
    <LaunchpadTable week={v.w} prev={v.p.prev} label={v.label} current={v.t.launchpad} />
  </section>
{/if}
