<!-- Daily editions: the shelf. The latest day's verdict with its card drawn as its seal, one action, then every edition
     in one table, newest first. -->
<script lang="ts">
  import Credit from '#lib/components/Credit.svelte';
  import { page } from '$app/state';
  import { askSignIn, me } from '#lib/me.svelte';
  import { following as F } from '#lib/copy/shell';
  import { editions as readEditions, type EditionItem } from '#lib/api';
  import { chgSay, date, longDate, n, pct, time } from '#lib/format';
  import { APP } from '#lib/copy/app';
  import { editions as W } from '#lib/copy/editions';
  import { shell } from '#lib/copy/shell';
  import Seal from '#lib/components/Seal.svelte';
  import Help from '#lib/components/Help.svelte';

  let list = $state<EditionItem[] | null>(null);
  let failed = $state(false);
  function load() { failed = false; readEditions().then((x) => (list = [...x.editions].sort((a, b) => (a.day < b.day ? 1 : -1)))).catch(() => (failed = true)); }
  load();

  const sealed = (e: EditionItem) => e.memo_status === 'confirmed';
  // the reader's own marks: days with news about what they follow, and days sealed since their last visit
  type Marks = { days: Record<string, { for_you: string[]; new: boolean }>; new: number; follows: boolean };
  let marks = $state<Marks | null>(null);
  let asked = '';
  $effect(() => {
    if (!me.wallet || asked === me.wallet) return;
    asked = me.wallet;
    fetch('/api/me/editions', { headers: { accept: 'application/json' } }).then((r) => (r.ok ? r.json() : null)).then((b) => (marks = b)).catch(() => {});
  });
  const mine = $derived(page.url.searchParams.get('mine') === '1');
  const shown = $derived(!list ? [] : mine && marks ? list.filter((e) => (marks!.days[e.day]?.for_you.length ?? 0) > 0) : list);
  const you = $derived(!!me.wallet && !!marks?.follows);
  const top = $derived(list?.[0] ?? null);
  const nSealed = $derived(list?.filter(sealed).length ?? 0);
</script>

