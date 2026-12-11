<!-- Lists, the home page: the headline about the trending list, the record line, and one table of every list
     against the random comparison, then the Launchpads and Narratives strips. The wallet box shows once the lists
     have a day. -->
<script lang="ts">
  import Since from '#lib/components/Since.svelte';
  import Credit from '#lib/components/Credit.svelte';
  import { named, listsCard, meta as readMeta, weekPair, type CardPart, type CardRow, type ListsCard } from '#lib/api';
  import { firstReadAges, latest, sevenDayDue } from '#lib/week';
  import { verdict, front } from '#lib/copy/front';
  import { FLOOR_N , memoUrl } from '#lib/format';
  import { chg, chgSay, n, pct, period, said, sizeSay, longDate } from '#lib/format';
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
  // until each strip's numbers arrive its place is held, so the page below does not jump
  let lpWait = $state(true), naWait = $state(true);
  Promise.all([readMeta(), weekPair()]).then(([m, p]) => {
    const last = latest(p.week.all, firstReadAges(m));
    if (!last) return;
    const at = p.week.tables.map((t) => ({ name: t.name, r: t.rows.find((r) => r.age === last.age) }))
      .filter((x) => x.r && x.r.survival != null && x.r.at_risk >= FLOOR_N).sort((a, b) => b.r!.survival! - a.r!.survival!);
    strip = { line: verdict.later(last.row, last.age), best: at.length > 1 ? W.launchpadsBest(at[0].name, pct(at[0].r!.survival), at[at.length - 1].name, pct(at[at.length - 1].r!.survival)) : '' };
    // before any token is a week old the strip says when the one-week number comes
    if (last.age !== '7d') strip.best = `${strip.best} ${front.weekDue(longDate(sevenDayDue(p.week.cohort.from, m)))}`.trim();
  }).catch(() => {}).finally(() => (lpWait = false));

  // the Narratives strip: how many named, how many beat Bitcoin since, how many hit a warning sign (shown once one is named)
  let narr = $state<{ k: number; beat: number; hit: number; first: boolean } | null>(null);
  named().then((d) => {
    if (!d.named.length) return;
    const today = new Date().toISOString().slice(0, 10);
    narr = { k: d.named.length, beat: d.named.filter((x) => x.since_series.length > 1 && (x.since ?? 0) > 0).length, hit: d.named.filter((x) => x.warning_signs.some((s) => s.hit)).length, first: d.named.every((x) => x.named_on === today) };
  }).catch(() => {}).finally(() => (naWait = false));

  const NAME: Record<string, string> = W.rows;
  // tokens counted for a day-later price: those first seen at least a day ago
  const through = (c: ListsCard) => new Date(new Date(c.to).getTime() - 864e5).toISOString().slice(0, 10);
  const few = (p: CardPart) => p.at['24h'].n < (card?.min_tokens ?? 30);
  const clear = (p: CardPart) => !!p.range_24h && (p.range_24h.lo > 0 || p.range_24h.hi < 0);
  const v = $derived.by(() => {
    if (!card) return null;
    const rows = card.rows;
    // the headline's list: Solana's trending list. When it has too few, the list
    // with the largest sample that has enough.
    const trending = rows.find((r) => r.id === 'trending_pools') ?? null;
    const enough = rows.filter((r) => !few(r)).sort((a, b) => b.at['24h'].n - a.at['24h'].n);
    const T = trending && !few(trending) ? trending : (enough[0] ?? trending);
    const any24 = rows.some((r) => r.at['24h'].n > 0);
    const from = card.from ? card.from.slice(0, 10) : null;
    const span = from ? period(from, through(card), true) : '';
    // worst first by the day-later average; too few at the end
    const ok = rows.filter((r) => !few(r)).sort((a, b) => day1(a) - day1(b));
    const sorted = [...ok, ...rows.filter(few).filter((r) => r.tokens > 0)];
    // the first day-later numbers: a day after the recorder started
    const firstLater = card.from ? W.whenLater(card.from) : '';
    const started = card.from ? `${longDate(card.from)} at ${card.from.slice(11, 16)} UTC` : '';
    // the table counts every token since the start, today's too; the headline only those a day old
    const all = from ? period(from, card.to.slice(0, 10), true) : '';
    // two tables: Solana tokens, where a token's one market can vanish, and CoinGecko's coins, priced across many
    const coins = sorted.filter((r) => COINS.includes(r.id)), pools = sorted.filter((r) => !COINS.includes(r.id));
    return { T, trending, any24, from, span, all, sorted, coins, pools, firstLater, started };
  });

  // a list whose likely range is wider than 500 points is said by its middle token: one token's jump
  // swamps its average, and its range is drawn to the axis end with an open end
  const COINS = ['search_trending', 'gainers', 'losers'];
  const stale = (rs: CardPart[]) => rs.reduce((a, r) => a + (r.at['24h'].stale ?? 0), 0);
  const empty = (rs: CardPart[]) => rs.reduce((a, r) => a + (r.empty_at_start ?? 0), 0);
  const wide = (p: CardPart) => !!p.range_24h && p.range_24h.hi - p.range_24h.lo > 5 && p.at['24h'].median != null;
  // the share of the tokens counted a day later whose market had vanished by then (counted as total losses)
  const lostShare = (p: CardPart) => { const d = p.at['24h']; return d.n > 0 && d.still_trading != null ? (d.n - d.still_trading) / d.n : 0; };
  // a middle token at a total loss is not a price change: about half the tokens counted had vanished, and the cell says that
  const halfLost = (p: CardPart) => (p.at['24h'].median ?? 0) <= -0.995 && lostShare(p) > 0;
  const day1 = (p: CardPart) => (wide(p) ? p.at['24h'].median! : p.at['24h'].mean);
  // the day-later column's shared scale: every row, the random tokens' band and the axis use one domain,
  // widened in steps of 5 points when a range runs past it. The plot is PW pixels wide in the heading
  // and in every row, so a tick, a dot and the "no change" line fall at the same x down the column
  const PW = 280;
  const dom = $derived.by(() => {
    const rs = (card?.rows ?? []).flatMap((r) => [wide(r) ? undefined : r.range_24h, r.comparison && !wide(r.comparison) ? r.comparison.range_24h : undefined]).filter((x): x is { lo: number; hi: number } => !!x);
    return [Math.min(-0.45, ...rs.map((x) => Math.floor(x.lo * 20) / 20)), Math.max(0.3, ...rs.map((x) => Math.ceil(x.hi * 20) / 20))];
  });
  const fx = (x: number) => 6 + (Math.max(dom[0], Math.min(dom[1], x)) - dom[0]) / (dom[1] - dom[0]) * (PW - 12);
  const zeroAt = $derived(`${(fx(0) / PW * 100).toFixed(3)}%`);
  const ticks = $derived([-0.8, -0.6, -0.4, -0.2, 0, 0.2, 0.4, 0.6, 0.8].filter((t) => t > dom[0] && t < dom[1]));
