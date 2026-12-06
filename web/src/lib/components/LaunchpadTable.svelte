<!-- LaunchpadTable: every launchpad's 7 day share for one week of births, on one shared scale,
     with the count each share is based on beside it, half gone by as the span the checks support, and the change
     from the week before. The All launchpads row is weighted by launchpad, so it says "based on N", never k of n.
     Sorting changes the URL in place (?sort, ?dir); a row opens its launchpad without reloading the page. -->
<script lang="ts">
  import { goto, replaceState } from '$app/navigation';
  import { page } from '$app/state';
  import type { LifeTables, Table } from '#lib/api';
  import { halfSpan, pct, n as num } from '#lib/format';
  import { table as W } from '#lib/copy/front';
  import Help from './Help.svelte';

  // age: the age the share column counts; 7 days, or the big number's age while the week still runs
  let { week, prev, current = null, label, age = '7d' }: { week: LifeTables; prev: LifeTables | null; current?: string | null; label: string; age?: string } = $props();

  type Key = 'name' | 'n' | 'v' | 'half' | 'delta';
  const COLS_ALL: { key: Key; first: 'asc' | 'desc'; help: string }[] = [
    { key: 'name', first: 'asc', help: '' },
    { key: 'n', first: 'desc', help: 'tokens-followed' },
    { key: 'v', first: 'desc', help: 'col-still' }, // the age is added where it is drawn
    { key: 'half', first: 'desc', help: 'col-half' },
    { key: 'delta', first: 'desc', help: 'col-change' },
  ];
  // the change from last week shows only once there is a last week
  const COLS = $derived(COLS_ALL.filter((c) => c.key !== 'delta' || !!prev));
  const HALF_ORDER = ['within 1 hour', '1 to 6 hours', '6 hours to 1 day', '1 to 3 days', '3 to 7 days', 'over 7 days'];

  type At = { v: number | null; lo: number | null; hi: number | null; old: number; unchecked: boolean };
  type R = { id: string; name: string; n: number; v: number | null; lo: number | null; hi: number | null; old: number; half: string; prev: number | null; delta: number | null; weighted: boolean; at: Record<string, At> };
  const r7 = (t: Table) => t.rows.find((r) => r.age === age);
  // the ages shown, one column each; the table's own age is drawn on the shared scale, the others as figures
  const AGES = ['1h', '24h', '3d', '7d'];
  const HOURS: Record<string, number> = { '1h': 1, '24h': 24, '3d': 72, '7d': 168 };
  const others = $derived(AGES.filter((a) => a !== age));
  function one(t: Table, p: Table | undefined, name = t.name): R {
    const r = r7(t), pv = p ? (r7(p)?.survival ?? null) : null, v = r?.survival ?? null;
    const at: Record<string, At> = {};
    for (const a of AGES) { const x = t.rows.find((y) => y.age === a); at[a] = { v: x?.survival ?? null, lo: x?.lo ?? null, hi: x?.hi ?? null, old: x?.at_risk ?? 0, unchecked: !!x && !x.at_risk && !x.not_yet && x.unread > 0 }; }
    return { id: t.launchpad, name, n: t.n, v, lo: r?.lo ?? null, hi: r?.hi ?? null, old: r?.at_risk ?? 0, half: halfSpan(t.half_gone_by), prev: pv, delta: v != null && pv != null ? v - pv : null, weighted: t.weighted, at };
  }
  // when an age is first due: the week's first launch plus the age ("5 Dec, 20:00 UTC")
  // (a launchpad added later, whose first token came after that, is "due soon" once that time has passed)
  function dueAt(a: string): string | null {
    const f = Date.parse(week.cohort.first_at ?? (week.cohort.first ?? week.cohort.from) + 'T00:00:00Z');
    if (f + HOURS[a] * 3600e3 < Date.now()) return null;
    const d = new Date(f + HOURS[a] * 3600e3), M = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
    return `${d.getUTCDate()} ${M[d.getUTCMonth()]}, ${String(d.getUTCHours()).padStart(2, '0')}:00 UTC`;
  }
  const delta = $derived(!!prev);
  const rows = $derived(week.tables.map((t) => one(t, prev?.tables.find((x) => x.launchpad === t.launchpad))));
  const all = $derived(one(week.all, prev?.all, W.all));
  const mx = $derived.by(() => {
    const top = Math.max(...rows.concat(all).map((r) => r.v ?? 0));
    return [0.05, 0.1, 0.15, 0.2, 0.3, 0.5, 1].find((s) => s >= top * 1.15) ?? 1;
  });
  const X = (v: number) => Math.max(0, Math.min(100, (100 * v) / mx));

  const q = page.url.searchParams;
  let key = $state<Key>((COLS_ALL.find((c) => c.key === q.get('sort'))?.key) ?? 'v');
  let dir = $state<'asc' | 'desc'>(q.get('dir') === 'asc' ? 'asc' : 'desc');

  const sorted = $derived.by(() => {
    const val = (r: R) => (key === 'name' ? r.name.toLowerCase() : key === 'half' ? (r.half ? HALF_ORDER.indexOf(r.half) : null) : r[key]);
    const known = rows.filter((r) => r.v != null), few = rows.filter((r) => r.v == null);
    known.sort((a, b) => {
      const x = val(a), y = val(b);
      if (x == null) return 1;
      if (y == null) return -1;
      const c = x < y ? -1 : x > y ? 1 : 0;
      return dir === 'asc' ? c : -c;
    });
    few.sort((a, b) => b.n - a.n);
    return { known, few }; // launchpads with a number come first
  });
  // more than three launchpads without a number fold under one line, so the table stays one screen;
  // the launchpad whose page this is always shows
  const FOLD = 3;
  let open = $state(false);
  const folds = $derived(sorted.few.length > FOLD);
  const shown = $derived(folds ? sorted.known.concat(sorted.few.filter((r) => r.id === current)) : sorted.known.concat(sorted.few));
  const folded = $derived(folds ? sorted.few.filter((r) => r.id !== current) : []);
  const span = $derived(4 + others.length + (prev ? 1 : 0) + 1);

  function sortBy(k: Key, d: 'asc' | 'desc') {
    key = k; dir = d;
    const u = new URL(page.url.href);
    u.searchParams.set('sort', k); u.searchParams.set('dir', d);
    replaceState(u, page.state);
  }
  function headClick(c: (typeof COLS_ALL)[number]) { sortBy(c.key, key === c.key ? (dir === 'asc' ? 'desc' : 'asc') : c.first); }
  function rowClick(e: MouseEvent, id: string) {
    if ((e.target as Element).closest('a') || getSelection()?.toString()) return;
    goto(`/launchpad/${id}`);
  }

  function change(r: R) {
    if (r.v == null) return null;
    if (r.prev == null) return { dir: 'none', word: W.noPrev, tip: '' };
    const same = pct(r.v) === pct(r.prev), unclear = !same && r.lo != null && r.hi != null && r.prev >= r.lo && r.prev <= r.hi;
    const d = r.delta ?? 0, dirn = same ? 'same' : unclear ? 'unclear' : d > 0 ? 'up' : 'down';
    const word = dirn === 'same' ? W.same : dirn === 'unclear' ? W.unclear : dirn === 'up' ? W.up(d) : W.down(d);
    return { dir: dirn, word, tip: W.changeTip(pct(r.prev), pct(r.v), unclear) };
  }
  const ticks = $derived([0, mx / 2, mx].map((v, i) => ({ left: i * 50, t: v ? pct(v).replace('.0%', '%') : '0' })));
  const colLabel = (k: Key) => (k === 'v' ? W.colV(age) : W.cols[k]);
