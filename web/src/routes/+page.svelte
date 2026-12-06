<!-- Lists, the home page. The first plain page of
     the report card (Sun 6): the headline about the trending list, the record line, and one table of every list
     against the random comparison, then the Launchpads and Narratives strips. The wallet box shows once the lists have a day; the chart band comes later. -->
<script lang="ts">
  import { named, listsCard, meta as readMeta, weekPair, type CardPart, type ListsCard } from '#lib/api';
  import { firstReadAges, latest, sevenDayDue } from '#lib/week';
  import { verdict, front } from '#lib/copy/front';
  import { FLOOR_N , memoUrl } from '#lib/format';
  import { chg, n, pct, period, said, sizeSay, longDate } from '#lib/format';
  import { APP } from '#lib/copy/app';
  import { lists as W } from '#lib/copy/lists';
  import { narratives as NT } from '#lib/copy/narratives';
    import Help from '#lib/components/Help.svelte';
  import WalletPaste from '#lib/components/WalletPaste.svelte';
  import RecordLine from '#lib/components/RecordLine.svelte';
  import { goto } from '$app/navigation';

  let card = $state<ListsCard | null>(null);
  let failed = $state(false);
  // in the first minutes of a new copy no list has been saved yet: the first screen is Launchpads, and no sentence
  // is ever printed with a blank date
  function load() {
    failed = false;
    listsCard().then((c) => { if (!c.from) goto('/launchpads', { replaceState: true }); else card = c; }).catch(() => (failed = true));
  }
  load();

  // the Launchpads strip: the Launchpads page's own sentence, then its best and worst launchpad at the same age
  let strip = $state<{ line: string; best: string } | null>(null);
  Promise.all([readMeta(), weekPair()]).then(([m, p]) => {
    const last = latest(p.week.all, firstReadAges(m));
    if (!last) return;
    const at = p.week.tables.map((t) => ({ name: t.name, r: t.rows.find((r) => r.age === last.age) }))
      .filter((x) => x.r && x.r.survival != null && x.r.at_risk >= FLOOR_N).sort((a, b) => b.r!.survival! - a.r!.survival!);
    strip = { line: verdict.later(last.row, last.age), best: at.length > 1 ? W.launchpadsBest(at[0].name, pct(at[0].r!.survival), at[at.length - 1].name, pct(at[at.length - 1].r!.survival)) : '' };
    // before any token is a week old the strip says when the one-week number comes
    if (last.age !== '7d') strip.best = `${strip.best} ${front.weekDue(longDate(sevenDayDue(p.week.cohort.from, m)))}`.trim();
  }).catch(() => {});

  // the Narratives strip: how many named, how many beat Bitcoin since, how many hit a warning sign (shown once one is named)
  let narr = $state<{ k: number; beat: number; hit: number; first: boolean } | null>(null);
  named().then((d) => {
    if (!d.named.length) return;
    const today = new Date().toISOString().slice(0, 10);
    narr = { k: d.named.length, beat: d.named.filter((x) => x.since_series.length > 1 && (x.since ?? 0) > 0).length, hit: d.named.filter((x) => x.warning_signs.some((s) => s.hit)).length, first: d.named.every((x) => x.named_on === today) };
  }).catch(() => {});

  const NAME: Record<string, string> = W.rows;
  // tokens counted for a day-later price: those first seen at least a day ago
  const through = (c: ListsCard) => new Date(new Date(c.to).getTime() - 864e5).toISOString().slice(0, 10);
  const few = (p: CardPart) => p.at['24h'].n < (card?.min_tokens ?? 30);
  const clear = (p: CardPart) => !!p.range_24h && (p.range_24h.lo > 0 || p.range_24h.hi < 0);
  const v = $derived.by(() => {
    if (!card) return null;
    const rows = card.rows;
    // the headline's list: Solana's trending list, as designed; when it has too few, the list
    // with the largest sample that has enough
    const trending = rows.find((r) => r.id === 'trending_pools') ?? null;
    const enough = rows.filter((r) => !few(r)).sort((a, b) => b.at['24h'].n - a.at['24h'].n);
    const T = trending && !few(trending) ? trending : (enough[0] ?? trending);
    const any24 = rows.some((r) => r.at['24h'].n > 0);
    const from = card.from ? card.from.slice(0, 10) : null;
    const span = from ? period(from, through(card), true) : '';
    // worst first by the day-later average; too few at the end
    const ok = rows.filter((r) => !few(r)).sort((a, b) => a.at['24h'].mean - b.at['24h'].mean);
    const sorted = [...ok, ...rows.filter(few).filter((r) => r.tokens > 0)];
    // the first day-later numbers: a day after the recorder started
    const firstLater = card.from ? W.whenLater(card.from) : '';
    const started = card.from ? `${longDate(card.from)} at ${card.from.slice(11, 16)} UTC` : '';
    // the table counts every token since the start, today's too; the headline only those a day old
    const all = from ? period(from, card.to.slice(0, 10), true) : '';
    return { T, trending, any24, from, span, all, sorted, firstLater, started };
  });
