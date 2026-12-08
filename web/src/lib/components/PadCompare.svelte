<!-- Launchpads compared: one row a launchpad, all launchpads pinned on top, a site indented under the launchpad it
     launches through, and up to three rows drawn on one chart. The address keeps the sort and what is drawn. -->
<script lang="ts">
  import Credit from '#lib/components/Credit.svelte';
  import Help from '#lib/components/Help.svelte';
  import { page } from '$app/state';
  import { replaceState } from '$app/navigation';
  import type { PadList, PadRow, PadShare } from '#lib/api';
  import { untrack } from 'svelte';
  import { n, pct, usd, type Share } from '#lib/format';
  import { compare as W, kOfN, pad as PW } from '#lib/copy/pad';

  let { data }: { data: PadList } = $props();

  type Col = 'day' | 'moved' | 'd1' | 'd7' | 'trend' | 'held' | 'power';
  const COLS: Col[] = ['day', 'moved', 'd1', 'd7', 'trend', 'held', 'power'];
  const HELP: Record<Col, string> = { day: 'cmp-day', moved: 'pad-moved', d1: 'pad-trading', d7: 'cmp-d7', trend: 'cmp-trend', held: 'cmp-held', power: 'cmp-power' };
  const q = page.url.searchParams;
  let sort = $state<Col>(COLS.includes(q.get('sort') as Col) ? (q.get('sort') as Col) : 'day');
  let up = $state(q.get('dir') === 'up');
  // with no ?draw= the chart opens on the two busiest launchpads, so it compares before anyone ticks
  const busiest = untrack(() => data.launchpads).filter((r) => r.id !== 'all').sort((a, b) => (b.launches_yesterday ?? 0) - (a.launches_yesterday ?? 0)).slice(0, 2).map((r) => r.id);
  let drawn = $state<string[]>(q.has('draw') ? (q.get('draw') ?? '').split(',').filter(Boolean).slice(0, 3) : busiest);
  // the first date of the 7-day share, said once in its header while no launchpad has one
  const d7From = $derived(data.launchpads.some((r) => r.trading_7d?.value != null) ? null : (data.launchpads.map((r) => (r.trading_7d as PadShare | null)?.first_on).find(Boolean) ?? null));
  const colName = (c: Col) => (c === 'd7' && d7From ? W.d7From(d7From) : W.cols[c]);
  let showQuiet = $state(false);
  // the All row's share of trending: tokens from any launchpad, of every trending token
  const trendAll = $derived(data.launchpads.reduce((a, r) => a + (r.id === 'all' ? 0 : r.trending_k), 0));

  const share = (r: PadRow, c: Col): Share | PadShare | null | undefined => (c === 'moved' ? r.moved : c === 'd1' ? r.trading_1d : c === 'd7' ? r.trading_7d : c === 'held' ? r.creator_over_10 : c === 'power' ? r.kept_power : null);
  function num(r: PadRow, c: Col): number | null {
    if (c === 'day') return r.launches_yesterday;
    if (c === 'trend') return r.trending_total ? (r.id === 'all' ? trendAll : r.trending_k) / r.trending_total : null;
    return share(r, c)?.value ?? null;
  }
  const order = (a: PadRow, b: PadRow) => {
    const x = num(a, sort), y = num(b, sort);
    if (x == null || y == null) return x == null ? (y == null ? a.name.localeCompare(b.name) : 1) : -1;
    return (up ? x - y : y - x) || a.name.localeCompare(b.name);
  };

  const v = $derived.by(() => {
    const rows = data.launchpads, all = rows.find((r) => r.id === 'all') ?? null;
    const tops = rows.filter((r) => r.id !== 'all' && !r.parent);
    const flat = (list: PadRow[]) => list.slice().sort(order).flatMap((p) => [p, ...rows.filter((c) => c.parent === p.id).sort(order)]);
    return { all, live: flat(tops.filter((r) => !r.quiet)), quiet: flat(tops.filter((r) => r.quiet)) };
  });
  const names = $derived(new Map(data.launchpads.map((r) => [r.id, r.name])));

  function keep() {
    const u = new URL(page.url.href);
    u.searchParams.set('sort', sort); u.searchParams.set('dir', up ? 'up' : 'down');
    u.searchParams.set('draw', drawn.join(','));
    replaceState(u, page.state);
  }
  // still trading is counted at $5,000: a launchpad whose pools start above that is marked
  const above = (r: PadRow, c: Col) => (c === 'd1' || c === 'd7') && (r.first_pool_usd ?? 0) >= 5000;
  function sortBy(c: Col) { if (sort === c) up = !up; else { sort = c; up = false; } keep(); }
  function toggle(id: string) { drawn = drawn.includes(id) ? drawn.filter((x) => x !== id) : drawn.length < 3 ? [...drawn, id] : drawn; keep(); }

  // the chart: all launchpads dashed, then up to three, each with its own mark and line style
  const AGES = ['1h', '6h', '24h', '3d', '7d'];
  const CW = 720, CH = 260, L = 44, R = 20, T = 18, B = 34;
  const DASH = ['', '8 3', '2 3'];
  const chart = $derived.by(() => {
    const lines = [v.all, ...drawn.map((id) => data.launchpads.find((r) => r.id === id))].filter((r) => r != null) as PadRow[];
    const val = (r: PadRow, a: string) => r.curve.find((c) => c.age === a) ?? null;
    const top = Math.max(0.01, ...lines.flatMap((r) => AGES.map((a) => (r === lines[1] ? val(r, a)?.hi : null) ?? val(r, a)?.value ?? 0))) * 1.15;
    const x = (i: number) => L + (i * (CW - L - R)) / (AGES.length - 1), y = (s: number) => T + (1 - s / top) * (CH - T - B);
    const made = lines.map((r, li) => {
      const pts = AGES.map((a, i) => { const c = val(r, a); return c?.value == null ? null : { x: x(i), y: y(c.value), lo: y(c.lo ?? c.value), hi: y(c.hi ?? c.value), say: c.k === 0 ? 'None' : pct(c.value), i }; }).filter((p) => p != null);
      const path = pts.map((p, i) => `${i ? 'L' : 'M'}${p.x.toFixed(1)} ${p.y.toFixed(1)}`).join(' ');
      const band = li === 1 && pts.length > 1 ? pts.map((p, i) => `${i ? 'L' : 'M'}${p.x.toFixed(1)} ${p.hi.toFixed(1)}`).join(' ') + pts.slice().reverse().map((p) => `L${p.x.toFixed(1)} ${p.lo.toFixed(1)}`).join(' ') + 'Z' : '';
      return { id: r.id, name: r.name, pts, path, band, all: li === 0, k: li - 1 };
    });
    return { made, x, ticks: [0, top / 2, top].map((s) => ({ y: y(s), say: s === 0 ? '0%' : pct(s) })) };
  });