</script>

{#snippet arrow(d: string)}
  {#if d === 'up'}<svg viewBox="0 0 12 12" aria-hidden="true"><path d="M6 10V2.5M2.8 5.5 6 2.3l3.2 3.2" /></svg>
  {:else if d === 'down'}<svg viewBox="0 0 12 12" aria-hidden="true"><path d="M6 2v7.5M2.8 6.5 6 9.7l3.2-3.2" /></svg>
  {:else if d === 'same'}<svg viewBox="0 0 12 12" aria-hidden="true"><path d="M2.5 4.5h7M2.5 7.5h7" /></svg>{/if}
{/snippet}

{#snippet ageCell(x: At, a: string)}
  <td class="num pt-age" data-age={a} data-i={others.indexOf(a) + 1}>
    {#if x.v != null}<b>{pct(x.v)}</b>{#if x.lo != null && x.hi != null}<small>{pct(x.lo)} to {pct(x.hi)}</small>{/if}<small>{W.from(x.old)}</small>
    {:else if x.old > 0}<small>{W.fewShort(x.old)}</small>
    {:else if x.unchecked}<small>{W.unchecked}</small>
    {:else}{@const when = dueAt(a)}<small class="due">{when ? W.due(when) : W.dueSoon}</small>{/if}
  </td>
{/snippet}

{#snippet row(r: R, foot: boolean)}
  {@const ch = change(r)}
  {@const here = r.id === current}
  <tr class:pt-few={r.v == null} class:pt-all={foot} aria-current={here ? 'true' : undefined} onclick={foot ? undefined : (e) => rowClick(e, r.id)}>
    <th scope="row">
      {#if foot}{r.name}<Help key="weighted" label={W.all} />{:else}<a class="pt-name" href={`/launchpad/${r.id}`} aria-current={here ? 'page' : undefined}>{r.name}</a>{#if here}<span class="pt-here"><Help key="this-page" label={W.pinnedHere}>{W.pinnedHere}</Help></span>{/if}{/if}
    </th>
    <td class="num pt-n">{num(r.n)}</td>
    {#each others.filter((a) => HOURS[a] < HOURS[age]) as a (a)}{@render ageCell(r.at[a], a)}{/each}
    {#if r.v == null}
      <td class="pt-why">{r.old ? W.tooFew(r.old, r.n, age) : W.tooYoung(r.n, age)}</td>
      {#each others.filter((a) => HOURS[a] > HOURS[age]) as a (a)}{@render ageCell(r.at[a], a)}{/each}
      <td class="num pt-half"></td>
      {#if delta}<td class="num pt-d"></td>{/if}
    {:else}
      <td class="pt-svc">
        <div class="pt-sv" title={W.svTip(pct(r.v), W.base(r.old, age), pct(r.lo), pct(r.hi), r.old < 150, age)}>
          <span class="pt-track">
            {#if r.lo != null && r.hi != null}<i class="pt-rg" class:open={r.hi > mx} style:left="{X(r.lo)}%" style:width="{(X(Math.min(r.hi, mx)) - X(r.lo)).toFixed(2)}%"></i>{/if}
            <i class="pt-fill" style:width="{X(r.v)}%"></i>
            {#if !foot && all.v != null}<i class="pt-avg" style:left="{X(all.v)}%"></i>{/if}
          </span>
          <b class="pt-pct">{pct(r.v)}</b>
        </div>
        <span class="pt-base">{W.base(r.old, age)}</span>
      </td>
      {#each others.filter((a) => HOURS[a] > HOURS[age]) as a (a)}{@render ageCell(r.at[a], a)}{/each}
      <td class="num pt-half">{r.half}</td>
      {#if delta}<td class="num pt-d">{#if ch}<span class="pt-ch {ch.dir}" title={ch.tip || undefined}>{@render arrow(ch.dir)}{ch.word}</span>{#if ch.tip}<span class="vh">. {ch.tip}</span>{/if}{/if}</td>{/if}
    {/if}
    <td class="pt-go" aria-hidden="true">{foot ? '' : '›'}</td>
  </tr>
{/snippet}

{#snippet ageHead(a: string)}
  <th scope="col" class="num pt-agh"><span>{W.colAge(a)}<Help key={`col-still-${a}`} label={W.colAge(a)} tabbable={false} /></span></th>
{/snippet}

<div class="pt-wrap">
  <div class="pt-tools">
    <label class="pt-sortsel"><span>{W.sortBy}</span>
      <select aria-label={W.sortLabel} value={`${key}:${dir}`} onchange={(e) => { const [k, d] = (e.currentTarget as HTMLSelectElement).value.split(':'); sortBy(k as Key, d as 'asc' | 'desc'); }}>
        {#each COLS as c (c.key)}
          {#each [c.first, c.first === 'asc' ? 'desc' : 'asc'] as d (d)}
            <option value={`${c.key}:${d}`}>{colLabel(c.key)}, {d === 'asc' ? W.asc(c.key) : W.desc(c.key)}</option>
          {/each}
        {/each}
      </select>
    </label>
  </div>
  <table class="pt">
    <caption class="vh">{W.caption(label, colLabel(key), dir)}</caption>
    <colgroup><col class="c-name" style:width="15%" /><col class="c-n" style:width="9%" />{#each others.filter((a) => HOURS[a] < HOURS[age]) as a (a)}<col style:width="10%" />{/each}<col class="c-v" style:width="25%" />{#each others.filter((a) => HOURS[a] > HOURS[age]) as a (a)}<col style:width="10%" />{/each}<col class="c-half" style:width="12%" />{#if delta}<col class="c-d" style:width="12%" />{/if}<col class="c-go" /></colgroup>
    <thead>
      <tr>
        {#each COLS as c (c.key)}
          {#if c.key === 'v'}{#each others.filter((a) => HOURS[a] < HOURS[age]) as a (a)}{@render ageHead(a)}{/each}{/if}
          {#if c.key === 'half'}{#each others.filter((a) => HOURS[a] > HOURS[age]) as a (a)}{@render ageHead(a)}{/each}{/if}
          <th scope="col" class:num={c.key !== 'v' && c.key !== 'name'} class:pt-svh={c.key === 'v'} aria-sort={key === c.key ? (dir === 'asc' ? 'ascending' : 'descending') : 'none'}>
            <button type="button" class:on={key === c.key} onclick={() => headClick(c)}>{colLabel(c.key)}{#if key === c.key}<svg class="pt-chev on" viewBox="0 0 16 16" aria-hidden="true">{#if dir === 'desc'}<path d="M8 3.5v9M4.5 9 8 12.5 11.5 9" />{:else}<path d="M8 12.5v-9M4.5 7 8 3.5 11.5 7" />{/if}</svg>{:else}<svg class="pt-chev" viewBox="0 0 16 16" aria-hidden="true"><path d="M5 6.5 8 3.5l3 3M5 9.5l3 3 3-3" /></svg>{/if}</button>{#if c.help}<Help key={c.key === 'v' ? `col-still-${age}` : c.help} label={colLabel(c.key)} tabbable={false} />{/if}
            {#if c.key === 'v'}<span class="pt-axis" aria-hidden="true">{#each ticks as t (t.left)}<span style:left="{t.left}%">{t.t}</span>{/each}</span>{/if}
          </th>
        {/each}
        <th class="pt-go" aria-hidden="true"></th>
      </tr>
    </thead>
    <tbody>
      {#each shown as r (r.id)}{@render row(r, false)}{/each}
      {#if folded.length}
        <tr class="pt-fold"><td colspan={span}><button type="button" aria-expanded={open} onclick={() => (open = !open)}>{open ? W.foldHide(folded.length) : W.foldShow(folded.length)}</button></td></tr>
        {#if open}{#each folded as r (r.id)}{@render row(r, false)}{/each}{/if}
      {/if}
    </tbody>
    <tfoot>{@render row(all, true)}</tfoot>
  </table>
  <p class="pt-key">
    {#if all.v != null}<span><i class="k-avg"></i>{W.keyAll(pct(all.v))}<Help key="avg" label={W.keyAll(pct(all.v))} side="bottom" /></span>{/if}
    <span><i class="k-rg"></i>{W.keyRange}<Help key="range" label={W.keyRange} side="bottom" /></span>
    <span>{W.keyWhat(label)}</span>
  </p>
</div>

<style>
  .pt-wrap { overflow-x: auto; }
  .pt-wrap :global(.pt) { min-width: 980px; }
  .pt-age b { display: block; font-weight: 600; color: var(--ink); }
  .pt-age small { display: block; font: 400 12px/16px var(--sans); color: var(--soft); }
  .pt-age small.due { min-width: 6em; }
  @media (max-width: 760px) {
    .pt-wrap :global(.pt) { min-width: 0; }
    .pt-wrap :global(.pt tr) { grid-template-columns: repeat(3, minmax(0, 1fr)); grid-template-areas: "name name go" "sv sv sv" "a1 a2 a3" "n half half" "d d d"; }
    .pt-wrap :global(.pt tr.pt-fold) { display: block; padding: 0; }
    .pt-wrap :global(.pt tr > td.pt-n) { grid-area: n; }
    .pt-wrap :global(.pt tr > td.pt-half) { grid-area: half; }
    .pt-wrap :global(.pt tr > td.pt-d) { grid-area: d; justify-self: start; }
    .pt-wrap :global(.pt tr > td.pt-age) { text-align: left; }
    .pt-wrap :global(.pt tr > td.pt-age[data-i="1"]) { grid-area: a1; } .pt-wrap :global(.pt tr > td.pt-age[data-i="2"]) { grid-area: a2; } .pt-wrap :global(.pt tr > td.pt-age[data-i="3"]) { grid-area: a3; }
    .pt-wrap :global(.pt tr > td.pt-age::before) { display: block; font: 500 12px/16px var(--sans); color: var(--soft); }
    .pt-wrap :global(.pt tr > td.pt-age[data-age="1h"]::before) { content: "After 1 hour"; }
    .pt-wrap :global(.pt tr > td.pt-age[data-age="24h"]::before) { content: "After 1 day"; }
    .pt-wrap :global(.pt tr > td.pt-age[data-age="3d"]::before) { content: "After 3 days"; }
    .pt-wrap :global(.pt tr > td.pt-age[data-age="7d"]::before) { content: "After 7 days"; }
  }
  .pt-agh span { display: flex; justify-content: flex-end; align-items: center; gap: 2px; padding: 10px 12px; }
</style>
