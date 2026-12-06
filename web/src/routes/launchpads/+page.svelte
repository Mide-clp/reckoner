<!-- Launchpads. First read: promise, verdict in the shared grammar ("New
     tokens launched … A week later, 1 in N still trades."), one card with one big number and a small chart, one action.
     Then Pick a launchpad: the launchpad table. Prototype launchpads.html and front.js; STAGES 1. -->
<script lang="ts">
  import Credit from '#lib/components/Credit.svelte';
  import PadCompare from '#lib/components/PadCompare.svelte';
  import { padList, type PadList } from '#lib/api';
  import { meta as readMeta, weekPair, type Meta, type Pair } from '#lib/api';
  import { joined, longDate, oneIn, pct, period, base, time } from '#lib/format';
  const clock = (at: string) => new Date(at).toISOString().slice(11, 16);
  import { APP } from '#lib/copy/app';
  import { front, goneWithinHour, promise, verdict } from '#lib/copy/front';
  import { shell } from '#lib/copy/shell';
  import { firstReadAges, latest, rowAt, sevenDayDue, shareOf } from '#lib/week';
  import HeroChart from '#lib/components/HeroChart.svelte';
  import Help from '#lib/components/Help.svelte';

  let data = $state<{ m: Meta; p: Pair } | null>(null);
  let failed = $state(false);
  let bigEl = $state<HTMLElement | null>(null);
  function load() {
    failed = false;
    Promise.all([readMeta(), weekPair()]).then(([m, p]) => (data = { m, p })).catch(() => (failed = true));
  }
  load();
  let pads = $state<PadList | null>(null);
  padList().then((x) => (pads = x)).catch(() => {});

  const v = $derived.by(() => {
    if (!data) return null;
    const { m, p } = data, w = p.week, all = w.all, ages = firstReadAges(m);
    const last = latest(all, ages);
    const r1 = rowAt(all, '1h');
    const label = period(w.cohort.from, w.cohort.to);
    // the big number: the headline when the week has its 7 day figure, else the oldest age that has one
    const big = last && last.age === '7d' && w.headline ? { age: '7d', share: w.headline.share, weighted: w.headline.weighted } : last ? { age: last.age, share: shareOf(last.row), weighted: all.weighted } : null;
    const s1 = goneWithinHour(r1);
    const s2 = last ? verdict.later(last.row, last.age) : '';
    const due = last?.age !== '7d' ? longDate(sevenDayDue(w.cohort.from, m)) : null;
    return { m, p, w, all, ages, label, big, s1, s2, due, launched: verdict.launched(period(w.cohort.from, w.cohort.to, true), p.partial ? w.cohort.first : null) };
  });
</script>

<svelte:head><title>Launchpads · {APP}</title></svelte:head>

{#if failed}
  <section class="err"><h1>{shell.errorLine}</h1><p><button class="btn quiet" onclick={load}>{shell.tryAgain}</button></p></section>
{:else if !v}
  <section class="hero" aria-busy="true" aria-label={shell.loading}>
    <div><p class="promise">{promise}</p><div class="sk sk-h"></div><div class="sk sk-h short"></div></div>
    <div class="hero-card"><div class="sk sk-chart"></div></div>
  </section>
{:else}
  <section class="hero" aria-labelledby="verdict">
    <div>
      <p class="promise">{promise}</p>
      {#if v.p.partial}<p class="example-tag"><Help key="partial" label={front.partialTag}>{front.partialTag}</Help></p>{/if}
      {#if v.s2}
        <h1 id="verdict">{v.s2} <span>{v.launched}</span></h1>
      {:else}
        <h1 id="verdict">{front.noneYet} <span>{v.m.first_figure?.['1h'] ? front.firstDue(longDate(v.m.first_figure['1h'])) : ''}</span></h1>
      {/if}
      <p class="hero-def">{v.s1 ? v.s1 + ' ' : ''}{@html front.def}{v.m.every_launch_from ? ' ' + verdict.every(v.m.every_launch_from) : ''}</p>
      {#if v.due}<p class="based">{front.sevenDue(v.due)}</p>{/if}
      <p class="hero-acts"><a class="btn accent" href="#pick">{front.pickAction}</a></p>
    </div>
    {#if v.big}
      <figure class="hero-card">
        <figcaption>
          <span class="hc-big" bind:this={bigEl}>{oneIn(v.big.share.value) ?? pct(v.big.share.value)}</span>
          <span class="hc-what">{front.stillAfter(v.big.age)} ({pct(v.big.share.value)})<Help key={v.big.age === '7d' ? 'still-7d' : 'still-age'} label={front.stillAfter(v.big.age)} protect={bigEl} /></span>
        </figcaption>
        <HeroChart rows={v.all.rows} ages={v.ages} name="new Solana" half={v.all.half_life} />
        <p class="hc-foot" title={joined(v.big.share, v.big.age, v.big.weighted)}>{front.foot(base(v.big.share, v.big.age, v.big.weighted))}<Help key="cohort" label="launched" side="bottom" /></p>
      </figure>
    {:else if v.m.first_figure?.['1h']}
      <figure class="hero-card">
        <figcaption><span class="hc-big">{clock(v.m.first_figure['1h'])}</span><span class="hc-what">{front.firstCard(longDate(v.m.first_figure['1h']))}</span></figcaption>
      </figure>
    {/if}
    <Credit of={['geckoterminal']} />
  </section>

  <section class="pick" id="pick" aria-labelledby="pick-h">
    <div class="pick-head"><h2 id="pick-h">{front.pickH}<Help key="pick" label={front.pickH} /></h2><p>{front.pickLine}</p></div>
    {#if v.big}
      {#if pads}<PadCompare data={pads} />{:else}<div class="sk sk-chart"></div>{/if}
    {:else}
      <p class="def">{front.noTable(v.m.first_figure?.['1h'] ? time(v.m.first_figure['1h']) : '')}</p>
    {/if}
  </section>
{/if}