</script>

{#snippet mark(k: number, cx: number, cy: number)}
  {#if k === 0}<circle class="mk" {cx} {cy} r="4.5" />
  {:else if k === 1}<rect class="mk" x={cx - 4} y={cy - 4} width="8" height="8" />
  {:else}<path class="mk" d="M{cx} {cy - 5.5}L{cx + 5.5} {cy}L{cx} {cy + 5.5}L{cx - 5.5} {cy}Z" />{/if}
{/snippet}

{#snippet cell(r: PadRow, c: Col)}
  {#if c === 'day'}
    {#if r.launches_yesterday != null}{r.launches_yesterday === 0 ? 'None' : n(r.launches_yesterday)}
    {:else if r.first_count_on}<span class="soft">{W.from(r.first_count_on)}</span>{/if}
  {:else if c === 'trend'}
    {#if r.id === 'all'}<span title={W.trendOf(trendAll, r.trending_total)}>{r.trending_total ? pct(trendAll / r.trending_total) : ''}</span>
    {:else if !r.trending_total}<span class="soft"></span>
    {:else}<span title={W.trendOf(r.trending_k, r.trending_total)}>{r.trending_k === 0 ? 'None' : pct(r.trending_k / r.trending_total)}</span>{/if}
  {:else}
    {@const s = share(r, c)}
    {#if !s}<span class="soft">{c === 'moved' ? W.notShown : ''}</span>
    {:else if s.value == null && (s as PadShare).first_on}{#if !(c === 'd7' && d7From === (s as PadShare).first_on)}<span class="soft">{W.from((s as PadShare).first_on!)}</span>{/if}
    {:else if s.value == null}<span class="soft" title={W.fewHover(s.n)}>{W.few}</span>
    {:else}<span title={kOfN(s)}>{s.k === 0 ? 'None' : pct(s.value)}</span>{#if above(r, c)}<span class="dg" title={W.above(usd(r.first_pool_usd!))}> †</span>{/if}{#if s.k > 0 && pct(s.lo) !== pct(s.hi)}<small>{pct(s.lo)} to {pct(s.hi)}</small>{/if}{/if}
  {/if}
{/snippet}

{#snippet row(r: PadRow, pinned: boolean)}
  <tr class:pinned class:child={!!r.parent}>
    <td class="tickc">{#if !pinned}<input type="checkbox" aria-label={W.draw(r.name)} checked={drawn.includes(r.id)} disabled={!drawn.includes(r.id) && drawn.length >= 3} title={!drawn.includes(r.id) && drawn.length >= 3 ? W.drawFull : undefined} onchange={() => toggle(r.id)} />{/if}</td>
    <td class="nm">{#if pinned}<b>{r.name}</b>{:else}<a href={`/launchpad/${r.id}`} title={W.open(r.name)}>{r.name}</a>{/if}</td>
    {#each COLS as c (c)}<td class="r" data-label={colName(c)} class:sorted={sort === c}>{@render cell(r, c)}</td>{/each}
  </tr>
{/snippet}

<figure class="card">
  <svg viewBox="0 0 {CW} {CH}" role="img" aria-label={W.chartAria(chart.made.map((m) => m.name))}>
    {#each chart.ticks as t (t.y)}<line class="grid" x1={L} x2={CW - R} y1={t.y} y2={t.y} /><text class="ax" x={L - 8} y={t.y + 4} text-anchor="end">{t.say}</text>{/each}
    {#each AGES as a, i (a)}<text class="ax" x={chart.x(i)} y={CH - 12} text-anchor={i === 0 ? 'start' : i === AGES.length - 1 ? 'end' : 'middle'}>{PW.ages[a]}</text>{/each}
    {#each chart.made as m (m.id)}
      {#if m.band}<path class="band" d={m.band} />{/if}
      <path class={m.all ? 'all' : 'ln'} d={m.path} stroke-dasharray={m.all ? '5 4' : DASH[m.k]} />
      {#if !m.all}{#each m.pts as p (p.i)}{@render mark(m.k, p.x, p.y)}{#if drawn.length === 1}<text class="lab" x={p.x} y={p.y - 10} text-anchor={p.i === 0 ? 'start' : p.i === AGES.length - 1 ? 'end' : 'middle'}>{p.say}</text>{/if}{/each}{/if}
    {/each}
  </svg>
  <figcaption class="key">
    {#each chart.made as m (m.id)}
      <span><svg width="30" height="12" aria-hidden="true"><path class={m.all ? 'all' : 'ln'} d="M1 6H29" stroke-dasharray={m.all ? '5 4' : DASH[m.k]} />{#if !m.all}{@render mark(m.k, 15, 6)}{/if}</svg>{m.name}{#if m.all}<Help key="avg-pads" label={m.name} />{/if}</span>
    {/each}
    {#each chart.made.filter((m) => m.band) as m (m.id)}
      <span><svg width="30" height="12" aria-hidden="true"><rect class="band" x="1" y="1" width="28" height="10" /></svg>{PW.trading.keyBandOf(m.name)}<Help key="range" label={PW.trading.keyBandOf(m.name)} /></span>
    {/each}
  </figcaption>
</figure>

<p class="sortm"><label>{W.sortBy} <select value={sort} onchange={(e) => { sort = e.currentTarget.value as Col; up = false; keep(); }}>{#each COLS as c (c)}<option value={c}>{colName(c)}</option>{/each}</select></label></p>

<div class="scrollx">
  <table class="t cmp">
    <thead><tr>
      <th scope="col" class="tickc">{W.drawH}<Help key="cmp-draw" label={W.drawH} tabbable={false} /></th>
      <th scope="col">{W.cols.name}<Help key="cmp-name" label={W.cols.name} tabbable={false} /></th>
      {#each COLS as c (c)}
        <th scope="col" class="r" aria-sort={sort === c ? (up ? 'ascending' : 'descending') : 'none'}>
          <button type="button" class="sortb" onclick={() => sortBy(c)} title={sort === c ? W.sorted(colName(c), up) : undefined}>{colName(c)}{#if sort === c}<span aria-hidden="true">{up ? ' ↑' : ' ↓'}</span>{/if}</button><span class="hm"><Help key={HELP[c]} label={W.cols[c]} tabbable={false} /></span>
        </th>
      {/each}
    </tr></thead>
    <tbody>
      {#if v.all}{@render row(v.all, true)}{/if}
      {#each v.live as r (r.id)}{@render row(r, false)}{/each}
      {#if v.quiet.length}
        <tr class="fold"><td colspan={COLS.length + 2}>{W.quiet(v.quiet.filter((r) => !r.parent).length)} <button type="button" class="linkb" aria-expanded={showQuiet} onclick={() => (showQuiet = !showQuiet)}>{showQuiet ? W.hide : W.show}</button></td></tr>
        {#if showQuiet}{#each v.quiet as r (r.id)}{@render row(r, false)}{/each}{/if}
      {/if}
    </tbody>
  </table>
</div>
{#if data.launchpads.some((r) => above(r, 'd1'))}<p class="abv">{W.aboveNote}</p>{/if}
<Credit of={['geckoterminal', 'solana']} />

<style>
  .card { margin: 0 0 18px; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); padding: 14px 14px 10px; max-width: 860px; }
  .card svg { display: block; width: 100%; height: auto; }
  .grid { stroke: var(--border); stroke-width: 1; }
  .ax { font: 400 12px var(--sans); fill: var(--soft); }
  .band { fill: var(--ink); opacity: 0.08; }
  .ln { fill: none; stroke: var(--ink); stroke-width: 2; stroke-linejoin: round; }
  .all { fill: none; stroke: var(--soft); stroke-width: 1.5; }
  .mk { fill: var(--ink); stroke: var(--surface); stroke-width: 1.5; }
  .lab { font: 600 12px var(--sans); fill: var(--ink); }
  .key { display: flex; flex-wrap: wrap; gap: 4px 18px; margin-top: 6px; font: 400 12px/16px var(--sans); color: var(--soft); }
  .key span { display: inline-flex; align-items: center; gap: 6px; }
  .key svg { width: 30px; height: 12px; }
  .sortm { display: none; margin: 0 0 10px; font: 400 14px/20px var(--sans); color: var(--soft); }
  .sortm select { font: 500 14px/20px var(--sans); color: var(--ink); background: var(--surface); border: 1px solid var(--border); border-radius: var(--r); padding: 4px 8px; }
  table.cmp th { white-space: normal; vertical-align: bottom; }
  table.cmp td { height: auto; padding-top: 8px; padding-bottom: 8px; }
  /* inline, so the help mark sits on the label's last line, right after the sort arrow */
  .sortb { display: inline; font: inherit; color: inherit; background: none; border: 0; padding: 0 26px 0 0; cursor: pointer; text-align: right; }
  .hm { display: inline-block; margin-left: -26px; vertical-align: middle; }
  .sortb:hover { color: var(--ink); text-decoration: underline; }
  th[aria-sort='ascending'] .sortb, th[aria-sort='descending'] .sortb { color: var(--ink); font-weight: 600; }
  .tickc { width: 44px; }
  .tickc input { width: 16px; height: 16px; accent-color: var(--ink); }
  tr.pinned td { background: var(--surface-2); }
  tr.child .nm { padding-left: 30px; }
  .soft { color: var(--soft); }
  .dg { cursor: help; }
  .abv { margin: 10px 0 0; font: 400 13px/18px var(--sans); color: var(--soft); max-width: 60em; }
  tr.fold td { color: var(--soft); font-size: 13px; }
  .linkb { font: inherit; color: var(--ink); background: none; border: 0; padding: 0; text-decoration: underline; cursor: pointer; }
  @media (max-width: 767px) {
    .sortm { display: block; }
    table.cmp thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
    table.cmp, table.cmp tbody { display: block; background: none; box-shadow: none; }
    table.cmp tr { display: grid; grid-template-columns: 32px 1fr 1fr; gap: 2px 10px; background: var(--surface); border-radius: var(--r-lg); box-shadow: 0 0 0 1px var(--border); padding: 10px 12px; margin-bottom: 8px; }
    table.cmp tr.child { margin-left: 16px; }
    table.cmp td { display: none; border: 0; padding: 0; text-align: left; }
    table.cmp td.tickc { display: block; grid-row: span 3; }
    table.cmp td.nm { display: block; grid-column: 2 / -1; padding-left: 0; font-weight: 600; }
    table.cmp td[data-label]:nth-of-type(3), table.cmp td[data-label]:nth-of-type(5), table.cmp td.sorted { display: block; }
    table.cmp td[data-label]::before { content: attr(data-label); display: block; font: 400 12px/16px var(--sans); color: var(--soft); }
    table.cmp tr.fold { display: block; } table.cmp tr.fold td { display: block; }
  }
</style>