</script>

<svelte:head><title>{APP}: what happened to trending tokens on Solana</title></svelte:head>

<!-- each age stands alone: a list with enough tokens at 1 hour shows its 1-hour number even when
     the day-later one is not ready; a cell with too few says how many so far, or "Not yet" when none, never "0 of 0" -->
{#snippet cell(p: CardPart, h: '1h' | '6h' | '24h', label: string)}
  {@const x = p.at[h]}
  {#if x.n >= (card?.min_tokens ?? 30)}
    <td class="r" data-label={label}>{#if h === '24h'}<b>{chg(x.mean)}</b>{#if p.range_24h}<small>({chg(p.range_24h.lo)} to {chg(p.range_24h.hi)})</small>{/if}{:else}{chg(x.mean)}{/if}</td>
  {:else}
    <td class="r few" data-label={label}>{W.cellFew(x.n)}</td>
  {/if}
{/snippet}
{#snippet cells(p: CardPart)}
  {@render cell(p, '1h', W.cols.h1)}
  {@render cell(p, '6h', W.cols.h6)}
  {@render cell(p, '24h', W.cols.d1)}
  <td class="r" data-label={W.cols.gone}>{p.gone.of >= (card?.min_tokens ?? 30) ? pct(p.gone.share) : !p.gone.of && p.at['1h'].n > 0 ? W.goneNone : W.cellFew(p.gone.of)}</td>
{/snippet}

{#if failed}
  <section class="err"><p class="promise">{W.tagline}</p><h1>{W.error}</h1><p><button class="btn quiet" onclick={load}>{W.tryAgain}</button></p></section>
{:else if !v || !card}
  <section class="hb solo" aria-busy="true"><p class="promise">{W.tagline}</p><p role="status">{W.loading}</p><div class="sk sk-h"></div><div class="sk sk-h short"></div></section>
{:else}
  {@const T = v.T}
  <section class="hb solo" aria-labelledby="verdict">
    <p class="promise">{W.tagline}</p>
    {#if !v.any24 || !T}
      <h1 id="verdict">{W.firstDay(v.started, v.firstLater)}</h1>
    {:else if few(T)}
      <h1 id="verdict">{W.tooFewHead(T.at['24h'].n, card.min_tokens)}</h1>
    {:else}
      {@const m = T.at['24h'].mean}
      {#if T.id === 'trending_pools'}
        <h1 id="verdict">{clear(T) ? (m < 0 ? W.headline.down(said(m)) : W.headline.up(said(m))) : W.headline.level}</h1>
      {:else}
        <h1 id="verdict">{W.one.headline(W.one.hit[T.id] ?? T.id, clear(T) ? (m < 0 ? 'down' : 'up') : 'level', said(m))}</h1>
      {/if}
      {#if T.range_24h}<p class="def">{W.under(T.at['24h'].n, v.span, sizeSay(T.range_24h.lo), sizeSay(T.range_24h.hi))}</p>{/if}
    {/if}
    <RecordLine text={`${W.record(v.from ? longDate(card.from!) : '')} ${card.records?.on_solana ? W.proof : W.proofNot}`} link={card.records?.latest ? { href: memoUrl(card.records.latest.signature, card.cluster), text: W.proofLink } : null} />
  </section>

  <section class="sec" aria-labelledby="rc-h">
    {#if !v.any24}
      <div class="empty1"><b>{card.from ? W.fillsH(card.from) : ''}</b><p>{W.fills}</p></div>
    {:else}
      <div class="bh"><h2 id="rc-h">{W.tableH}<Help key="rc" label={W.tableH} /></h2><span class="meta">{v.all} · {W.worstFirst}</span></div>
      <div class="scrollx">
        <table class="t rc">
          <thead><tr>
            <th scope="col">{W.cols.list}<Help key="col-list" label={W.cols.list} tabbable={false} /></th>
            <th scope="col" class="r">{W.cols.n}<Help key="list-n" label={W.cols.n} tabbable={false} /></th>
            <th scope="col" class="r">{W.cols.h1}<Help key="list-change" label={W.cols.h1} tabbable={false} /></th>
            <th scope="col" class="r">{W.cols.h6}<Help key="list-change" label={W.cols.h6} tabbable={false} /></th>
            <th scope="col" class="r">{W.cols.d1}<Help key="list-range" label={W.cols.d1} tabbable={false} /></th>
            <th scope="col" class="r">{W.cols.gone}<Help key="list-gone" label={W.cols.gone} tabbable={false} /></th>
          </tr></thead>
          <tbody>
            {#each v.sorted as r (r.id)}
              <tr>
                <td><a href={`/list/${r.id}`}>{NAME[r.id] ?? r.id}</a>{#if r.id === 'new_pools'}<small>{W.ownRandom}</small>{/if}</td>
                <td class="r" data-label={W.cols.n}>{n(r.tokens)}</td>
                {@render cells(r)}
              </tr>
            {/each}
            {#if v.trending}
              {@const C = v.trending}
              <!-- the random comparison drawn for Trending on Solana -->
              <tr class="cmp">
                <td><b>{W.rows.random}</b><Help key="list-random" label={W.rows.random} tabbable={false} /></td>
                <td class="r" data-label={W.cols.n}>{n(C.comparison.tokens)}</td>
                {@render cells(C.comparison)}
              </tr>
            {/if}
          </tbody>
        </table>
      </div>
      <p class="defs">{W.defs(card.gone_rule)} <a href="/list/trending_pools">{W.rowLink}</a></p>
    {/if}
  </section>

  <!-- the strips show on the first day too; they do not depend on the lists -->
  {#if strip}
    <section class="strip" aria-labelledby="lp-h">
      <h2 id="lp-h">{W.launchpadsH}<Help key="home-lp" label={W.launchpadsH} /></h2>
      <p>{strip.line} {strip.best}</p>
      <a class="btn quiet" href="/launchpads">{W.launchpadsLink}</a>
    </section>
  {/if}
  {#if narr}
    <section class="strip" aria-labelledby="na-h">
      <h2 id="na-h">{NT.strip.h}<Help key="home-na" label={NT.strip.h} /></h2>
      <p>{NT.strip.line(narr.k)} <span class="soft">{narr.first ? NT.firstSub : NT.strip.sub(narr.beat, narr.hit)}</span></p>
      <a class="btn quiet" href="/narratives">{NT.strip.link}</a>
    </section>
  {/if}
  <!-- the wallet box stays hidden until the lists have a day -->
  {#if v.any24}<WalletPaste h={W.wallet.h} lead={W.wallet.lead} />{/if}
{/if}

<style>
  .strip { margin: 32px 0 0; padding: 16px 18px; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); max-width: 46em; }
  .strip .soft { color: var(--soft); }
  .strip h2 { font: 600 18px/24px var(--serif); margin: 0 0 4px; }
  .strip p { margin: 0 0 12px; font: 400 15px/22px var(--sans); }
  .few { color: var(--soft); font: 400 13px/18px var(--sans); }
  .cmp td { background: var(--surface-2); }
  .defs { font: 400 14px/20px var(--sans); color: var(--soft); max-width: 46em; margin: 12px 0 0; }
  .empty1 { padding: 16px 18px; font: 400 15px/22px var(--sans); max-width: 40em; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); }
  .empty1 b { font-weight: 600; }
  .empty1 p { margin: 4px 0 0; color: var(--soft); }
</style>