<svelte:head><title>Daily editions · {APP}</title></svelte:head>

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
    <h1 id="verdict">{W.empty}</h1>
    <p class="def">{@html W.def}</p>
    <p class="def">{W.emptyMore}</p>
    <p class="acts"><a class="btn accent" href="/">{W.seeLists}</a></p>
  </section>
{:else}
  <section class="hb" aria-labelledby="verdict">
    <div>
      <p class="promise">{W.promise}</p>
      <h1 id="verdict">{W.results(top.trending_1d, top.trading_1d?.value ?? null, top.trading_1d?.k === 0) || W.verdict(top.day, top.launches, top.listed, top.named)}</h1>
      <p class="def">{@html W.def} {W.sealedCount(nSealed, list.length)}</p>
      <p class="acts"><a class="btn accent" href={`/editions/${top.day}`}>{W.open}</a></p>
    </div>
    <figure class="hcard latest" aria-label={`${W.latest}, ${longDate(top.day)}`}>
      <figcaption class="top"><span class="big">{date(top.day)}</span><span class="what">{W.latest}<Help key="editions-list" label={W.latest} /></span>{@render glyph(sealed(top))}</figcaption>
      <div class="lrow">
        <Seal hex={top.sha256} hollow={!sealed(top)} />
        <dl>
          <dt>{W.day}</dt><dd>{longDate(top.day)}</dd>
          <dt>{W.written}</dt><dd>{time(top.made_at)}</dd>
          {#if top.launches != null}<dt>{W.launched}</dt><dd>{n(top.launches)}</dd>{/if}
          {#if top.listed != null}<dt>{W.listedCard}</dt><dd>{n(top.listed)}</dd>{/if}
          {#if top.named != null}<dt>{W.namedCard}</dt><dd>{top.named ? n(top.named) : 'None'}</dd>{/if}
        </dl>
      </div>
      <p class="cfoot">{sealed(top) && top.memo_block_time ? W.cfootSealed(date(top.memo_block_time)) : W.cfootNot} <a href={`/editions/${top.day}`}>{sealed(top) ? W.verifyIt : W.seeIt}</a></p>
    </figure>
  </section>

  <section class="sec" aria-labelledby="list-h">
    <div class="sec-head"><h2 id="list-h" class="small">{W.listH}<Help key="editions-list" label={W.listH} /></h2></div>
    {#if me.ready && !me.wallet}
      <p class="foryou">{F.ed.out} <button type="button" class="btn quiet" onclick={() => askSignIn(F.ed.reason)}>{F.signInGo}</button></p>
    {:else if me.wallet && marks && !marks.follows}
      <p class="foryou">{F.ed.nothing}</p>
    {:else if you && marks}
      <p class="foryou">{F.ed.marked(marks.new)} <a class="btn quiet" href={mine ? '/editions' : '/editions?mine=1'}>{mine ? F.ed.every : F.ed.only}</a></p>
    {/if}
    <div class="scrollx">
      <table class="t eds">
        <thead><tr>
          <th scope="col">{W.cols.day}<Help key="col-ed-day" label={W.cols.day} tabbable={false} /></th>
          <th scope="col" class="r">{W.cols.trending}<Help key="col-ed-trending" label={W.cols.trending} tabbable={false} /></th>
          <th scope="col" class="r">{W.cols.trading}<Help key="col-ed-trading" label={W.cols.trading} tabbable={false} /></th>
          <th scope="col" class="r">{W.cols.launched}<Help key="col-ed-launched" label={W.cols.launched} tabbable={false} /></th>
          <th scope="col" class="r">{W.cols.named}<Help key="col-ed-named" label={W.cols.named} tabbable={false} /></th>
          <th scope="col">{W.cols.also}<Help key="col-ed-also" label={W.cols.also} tabbable={false} /></th>
          <th scope="col">{W.cols.sealed}<Help key="sealed" label={W.cols.sealed} tabbable={false} /></th>
          {#if you}<th scope="col">{F.ed.col}<Help key="col-ed-you" label={F.ed.col} tabbable={false} /></th>{/if}
        </tr></thead>
        <tbody>
          {#each shown as e (e.day)}
            <tr>
              <td><a href={`/editions/${e.day}`}>{longDate(e.day)}</a>{#if you && marks?.days[e.day]?.new} <b class="new">{F.ed.isNew}</b>{/if}<br /><small>No. {e.no}</small></td>
              <td class="r" data-label={W.cols.trending}>{#if e.trending_1d != null}{chgSay(e.trending_1d)}{:else}<small>{W.firstResults}</small>{/if}</td>
              <td class="r" data-label={W.cols.trading}>{#if e.trading_1d?.value != null}<b>{pct(e.trading_1d.value)}</b><br /><small>{n(e.trading_1d.k)} of {n(e.trading_1d.n)}</small>{:else if e.trading_1d}<small>{W.tooFew}</small>{:else}<small>{W.firstResults}</small>{/if}</td>
              <td class="r" data-label={W.cols.launched}>{e.launches == null ? '' : n(e.launches)}</td>
              <td class="r" data-label={W.cols.named}>{e.named == null ? '' : e.named === 0 ? 'None' : n(e.named)}</td>
              <td data-label={W.cols.also}>{e.has_7d ? W.seven : ''}</td>
              <td data-label={W.cols.sealed}>{#if sealed(e) && e.gaps.length}<span class="gl gap">† <span>{W.sealedGap}</span></span>{:else if sealed(e)}{@render glyph(true)}{:else}<span class="gl no"><span>{W.notYet}</span></span>{/if}</td>
              {#if you}<td data-label={F.ed.col}>{#each marks?.days[e.day]?.for_you ?? [] as t (t)}<span class="tag">{t}</span>{/each}</td>{/if}
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="foot">{W.foot}</p>
    <Credit of={['coingecko', 'geckoterminal']} />
  </section>
{/if}

<style>
  .foryou { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; margin: 0 0 12px; font: 400 14px/20px var(--sans); color: var(--soft); }
  .new { font: 600 12px/16px var(--sans); }
  .tag { display: inline-block; margin: 2px 4px 2px 0; padding: 2px 8px; background: var(--accent-soft); border-radius: 999px; font: 500 12px/18px var(--sans); white-space: nowrap; }
</style>