</script>

<svelte:head><title>{APP}: what happened to trending tokens on Solana</title></svelte:head>

<!-- each age stands alone: a list with enough tokens at 1 hour shows its 1-hour number even when
     the day-later one is not ready; a cell with too few says how many so far, or "Not yet" when none, never "0 of 0" -->
{#snippet cell(p: CardPart, h: '1h' | '6h' | '24h', label: string, band: { lo: number; hi: number } | null = null)}
  {@const x = p.at[h]}
  {#if x.n >= (card?.min_tokens ?? 30)}
    {#if h === '24h'}
      <td class="fig" data-label={label}><div class="fp"><div class="plot">
        <span class="zl" style:left={zeroAt} aria-hidden="true"></span>
        <svg viewBox="0 0 {PW} 28" preserveAspectRatio="none" aria-hidden="true">
          {#if band}<rect x={fx(band.lo)} y="1" width={Math.max(1, fx(band.hi) - fx(band.lo))} height="26" class="fp-band" />{/if}
          {#if p.range_24h && wide(p)}
            <line x1={fx(p.range_24h.lo)} x2={PW - 2} y1="14" y2="14" class="fp-range open" /><path d="M{PW - 8} 9 L{PW - 2} 14 L{PW - 8} 19" class="fp-open" />
          {:else if p.range_24h}<line x1={fx(p.range_24h.lo)} x2={fx(p.range_24h.hi)} y1="14" y2="14" class="fp-range" />{/if}
          <circle cx={fx(day1(p))} cy="14" r="4.5" class="fp-dot" />
        </svg></div>
        <span class="v">{#if wide(p) && halfLost(p)}<b>{W.halfLost(pct(lostShare(p)))}†</b><small>{W.halfLostOf}</small>{:else if wide(p)}<b>{chg(day1(p))}†</b><small>{W.middle}</small>{:else}<b>{chg(x.mean)}</b>{#if p.range_24h}<small>({chg(p.range_24h.lo)} to {chg(p.range_24h.hi)})</small>{/if}{/if}</span>
      </div></td>
    {:else}
      <td class="r" data-label={label}>{chg(x.mean)}</td>
    {/if}
  {:else if h === '24h'}
    <!-- an empty plot keeps the "no change" line going through this row -->
    <td class="fig few" data-label={label}><div class="fp"><div class="plot"><span class="zl" style:left={zeroAt} aria-hidden="true"></span></div><span class="v">{W.cellFew(x.n)}</span></div></td>
  {:else}
    <td class="r few" data-label={label}>{W.cellFew(x.n)}</td>
  {/if}
{/snippet}
{#snippet cells(p: CardPart, band: { lo: number; hi: number } | null = null, gone = true)}
  {@const d = p.at['24h']}
  {@render cell(p, '1h', W.cols.h1)}
  {@render cell(p, '6h', W.cols.h6)}
  {@render cell(p, '24h', W.cols.d1, band)}
  {#if d.n >= (card?.min_tokens ?? 30) && d.still_trading && d.typical_move != null}
    <td class="r" data-label={W.cols.typical}>{pct(d.typical_move)}</td>
    <td class="r" data-label={W.cols.updown}>{W.upDown(pct((d.went_up ?? 0) / d.still_trading), pct((d.went_down ?? 0) / d.still_trading))}</td>
  {:else}
    <td class="r few" data-label={W.cols.typical}>{W.cellFew(d.still_trading ?? 0)}</td><td class="r few" data-label={W.cols.updown}></td>
  {/if}
  {#if gone}<td class="r" data-label={W.cols.gone}>{p.gone.of >= (card?.min_tokens ?? 30) ? pct(p.gone.share) : !p.gone.of && p.at['1h'].n > 0 ? W.goneNone : W.cellFew(p.gone.of)}</td>{/if}
{/snippet}

<!-- one table of lists: Solana tokens (with the gone column and the random comparison) or CoinGecko coins -->
{#snippet tbl(rows: CardRow[], gone: boolean, caption: string)}
  <div class="scrollx">
    <table class="t rc">
      <caption class="sr-only">{caption}</caption>
      <thead><tr>
        <th scope="col">{W.cols.list}<Help key="col-list" label={W.cols.list} tabbable={false} /></th>
        <th scope="col" class="r">{W.cols.n}<Help key="list-n" label={W.cols.n} tabbable={false} /></th>
        <th scope="col" class="r">{W.cols.h1}<Help key="list-change" label={W.cols.h1} tabbable={false} /></th>
        <th scope="col" class="r">{W.cols.h6}<Help key="list-change" label={W.cols.h6} tabbable={false} /></th>
        <th scope="col" class="axis">{W.cols.d1}<Help key="list-range" label={W.cols.d1} tabbable={false} /><div class="fp ax"><div class="plot"><span class="ax-ticks" aria-hidden="true">{#each ticks as t (t)}<span style:left="{(fx(t) / PW * 100).toFixed(3)}%">{t === 0 ? W.noChange : chg(t).replace('.0%', '%')}</span>{/each}</span><span class="zl" style:left={zeroAt} aria-hidden="true"></span></div></div></th>
        <th scope="col" class="r">{W.cols.typical}<Help key="list-typical" label={W.cols.typical} tabbable={false} /></th>
        <th scope="col" class="r">{W.cols.updown}<Help key="list-updown" label={W.cols.updown} tabbable={false} /></th>
        {#if gone}<th scope="col" class="r">{W.cols.gone}<Help key="list-gone" label={W.cols.gone} tabbable={false} /></th>{/if}
      </tr></thead>
      <tbody>
        {#each rows as r (r.id)}
          <tr>
            <td><a href={`/list/${r.id}`}>{NAME[r.id] ?? r.id}</a>{#if r.id === 'new_pools'}<small>{W.ownRandom}</small>{/if}</td>
            <td class="r" data-label={W.cols.n}>{n(r.tokens)}</td>
            {@render cells(r, gone && r.id !== 'new_pools' ? (v?.trending?.comparison.range_24h ?? null) : null, gone)}
          </tr>
        {/each}
        {#if gone && v?.trending}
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
  {#if stale(rows) > 0 || empty(rows) > 0}<p class="defs">{[stale(rows) > 0 ? W.staleNote(stale(rows)) : '', empty(rows) > 0 ? W.emptyNote(empty(rows)) : ''].filter(Boolean).join(' ')}</p>{/if}
  {#if gone && v?.trending?.compared && v.trending.comparison.tokens > 0}
    {@const M = v.trending.compared}
    <p class="defs">{W.comparedNote(NAME.trending_pools, M.tokens, v.trending.tokens, M.at['24h'].n >= (card?.min_tokens ?? 30) ? chgSay(M.at['24h'].mean) : null)}</p>
  {/if}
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
        {#if wide(T)}<h1 id="verdict">{W.headline.middle(day1(T) < 0 ? 'down' : 'up', said(day1(T)))}</h1>
        {:else}<h1 id="verdict">{clear(T) ? (m < 0 ? W.headline.down(said(m)) : W.headline.up(said(m))) : W.headline.level}</h1>{/if}
        <!-- the share said is the one the average counts as total losses -->
        {#if !wide(T) && lostShare(T) > 0 && T.at['24h'].still_trading}<p class="made">{W.headline.made(pct(lostShare(T)), T.at['24h'].middle_still_trading ?? 0)}</p>{/if}
      {:else if wide(T)}
        <h1 id="verdict">{W.one.headlineMiddle(W.one.hit[T.id] ?? T.id, day1(T) < 0 ? 'down' : 'up', said(day1(T)))}</h1>
      {:else}
        <h1 id="verdict">{W.one.headline(W.one.hit[T.id] ?? T.id, clear(T) ? (m < 0 ? 'down' : 'up') : 'level', said(m))}</h1>
      {/if}
      {#if wide(T)}<p class="def">{W.underMiddle(T.at['24h'].n, v.span)}</p>
      {:else if T.range_24h}<p class="def">{W.under(T.at['24h'].n, v.span, sizeSay(T.range_24h.lo), sizeSay(T.range_24h.hi))}</p>{/if}
    {/if}
    <RecordLine text={`${W.record(v.from ? longDate(card.from!) : '')} ${card.records?.on_solana ? W.proof : W.proofNot}`} link={card.records?.latest ? { href: memoUrl(card.records.latest.signature, card.cluster), text: W.proofLink } : null} />
  </section>
  <Since />

  <section class="sec" aria-labelledby="rc-h">
    {#if !v.any24}
      <div class="empty1"><b>{card.from ? W.fillsH(card.from) : ''}</b><p>{W.fills}</p></div>
    {:else}
      <div class="bh"><h2 id="rc-h">{W.tableH}<Help key="rc" label={W.tableH} /></h2><span class="meta">{v.all} · {W.worstFirst}</span></div>
      {#if v.pools.length}
        <h3 id="rc-pools">{W.poolsH}<Help key="rc-pools" label={W.poolsH} /></h3>
        <p class="how">{W.poolsHow}</p>
        {@render tbl(v.pools, true, W.poolsH)}
      {/if}
      {#if v.coins.length}
        <h3 id="rc-coins">{W.coinsH}<Help key="rc-coins" label={W.coinsH} /></h3>
        <p class="how">{W.coinsHow}</p>
        {@render tbl(v.coins, false, W.coinsH)}
      {/if}
      {#if v.sorted.some((r) => wide(r) && !few(r))}<p class="defs">{W.middleNote(v.sorted.filter((r) => wide(r) && !few(r)).map((r) => NAME[r.id] ?? r.id))}{#if v.sorted.some((r) => wide(r) && !few(r) && halfLost(r))} {W.halfLostNote}{/if}</p>{/if}
      <p class="defs">{W.defs(card.gone_rule)} <a href="/list/trending_pools">{W.rowLink}</a></p>
    {/if}
    <Credit of={['coingecko', 'geckoterminal']} />
  </section>

  <!-- the strips show on the first day too; they do not depend on the lists -->
  {#if strip}
    <section class="strip" aria-labelledby="lp-h">
      <h2 id="lp-h">{W.launchpadsH}<Help key="home-lp" label={W.launchpadsH} /></h2>
      <p>{strip.line} {strip.best}</p>
      <a class="btn quiet" href="/launchpads">{W.launchpadsLink}</a>
      <Credit of={['geckoterminal']} />
    </section>
  {:else if lpWait}<div class="strip hold" aria-hidden="true"></div>{/if}
  {#if narr}
    <section class="strip" aria-labelledby="na-h">
      <h2 id="na-h">{NT.strip.h}<Help key="home-na" label={NT.strip.h} /></h2>
      <p>{NT.strip.line(narr.k)} <span class="soft">{narr.first ? NT.firstSub : NT.strip.sub(narr.beat, narr.hit)}</span></p>
      <a class="btn quiet" href="/narratives">{NT.strip.link}</a>
      <Credit of={['coingecko']} />
    </section>
  {:else if naWait}<div class="strip hold" aria-hidden="true"></div>{/if}
  <!-- the wallet box stays hidden until the lists have a day -->
  {#if v.any24}<WalletPaste h={W.wallet.h} lead={W.wallet.lead} />{/if}
{/if}

<style>
  /* the "no change" line runs the full height of every cell in the column, so the rows join into one line */
  table.rc :global(td.fig) { position: relative; overflow: hidden; }
  table.rc th.axis { position: relative; }
  /* the number columns' headings wrap, so the day-later scale keeps its width */
  table.rc :global(td.r:not(.few)) { white-space: nowrap; }
  table.rc th.r { white-space: normal; min-width: 5.5em; max-width: 8em; line-height: 18px; vertical-align: bottom; }
  h3 { font: 600 17px/24px var(--serif, var(--sans)); margin: 26px 0 4px; }
  .how { font: 400 14px/21px var(--sans); color: var(--soft); margin: 0 0 12px; max-width: 62em; }
  .made { font: 400 19px/28px var(--sans); color: var(--ink); margin: 0 0 12px; max-width: 34em; }
  table.rc :global(.fp) { display: flex; align-items: center; gap: 14px; }
  table.rc :global(.fp .plot) { position: relative; flex: none; width: 280px; }
  table.rc :global(.fp svg) { width: 100%; height: 28px; display: block; }
  table.rc :global(.zl) { position: absolute; top: -200px; bottom: -200px; width: 1px; margin-left: -0.5px; pointer-events: none; background: repeating-linear-gradient(to bottom, var(--border-strong) 0 3px, transparent 3px 6px); }
  table.rc th.axis .zl { top: 100%; bottom: -11px; }
  table.rc :global(.fp .v) { flex: none; text-align: left; }
  table.rc :global(.fp .v small) { display: block; }
  table.rc :global(.fp .v b), table.rc :global(.fp .v small) { white-space: nowrap; }
  table.rc .fp.ax { margin-top: 4px; }
  .ax-ticks { position: relative; height: 16px; display: block; }
  .ax-ticks span { position: absolute; top: 0; transform: translateX(-50%); font: 400 12px/16px var(--sans); color: var(--soft); white-space: nowrap; }
  table.rc :global(.fp-band) { fill: var(--ink); opacity: 0.07; }
  table.rc :global(.fp-range) { stroke: var(--ink); stroke-width: 2; stroke-linecap: round; }
  table.rc :global(.fp-range.open) { stroke-linecap: butt; }
  table.rc :global(.fp-open) { fill: none; stroke: var(--ink); stroke-width: 1.5; }
  table.rc :global(.fp-dot) { fill: var(--ink); stroke: var(--surface); stroke-width: 1.5; }
  table.rc :global(tr.cmp .fp-range) { stroke: var(--soft); }
  table.rc :global(tr.cmp .fp-dot) { fill: var(--surface); stroke: var(--soft); stroke-width: 1.8; }
  @media (max-width: 760px) {
    table.rc :global(td.fig) { width: auto; min-width: 0; display: block; text-align: left; }
    table.rc :global(td.fig::before) { display: block; max-width: none; margin-bottom: 4px; }
    table.rc .fp.ax { display: none; }
    table.rc :global(.fp) { flex-wrap: wrap; gap: 4px; }
    table.rc :global(.fp .plot) { flex: 1 1 100%; width: 100%; }
    table.rc :global(td.fig .zl) { top: 0; bottom: 0; }
    table.rc :global(td.fig.few .plot) { display: none; }
    table.rc :global(.fp .v) { width: auto; text-align: left; }
    table.rc :global(.fp .v small) { display: inline-block; margin-left: 8px; }
  }
  .strip { margin: 32px 0 0; padding: 16px 18px; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); max-width: 46em; }
  .strip .soft { color: var(--soft); }
  .strip.hold { min-height: 136px; box-sizing: border-box; }
  .strip h2 { font: 600 18px/24px var(--serif); margin: 0 0 4px; }
  .strip p { margin: 0 0 12px; font: 400 15px/22px var(--sans); }
  .few { color: var(--soft); font: 400 13px/18px var(--sans); }
  .cmp td { background: var(--surface-2); }
  .defs { font: 400 14px/20px var(--sans); color: var(--soft); max-width: 46em; margin: 12px 0 0; }
  .empty1 { padding: 16px 18px; font: 400 15px/22px var(--sans); max-width: 40em; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); }
  .empty1 b { font-weight: 600; }
  .empty1 p { margin: 4px 0 0; color: var(--soft); }
</style>
