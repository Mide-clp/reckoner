<!-- Launchpads: the comparison the navigation item opens (product review 1, finding 6). One verdict, then the shared
     launchpad table full width. Prototype launchpads.html and launchpads.js. -->
<script lang="ts">
  import { weekPair, type Pair } from '#lib/api';
  import { oneIn, pct, period } from '#lib/format';
  import { launchpads as W, front } from '#lib/copy/front';
  import { shell } from '#lib/copy/shell';
  import { rowAt } from '#lib/week';
  import LaunchpadTable from '#lib/components/LaunchpadTable.svelte';
  import Help from '#lib/components/Help.svelte';

  let p = $state<Pair | null>(null);
  let failed = $state(false);
  function load() { failed = false; weekPair().then((x) => (p = x)).catch(() => (failed = true)); }
  load();

  const v = $derived.by(() => {
    if (!p) return null;
    const label = period(p.week.cohort.from, p.week.cohort.to);
    const best = p.week.tables.map((t) => ({ t, v: rowAt(t, '7d')?.survival ?? null })).filter((x) => x.v != null).sort((a, b) => b.v! - a.v!)[0];
    return { label, best };
  });
</script>

<svelte:head><title>Launchpads: which keeps its tokens longest · Half-Life</title></svelte:head>

{#if failed}
  <section class="err"><h1>{shell.errorLine}</h1><p><button class="btn quiet" onclick={load}>{shell.tryAgain}</button></p></section>
{:else if !p || !v}
  <section class="hb solo" aria-busy="true"><p class="promise">{W.promise}</p><div class="sk sk-h"></div><div class="sk sk-h short"></div></section>
{:else}
  <section class="hb solo" aria-labelledby="verdict">
    <p class="promise">{W.promise}</p>
    {#if p.partial}<p class="tag"><Help key="partial" label={front.partialTag(v.label)}>{front.partialTag(v.label)}</Help></p>{/if}
    <h1 id="verdict">{#if v.best}{v.best.t.name} tokens last longest this week: <span>{(oneIn(v.best.v) ?? pct(v.best.v)) + ' still trades a week later.'}</span>{:else}{W.verdictNone}{/if}</h1>
    <p class="def">{@html W.def(v.label)}</p>
  </section>
  <section class="list" aria-labelledby="list-h">
    <div class="sec-head"><h2 id="list-h" class="small">{W.listH(v.label)}<Help key="padtable-h" label={W.listH(v.label)} /></h2><span class="meta">{W.listMeta}</span></div>
    <LaunchpadTable week={p.week} prev={p.prev} label={v.label} />
    <p class="links"><a href="/">{W.back}</a></p>
  </section>
{/if}
