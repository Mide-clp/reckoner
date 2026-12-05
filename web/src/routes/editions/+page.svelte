<!-- Weekly editions: the shelf. First read (clarity round B): a verdict for the latest week, its card drawn as its seal,
     one action. Then every edition in one table. Prototype editions.html and editions.js; STAGES 7. -->
<script lang="ts">
  import { editions as readEditions, meta as readMeta, type Edition } from '#lib/api';
  import { date, dayDate, joined, oneIn, pct, period, time } from '#lib/format';
  import { APP } from '#lib/copy/app';
  import { editions as W } from '#lib/copy/editions';
  import { shell } from '#lib/copy/shell';
  import Seal from '#lib/components/Seal.svelte';
  import Help from '#lib/components/Help.svelte';

  let list = $state<Edition[] | null>(null);
  let failed = $state(false);
  function load() { failed = false; readEditions().then((x) => (list = [...x.editions].sort((a, b) => b.id - a.id))).catch(() => (failed = true)); }
  load();

  const sealed = (e: Edition) => e.memo_status === 'confirmed';
  const short = (e: Edition) => `Week of ${date(e.week_of)}`;
  const born = (e: Edition) => e.week_to ? period(e.week_of, e.week_to) : period(e.week_of, new Date(new Date(e.week_of + 'T00:00:00Z').getTime() + 6 * 864e5).toISOString().slice(0, 10));
  // the first freeze, when there is none yet: a week is frozen the second Monday after it starts, at 00:30 UTC
  // (core editions.AsOfFor), so the first is two Mondays after the week the first token followed was born in
  let first = $state<string | null>(null);
  readMeta().then((m) => (first = m.first_figure?.['1h'] ?? null)).catch(() => {});
  function firstFreeze(): string {
    const DAY = 864e5, t = first ? new Date(first).getTime() - 3600e3 : Date.now();
    const d = new Date(t), monday = Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate()) - ((d.getUTCDay() + 6) % 7) * DAY;
    let f = monday + 14 * DAY;
    while (f + 30 * 60e3 < Date.now()) f += 7 * DAY;
    return dayDate(new Date(f).toISOString());
  }
  const top = $derived(list?.[0] ?? null);
  const nSealed = $derived(list?.filter(sealed).length ?? 0);
</script>

<svelte:head><title>Weekly editions · {APP}</title></svelte:head>

{#snippet glyph(ok: boolean)}
  {#if ok}<span class="gl"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M8 1.8 13.2 4v4c0 3-2.2 5.3-5.2 6.2C5 13.3 2.8 11 2.8 8V4z" /><path d="m5.6 8.1 1.7 1.7 3.2-3.4" /></svg><span>{W.sealed}</span></span>
  {:else}<span class="gl no"><svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="5.6" /><path d="M5.8 8h4.4" /></svg><span>{W.notSealed}</span></span>{/if}
{/snippet}

{#if failed}
  <section class="err"><h1>{shell.errorLine}</h1><p><button class="btn quiet" onclick={load}>{shell.tryAgain}</button></p></section>
{:else if !list}
  <section class="hb" aria-busy="true"><div><p class="promise">{W.promise}</p><div class="sk sk-h"></div><div class="sk sk-h short"></div></div><div class="hcard"><div class="sk sk-card"></div></div></section>
{:else if !top}
  <section class="hb solo" aria-labelledby="verdict">
    <p class="promise">{W.promise}</p>
    <h1 id="verdict">{W.empty(firstFreeze())}</h1>
    <p class="def">{@html W.def}</p>
    <p class="def">{W.emptyMore}</p>
    <p class="acts"><a class="btn accent" href="/launchpads">{W.seeWeek}</a></p>
  </section>
{:else}
  {@const h = top.headline}
  {@const o = h ? oneIn(h.share.value) : null}
  <section class="hb" aria-labelledby="verdict">
    <div>
      <p class="promise">{W.promise}</p>
      <h1 id="verdict">{top.week_to ? W.verdictRange(top.label) : h?.share.value != null ? W.verdict(short(top), o, pct(h.share.value)) : W.verdictFew(short(top))}</h1>
      <p class="def">{@html W.def} {W.sealedCount(nSealed, list.length)}</p>
      <p class="acts"><a class="btn accent" href={`/editions/${top.id}`}>{W.open}</a></p>
    </div>
    <figure class="hcard latest" aria-label={`${W.latest}, No. ${top.id}`}>
      <figcaption class="top"><span class="big">No. {top.id}</span><span class="what">{W.latest}<Help key="editions-list" label={W.latest} /></span>{@render glyph(sealed(top))}</figcaption>
      <div class="lrow">
        <Seal hex={top.dataset_sha256} hollow={!sealed(top)} />
        <dl>
          <dt>{W.born}</dt><dd>{born(top)}</dd>
          <dt>{W.frozen}</dt><dd>{time(top.frozen_at)}</dd>
          {#if h && h.share.value != null}<dt>{W.still}</dt><dd>{joined(h.share, '7d', h.weighted)}</dd>{/if}
        </dl>
      </div>
      <p class="cfoot">{sealed(top) && top.memo_block_time ? W.cfootSealed(date(top.memo_block_time)) : W.cfootNot} <a href={`/editions/${top.id}`}>{sealed(top) ? W.verifyIt : W.seeIt}</a></p>
    </figure>
  </section>

  <section class="sec" aria-labelledby="list-h">
    <div class="sec-head"><h2 id="list-h" class="small">{W.listH}<Help key="editions-list" label={W.listH} /></h2></div>
    <div class="scrollx">
      <table class="t eds">
        <thead><tr>
          <th scope="col">{W.cols.no}<Help key="col-ed-no" label={W.cols.no} tabbable={false} /></th>
          <th scope="col">{W.cols.born}<Help key="cohort-edition" label={W.cols.born} tabbable={false} /></th>
          <th scope="col" class="r">{W.cols.still}<Help key="col-ed-still" label={W.cols.still} tabbable={false} /></th>
          <th scope="col">{W.cols.frozen}<Help key="col-frozen" label={W.cols.frozen} tabbable={false} /></th>
          <th scope="col">{W.cols.sealed}<Help key="sealed" label={W.cols.sealed} tabbable={false} /></th>
        </tr></thead>
        <tbody>
          {#each list as e (e.id)}
            <tr>
              <td><a href={`/editions/${e.id}`}>No. {e.id}</a></td>
              <td data-label={W.cols.born}>{born(e)}</td>
              <td class="r" data-label={W.cols.still}><span>{#if e.week_to}<small>{W.rangeCell}</small>{:else if e.headline?.share.value != null}<b>{pct(e.headline.share.value)}</b><br /><small>{W.basedOn(e.headline.share.n)}</small>{:else}<small>{W.tooFew}</small>{/if}</span></td>
              <td data-label={W.cols.frozen}>{time(e.frozen_at)}</td>
              <td data-label={W.cols.sealed}>{@render glyph(sealed(e))}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>
{/if}
