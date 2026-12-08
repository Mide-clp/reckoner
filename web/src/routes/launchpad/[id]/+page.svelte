<!-- One launchpad in depth: the sentence, its tiles, a row of section links, then one section a question. A section
     with nothing sound to show is left out, never shown empty or in part. -->
<script lang="ts">
  import Follow from '#lib/components/Follow.svelte';
  import Credit from '#lib/components/Credit.svelte';
  import Help from '#lib/components/Help.svelte';
  import NotFound from '#lib/components/NotFound.svelte';
  import { page } from '$app/state';
  import { goto } from '$app/navigation';
  import { NotFound as Missing, padList, padPage, type PadList, type PadPage, type PadShare, type PadBigToken } from '#lib/api';
  import { chgSay, n, pct, usd, longDate } from '#lib/format';
  import { APP } from '#lib/copy/app';
  import { kOfN, pad as W, rangeSay, shareSay, underSay } from '#lib/copy/pad';
  import { shell } from '#lib/copy/shell';

  const id = $derived(page.params.id ?? '');
  let d = $state<PadPage | null>(null);
  let list = $state<PadList | null>(null);
  let phase = $state<'load' | 'ok' | 'missing' | 'failed'>('load');
  let floor = $state<'1k' | '5k' | '25k'>('5k');
  let allLatest = $state(false);
  let allBig = $state(false);
  // the biggest tokens: 5 on a phone, 10 on a desk, then Show all
  let few = $state(10);
  $effect(() => { const m = matchMedia('(min-width: 768px)'); const set = () => (few = m.matches ? 10 : 5); set(); m.addEventListener('change', set); return () => m.removeEventListener('change', set); });
  let tries = $state(0);

  $effect(() => {
    void tries;
    const want = id;
    phase = 'load'; d = null; allLatest = false; allBig = false;
    padPage(want).then((x) => { if (want === id) { d = x; phase = 'ok'; } })
      .catch((e) => { if (want === id) phase = e instanceof Missing ? 'missing' : 'failed'; });
    if (!list) padList().then((x) => (list = x)).catch(() => {});
  });

  const AGES = ['1h', '6h', '24h', '3d', '7d'];
  const LINE = { '1k': 1000, '5k': 5000, '25k': 25000 };
  const at = (rows: PadShare[] | undefined, age: string) => rows?.find((r) => r.age === age) ?? null;

  const v = $derived.by(() => {
    if (!d) return null;
    const quiet = d.launches < d.min;
    const day1 = at(d.trading['5k'], '24h');
    const counted = d.days.filter((x) => x.n != null) as { day: string; n: number }[];
    const power = (d.facts ?? []).filter((f) => f.id === 'mint' || f.id === 'freeze');
    const mins = Math.max(0, ...(d.moved?.minutes_hist ?? [0]));
    const sections = quiet ? ['latest', 'counted'] : ['trading', ...(d.moved ? ['moved'] : []), ...(d.big ? ['big'] : []), ...(d.best ? ['best'] : []), ...(d.week ? ['week'] : []), ...(d.trending ? ['trending'] : []), ...(d.facts?.length ? ['safety'] : []), ...(d.creators ? ['creators'] : []), 'latest', 'counted'];
    return { quiet, day1, counted, last: counted.at(-1) ?? null, lo: Math.min(...counted.map((x) => x.n)), hi: Math.max(...counted.map((x) => x.n)),
      power: power.length === 2 ? Math.max(...power.map((f) => f.share.k)) : null, mins, sections: sections as (keyof typeof W.links)[] };
  });

  // the chart: this launchpad in ink with its band, all launchpads dashed behind
  const CW = 560, CH = 250, L = 44, R = 16, T = 16, B = 34;
  const chart = $derived.by(() => {
    if (!d) return null;
    const mine = AGES.map((a) => at(d!.trading[floor], a)), all = AGES.map((a) => at(d!.trading_all[floor], a));
    const top = Math.max(0.01, ...mine.map((r) => r?.hi ?? r?.value ?? 0), ...all.map((r) => r?.value ?? 0)) * 1.15;
    const x = (i: number) => L + (i * (CW - L - R)) / (AGES.length - 1), y = (s: number) => T + (1 - s / top) * (CH - T - B);
    const pts = mine.map((r, i) => (r?.value == null ? null : { x: x(i), y: y(r.value), lo: y(r.lo ?? r.value), hi: y(r.hi ?? r.value), say: r.k === 0 ? 'None' : pct(r.value) }));
    const ok = pts.filter((p) => p != null);
    const line = ok.map((p, i) => `${i ? 'L' : 'M'}${p.x.toFixed(1)} ${p.y.toFixed(1)}`).join(' ');
    const band = ok.length > 1 ? ok.map((p, i) => `${i ? 'L' : 'M'}${p.x.toFixed(1)} ${p.hi.toFixed(1)}`).join(' ') + ok.slice().reverse().map((p) => `L${p.x.toFixed(1)} ${p.lo.toFixed(1)}`).join(' ') + 'Z' : '';
    const allLine = all.map((r, i) => (r?.value == null ? null : { x: x(i), y: y(r.value) })).filter((p) => p != null).map((p, i) => `${i ? 'L' : 'M'}${p.x.toFixed(1)} ${p.y.toFixed(1)}`).join(' ');
    const ticks = [0, top / 2, top].map((s) => ({ y: y(s), say: s === 0 ? '0%' : pct(s) }));
    return { mine, all, pts, line, band, allLine, ticks, x };
  });

  const ago = (iso: string) => W.latest.ago(Math.max(0, Math.round((Date.parse(d!.as_of) - Date.parse(iso)) / 60000)));
  function pick(e: Event) { const to = (e.currentTarget as HTMLSelectElement).value; if (to && to !== id) goto(`/launchpad/${to}`); }
</script>

<svelte:head><title>{d ? W.title(d.name) : `Launchpad · ${APP}`}</title></svelte:head>

{#snippet side(h: string, rows: PadBigToken[])}
  <div>
    <h3>{h}</h3>
    {#if !rows.length}<p class="lead">{W.week.noneSide}</p>
    {:else}
      <ul class="movers">
        {#each rows as t (t.url)}
          <li><a href={t.url} target="_blank" rel="noopener noreferrer">{t.symbol || t.name}<span class="sr-only"> (opens in a new tab)</span></a>
            <span class="mv" class:dn={(t.change ?? 0) < 0}><span aria-hidden="true">{(t.change ?? 0) >= 0 ? '↑' : '↓'}</span> {W.week.say(t.change ?? 0)}</span>
            <span class="soft">{W.week.worth(t.worth)}</span></li>
        {/each}
      </ul>
    {/if}
  </div>
{/snippet}

{#snippet tile(label: string, key: string, s: PadShare | null | undefined)}
  <div class="tile">
    <span class="tl">{label}<Help {key} {label} /></span>
    {#if !s}<b class="few">{W.tiles.few}</b>
    {:else if s.value == null}<b class="few">{W.tiles.few}</b><small>{W.tiles.soFar(s.n)}</small>
    {:else}<b>{shareSay(s)}</b><small>{rangeSay(s)}</small><small>{kOfN(s)}</small>{/if}
  </div>
{/snippet}

{#if phase === 'failed'}
  <section class="err"><h1>{shell.errorLine}</h1><p><button class="btn quiet" onclick={() => tries++}>{shell.tryAgain}</button></p></section>
{:else if phase === 'missing'}
  <NotFound what="launchpad" />
{:else if !d || !v}
  <section class="hb solo" aria-busy="true"><p role="status">{shell.loading}</p><div class="sk sk-h"></div><div class="sk sk-h short"></div><div class="sk sk-chart"></div></section>
{:else}
  <section class="hb solo top" aria-labelledby="verdict">
    <p class="crumb">
      <a href="/launchpads">{W.crumb}</a><span aria-hidden="true">›</span>
      {#if list}
        <select aria-label={W.pick} onchange={pick} value={id}>
          {#each list.launchpads.filter((p) => p.id !== 'all' && !p.parent) as p (p.id)}
            <option value={p.id}>{p.name}</option>
            {#each list.launchpads.filter((c) => c.parent === p.id) as c (c.id)}<option value={c.id}>&nbsp;&nbsp;&nbsp;{c.name}</option>{/each}
          {/each}
        </select>
      {:else}<span>{d.name}</span>{/if}
      <Follow kind="launchpad" id={d.id} name={d.name} />
    </p>
    {#if v.quiet}
      <h1 id="verdict">{W.quiet.h1(d.name, d.launches, d.since)}</h1>
    {:else}
      <h1 id="verdict">{v.day1 ? W.h1(d.name, v.day1) : ''}
        <span>{d.moved ? W.moved(d.moved.share) : ''} {v.power != null ? W.power(v.power) : ''}</span></h1>
    {/if}
    {#if d.what}<p class="def">{d.what}</p>{/if}
    <p class="facts">
      {#if d.site}<a href={d.site} target="_blank" rel="noopener noreferrer">{W.site}<span class="sr-only"> (opens in a new tab)</span></a>{/if}
      <span class="tick"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="m3 8 3.5 3.5L13 5" /></svg>{W.every}</span>
      <span>{W.since(d.since)}</span>
      {#if d.parent}<a href={`/launchpad/${d.parent.id}`}>{W.through(d.parent.name)}</a>{/if}
    </p>
  </section>

  {#if v.quiet}
    <p class="box">{W.quiet.box(d.launches)}</p>
  {:else}
    <div class="tiles">
      <div class="tile">
        <span class="tl">{W.tiles.day}<Help key="pad-day" label={W.tiles.day} /></span>
        {#if v.last}<b>{n(v.last.n)}</b><small>{W.tiles.dayOf(v.last.day)}</small>{#if v.counted.length > 1}<small>{W.tiles.dayRange(v.lo, v.hi)}</small>{/if}
        {:else if d.first_count_on}<b class="few">{W.tiles.firstOn(d.first_count_on)}</b>
        {:else}<b class="few">{W.tiles.few}</b>{/if}
      </div>
      {#if d.moved}{@render tile(W.tiles.moved, 'pad-moved', d.moved.share)}{/if}
      {@render tile(W.tiles.trading, 'pad-trading', v.day1)}
      {#if d.big}
        <div class="tile">
          <span class="tl">{W.tiles.big}<Help key="pad-big-tile" label={W.tiles.big} /></span>
          <b>{d.big.over_14m === 0 ? 'None' : n(d.big.over_14m)}</b><small>{W.tiles.bigOf(d.big.day)}</small>{#if d.big.over_14m > 0}<small><a href="#big">{W.tiles.bigGo}</a></small>{/if}
        </div>
      {/if}
    </div>
  {/if}

  <nav class="links" aria-label={d.name}>
    {#each v.sections as s (s)}<a href={`#${s}`}>{W.links[s]}</a>{/each}
  </nav>

  {#if !v.quiet && chart}
    <section class="sec" id="trading" aria-labelledby="trading-h">
      <div class="sec-head"><h2 id="trading-h">{W.trading.h}<Help key="pad-ages" label={W.trading.h} /></h2>
        <div class="seg" role="group" aria-label={W.trading.floor}>
          <span>{W.trading.floor}</span>
          {#each ['1k', '5k', '25k'] as const as f (f)}<button type="button" aria-pressed={floor === f} onclick={() => (floor = f)}>{W.trading.floors[f]}</button>{/each}
        </div>
      </div>
      <div class="two">
        <figure class="card">
          <svg viewBox="0 0 {CW} {CH}" role="img" aria-label={W.trading.aria(d.name)}>
            {#each chart.ticks as t (t.y)}<line class="grid" x1={L} x2={CW - R} y1={t.y} y2={t.y} /><text class="ax" x={L - 8} y={t.y + 4} text-anchor="end">{t.say}</text>{/each}
            {#each AGES as a, i (a)}<text class="ax" class:due={chart.mine[i]?.value == null} x={chart.x(i)} y={CH - 12} text-anchor={i === 0 ? 'start' : i === AGES.length - 1 ? 'end' : 'middle'}>{W.ages[a]}</text>{/each}
            {#if chart.band}<path class="band" d={chart.band} />{/if}
            {#if chart.allLine}<path class="all" d={chart.allLine} />{/if}
            {#if chart.line}<path class="mine" d={chart.line} />{/if}
            {#each chart.pts as p, i (i)}{#if p}<circle class="pt" cx={p.x} cy={p.y} r="4" /><text class="lab" x={p.x} y={p.y - 10} text-anchor={i === 0 ? 'start' : i === AGES.length - 1 ? 'end' : 'middle'}>{p.say}</text>{/if}{/each}
          </svg>
          <figcaption class="key"><span><i class="k-mine"></i>{W.trading.key(d.name)}</span><span><i class="k-band"></i>{W.trading.keyBandOf(d.name)}<Help key="range" label={W.trading.keyBandOf(d.name)} /></span><span><i class="k-all"></i>{W.trading.keyAll}<Help key="avg-pads" label={W.trading.keyAll} /></span></figcaption>
        </figure>
        <div class="scrollx">
          <table class="t">
            <thead><tr>
              <th scope="col">{W.trading.cols.age}</th>
              <th scope="col" class="r">{W.trading.cols.share}<Help key="still-age" label={W.trading.cols.share} tabbable={false} /></th>
              <th scope="col" class="r">{W.trading.cols.range}<Help key="pad-range" label={W.trading.cols.range} tabbable={false} /></th>
              <th scope="col" class="r">{W.trading.cols.n}<Help key="pad-old" label={W.trading.cols.n} tabbable={false} /></th>
              <th scope="col" class="r">{W.trading.cols.all}<Help key="pad-all" label={W.trading.cols.all} tabbable={false} /></th>
            </tr></thead>
            <tbody>
              {#each d.trading[floor] as r, i (r.age)}
                {@const a = d.trading_all[floor]?.[i]}
                <tr>
                  <td>{W.ages[r.age ?? ''] ?? r.age}</td>
                  {#if r.value == null && r.first_on}
                    <td class="r soft" colspan="3">{W.tiles.firstOn(r.first_on)}</td>
                  {:else if r.value == null}
                    <td class="r soft" colspan="3">{shareSay(r)}</td>
                  {:else}
                    <td class="r" data-label={W.trading.cols.share}><b>{shareSay(r)}</b></td>
                    <td class="r soft" data-label={W.trading.cols.range}>{pct(r.lo)} to {pct(r.hi)}</td>
                    <td class="r" data-label={W.trading.cols.n} title={kOfN(r)}>{n(r.n)}</td>
                  {/if}
                  <td class="r soft" data-label={W.trading.cols.all}>{a?.value == null ? '' : pct(a.value)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      </div>
      {#if (d.first_pool_usd ?? 0) >= LINE[floor]}<p class="note">† {W.trading.above(d.name, usd(d.first_pool_usd!), W.trading.floors[floor])}</p>{/if}
      <Credit of={['geckoterminal']} />
    </section>

    {#if d.moved}
      {@const m = d.moved}
      <section class="sec" id="moved" aria-labelledby="moved-h">
        <div class="sec-head"><h2 id="moved-h">{W.movedSec.h}<Help key="pad-moved" label={W.movedSec.h} /></h2></div>
        <p class="lead">{W.movedSec.lead(d.name, d.moves_to ?? [])}</p>
        <div class="two">
          <div class="figure"><b>{shareSay(m.share)}</b><small>{rangeSay(m.share)}</small><small>{W.movedSec.of(m.share)}</small></div>
          <div>
            <h3>{W.movedSec.histH}<Help key="pad-hist" label={W.movedSec.histH} /></h3>
            {#if m.timed < d.min}
              <p class="soft">{W.movedSec.few(m.timed)}</p>
            {:else}
              <ul class="bars">
                {#each W.movedSec.bins as b, i (b)}
                  <li><span>{b}</span><span class="bar"><i style:width={`${(100 * m.minutes_hist[i]) / (v.mins || 1)}%`}></i></span><span class="r">{m.minutes_hist[i] === 0 ? 'None' : W.movedSec.tokens(m.minutes_hist[i])}</span></li>
                {/each}
              </ul>
            {/if}
          </div>
        </div>
        {#if (m.share.value ?? 0) > 0.5 && m.timed >= d.min && m.minutes_hist[0] * 2 >= m.timed}<p class="why"><b>{W.movedSec.whyH}</b> {W.movedSec.why(d.name, m.minutes_hist[0], m.timed)}</p>{/if}
        <Credit of={['geckoterminal']} />
      </section>
    {/if}

    {#if d.big}
      {@const b = d.big}
      {@const [k14, w14, k140, w140] = W.big.counts(b.over_14m, b.over_140m)}
      <section class="sec" id="big" aria-labelledby="big-h">
        <div class="sec-head"><h2 id="big-h">{W.big.h}<Help key="pad-big" label={W.big.h} /></h2><span class="meta">{W.big.on(b.day)}</span></div>
        {#if b.over_14m === 0}
          <p class="lead">{W.big.none(d.name)}</p>
        {:else}
          <div class="figs"><p class="figure"><b>{k14}</b><small>{w14}</small></p><p class="figure"><b>{k140}</b><small>{w140}</small></p></div>
          <div class="scrollx">
            <table class="t">
              <thead><tr>
                <th scope="col">{W.big.cols.token}<Help key="col-token" label={W.big.cols.token} tabbable={false} /></th>
                <th scope="col" class="r">{W.big.cols.now}<Help key="col-worth-now" label={W.big.cols.now} tabbable={false} /></th>
                <th scope="col" class="r">{W.big.cols.high}<Help key="col-worth-high" label={W.big.cols.high} tabbable={false} /></th>
                <th scope="col">{W.big.cols.on}<Help key="col-worth-on" label={W.big.cols.on} tabbable={false} /></th>
                <th scope="col" class="r">{W.big.cols.age}<Help key="col-age" label={W.big.cols.age} tabbable={false} /></th>
              </tr></thead>
              <tbody>
                {#each allBig ? b.tokens : b.tokens.slice(0, few) as t (t.url)}
                  <tr>
                    <td><a href={t.url} target="_blank" rel="noopener noreferrer">{t.symbol || t.name}<span class="sr-only"> (opens in a new tab)</span></a><span class="addr">{t.name && t.name !== t.symbol ? `${t.name} · ` : ''}{t.mint ?? ''}</span></td>
                    <td class="r" data-label={W.big.cols.now}>{usd(t.worth)}</td>
                    <td class="r" data-label={W.big.cols.high}>{usd(t.highest)}</td>
                    <td data-label={W.big.cols.on}>{longDate(t.highest_on)}</td>
                    <td class="r" data-label={W.big.cols.age}>{t.born ? W.big.age(Math.floor((Date.parse(b.day) - Date.parse(t.born)) / 86400000)) : ''}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
          {#if !allBig && b.tokens.length > few}<p><button class="btn quiet" onclick={() => (allBig = true)}>{W.big.showAll(b.tokens.length)}</button></p>{/if}
        {/if}
        {#if b.counted_from}
          <h3>{W.big.everH}<Help key="pad-ever" label={W.big.everH} /></h3>
          <p class="lead">{W.big.everFrom(b.counted_from)}</p>
          <div class="figs">{#each b.lines as line, i (line)}<p class="figure"><b>{b.ever[i] === 0 ? 'None' : n(b.ever[i])}</b><small>{W.big.ever(line)}</small></p>{/each}</div>
          {#if b.launched != null && b.new_big != null}<p class="lead">{b.ratio_on ? W.big.ratioOn(b.new_big, b.launched, b.ratio_on) : W.big.ratio(b.new_big, b.launched, b.counted_from)}</p>{/if}
        {/if}
        <p class="note">{W.big.note}</p>
        <Credit of={['coingecko', 'geckoterminal']} />
      </section>
    {/if}

    {#if d.best}
      {@const bs = d.best}
      <section class="sec" id="best" aria-labelledby="best-h">
        <div class="sec-head"><h2 id="best-h">{W.best.h}<Help key="pad-best" label={W.best.h} /></h2></div>
        <p class="lead">{bs.middle != null && bs.top_tenth != null ? W.best.line(bs.middle, bs.top_tenth) : W.best.few(bs.n)} {W.best.when}</p>
        {#if bs.days.length}
          <div class="scrollx">
            <table class="t">
              <thead><tr>
                <th scope="col">{W.best.cols.day}<Help key="col-best-day" label={W.best.cols.day} tabbable={false} /></th>
                <th scope="col" class="r">{W.best.cols.n}<Help key="col-best-n" label={W.best.cols.n} tabbable={false} /></th>
                <th scope="col" class="r">{W.best.cols.mid}<Help key="col-best-mid" label={W.best.cols.mid} tabbable={false} /></th>
                <th scope="col" class="r">{W.best.cols.top}<Help key="col-best-top" label={W.best.cols.top} tabbable={false} /></th>
              </tr></thead>
              <tbody>
                {#each bs.days as x (x.day)}
                  <tr>
                    <td>{longDate(x.day)}</td>
                    <td class="r" data-label={W.best.cols.n}>{n(x.n)}</td>
                    {#if x.middle == null || x.top_tenth == null}<td class="r soft" colspan="2">{W.tiles.few}</td>
                    {:else}<td class="r" class:soft={x.middle < 1.005} data-label={W.best.cols.mid}>{x.middle < 1.005 ? W.best.never : `${x.middle.toFixed(2)}×`}</td><td class="r" class:soft={x.top_tenth < 1.005} data-label={W.best.cols.top}>{x.top_tenth < 1.005 ? W.best.never : `${x.top_tenth.toFixed(2)}×`}</td>{/if}
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
        {#if d.every_launch_from && bs.days.some((x) => x.day < d!.every_launch_from!.slice(0, 10))}<p class="note">{W.best.partDays(d.every_launch_from)}</p>{/if}
        <Credit of={['geckoterminal']} />
      </section>
    {/if}

    {#if d.week}
      {@const wk = d.week}
      <section class="sec" id="week" aria-labelledby="week-h">
        <div class="sec-head"><h2 id="week-h">{W.week.h}<Help key="pad-week" label={W.week.h} /></h2></div>
        {#if wk.first_on}
          <p class="lead">{W.week.first(wk.first_on)}</p>
        {:else if !wk.up?.length && !wk.down?.length}
          <p class="lead">{W.week.none}</p>
        {:else}
          <div class="two">
            {@render side(W.week.up, wk.up ?? [])}
            {@render side(W.week.down, wk.down ?? [])}
          </div>
        {/if}
        <Credit of={['coingecko', 'geckoterminal']} />
      </section>
    {/if}

    {#if d.trending}
      {@const t = d.trending}
      <section class="sec" id="trending" aria-labelledby="trending-h">
        <div class="sec-head"><h2 id="trending-h">{W.trending.h}<Help key="pad-trend" label={W.trending.h} /></h2></div>
        {#if t.k === 0}
          <p class="lead">{W.trending.none(d.name)}</p>
        {:else}
          <p class="lead">{W.trending.share(d.name, t.k, t.total)}</p>
          <div class="sharebar" aria-hidden="true"><i style:width={`${(100 * t.k) / (t.total || 1)}%`}></i></div>
          <div class="scrollx">
            <table class="t narrow">
              <thead><tr><th scope="col">{W.trending.cols.when}</th><th scope="col" class="r">{W.trending.cols.mine(d.name)}<Help key="list-change" label={W.trending.cols.mine(d.name)} tabbable={false} /></th><th scope="col" class="r">{W.trending.cols.all}<Help key="list-change" label={W.trending.cols.all} tabbable={false} /></th></tr></thead>
              <tbody>
                {#each t.after as a (a.horizon)}
                  <tr>
                    <td>{W.trending.when[a.horizon] ?? a.horizon}</td>
                    <td class="r" class:soft={a.mine.too_few}>{#if a.mine.too_few}{W.trending.few(a.mine.n)}{:else}<b>{chgSay(a.mine.mean)}</b><small>{W.trending.of(a.mine.n)}</small>{/if}</td>
                    <td class="r" class:soft={a.all.too_few}>{#if a.all.too_few}{W.trending.few(a.all.n)}{:else}{chgSay(a.all.mean)}<small>{W.trending.of(a.all.n)}</small>{/if}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
        <Credit of={['geckoterminal']} />
      </section>
    {/if}

    {#if d.facts?.length}
      <section class="sec" id="safety" aria-labelledby="safety-h">
        <div class="sec-head"><h2 id="safety-h">{W.safety.h}<Help key="pad-safety" label={W.safety.h} /></h2></div>
        <p class="lead">{W.safety.lead}</p>
        <div class="scrollx">
          <table class="t">
            <thead><tr><th scope="col">{W.safety.cols.fact}<Help key="pad-fact" label={W.safety.cols.fact} tabbable={false} /></th><th scope="col" class="r">{W.safety.cols.share}</th><th scope="col" class="r">{W.safety.cols.range}<Help key="pad-range" label={W.safety.cols.range} tabbable={false} /></th><th scope="col" class="r">{W.safety.cols.n}</th><th scope="col" class="r">{W.safety.cols.all}<Help key="pad-safety-all" label={W.safety.cols.all} tabbable={false} /></th></tr></thead>
            <tbody>
              {#each d.facts as f (f.id)}
                <tr>
                  <td>{W.safety.facts[f.id] ?? f.id}</td>
                  {#if f.share.value == null}<td class="r soft" colspan="3">{shareSay(f.share)}</td>
                  {:else}<td class="r"><b>{shareSay(f.share)}</b></td><td class="r soft">{f.share.k === 0 ? underSay(f.share.hi ?? 0) : `${pct(f.share.lo)} to ${pct(f.share.hi)}`}</td><td class="r">{kOfN(f.share)}</td>{/if}
                  <td class="r" data-label={W.safety.cols.all}>{f.all ? shareSay(f.all) : ''}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        <Credit of={['solana']} />
      </section>
    {/if}

    {#if d.creators}
      {@const c = d.creators}
      <section class="sec" id="creators" aria-labelledby="creators-h">
        <div class="sec-head"><h2 id="creators-h">{W.creators.h}<Help key="pad-creators" label={W.creators.h} /></h2></div>
        <p class="lead">{W.creators.line(c.repeat, c.wallets, c.from)} {c.repeat > 0 ? W.creators.busiest(c.busiest) : ''}</p>
        {#if c.repeat > 0}
          <ul class="bars">
            {#each W.creators.split as b, i (b)}
              <li><span>{b}</span><span class="bar"><i style:width={`${(100 * c.split[i]) / (Math.max(...c.split) || 1)}%`}></i></span><span class="r">{c.split[i] === 0 ? 'None' : W.creators.creators(c.split[i])}</span></li>
            {/each}
          </ul>
        {/if}
        <p class="note">{W.creators.note}</p>
        <Credit of={['solana']} />
      </section>
    {/if}
  {/if}

  <section class="sec" id="latest" aria-labelledby="latest-h">
    <div class="sec-head"><h2 id="latest-h">{W.latest.h}<Help key="pad-latest" label={W.latest.h} /></h2></div>
    <div class="scrollx">
      <table class="t">
        <thead><tr><th scope="col">{W.latest.cols.token}<Help key="col-token" label={W.latest.cols.token} tabbable={false} /></th><th scope="col">{W.latest.cols.launched}<Help key="col-launched-ago" label={W.latest.cols.launched} tabbable={false} /></th><th scope="col" class="r">{W.latest.cols.holds}<Help key="pad-holds" label={W.latest.cols.holds} tabbable={false} /></th><th scope="col">{W.latest.cols.state}<Help key="pad-state" label={W.latest.cols.state} tabbable={false} /></th></tr></thead>
        <tbody>
          {#each allLatest ? d.latest : d.latest.slice(0, 8) as t (t.url)}
            <tr>
              <td><a href={t.url} target="_blank" rel="noopener noreferrer">{t.symbol || t.name}<span class="sr-only"> (opens in a new tab)</span></a></td>
              <td data-label={W.latest.cols.launched}>{ago(t.launched_at)}</td>
              <td class="r" class:soft={t.pool_usd == null} data-label={W.latest.cols.holds}>{t.pool_usd == null ? (Date.now() - Date.parse(t.launched_at) < 3600000 ? W.latest.firstCheck : W.latest.notYet) : usd(t.pool_usd)}</td>
              <td data-label={W.latest.cols.state}><span class="st {t.state}">
                <svg viewBox="0 0 16 16" aria-hidden="true">{#if t.state === 'open'}<path d="m3 8 3.5 3.5L13 5" />{:else if t.state === 'gone'}<path d="M4 4l8 8M12 4l-8 8" />{:else}<circle cx="8" cy="8" r="4.5" />{/if}</svg>{W.latest.state[t.state] ?? t.state}</span></td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if !allLatest && d.latest.length > 8}<p><button class="btn quiet" onclick={() => (allLatest = true)}>{W.latest.showAll(d.latest.length)}</button></p>{/if}
    <Credit of={['geckoterminal']} />
  </section>

  <section class="sec" id="counted" aria-labelledby="counted-h">
    <div class="sec-head"><h2 id="counted-h" class="small">{W.counted.h}<Help key="pad-counted" label={W.counted.h} /></h2></div>
    <ul class="plain">{#each W.counted.lines as l (l)}<li>{l}</li>{/each}</ul>
    <p><a href="/method">{W.counted.go}</a></p>
  </section>
{/if}

<style>
  .top { padding-bottom: 20px; }
  .crumb { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin: 0 0 14px; font: 400 14px/20px var(--sans); color: var(--soft); }
  .crumb select { font: 500 14px/20px var(--sans); color: var(--ink); background: var(--surface); border: 1px solid var(--border); border-radius: var(--r); padding: 4px 8px; max-width: 60vw; min-width: 0; }
  h1 span { display: block; font-size: 0.62em; line-height: 1.35; margin-top: 10px; letter-spacing: 0; }
  .facts { display: flex; flex-wrap: wrap; gap: 6px 20px; margin: 16px 0 0; font: 400 14px/20px var(--sans); color: var(--soft); }
  .tick { display: inline-flex; align-items: center; gap: 6px; }
  .tick svg, .st svg { width: 14px; height: 14px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
  .box { background: var(--surface-2); border-radius: var(--r-lg); padding: 16px 18px; margin: 8px 0 0; font: 400 15px/22px var(--sans); }
  .tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 12px; }
  .tile { display: flex; flex-direction: column; gap: 2px; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); padding: 14px 16px; min-width: 0; }
  .tile .tl { font: 500 13px/18px var(--sans); color: var(--soft); }
  .tile b, .figure b { font: 500 30px/38px var(--serif); letter-spacing: -0.01em; }
  .tile b.few { font: 500 17px/26px var(--sans); color: var(--soft); letter-spacing: 0; }
  .tile small, .figure small { font: 400 13px/18px var(--sans); color: var(--soft); }
  .figure { display: flex; flex-direction: column; gap: 2px; margin: 0; }
  .figs { display: flex; flex-wrap: wrap; gap: 12px 40px; margin: 0 0 16px; }
  h3 { font: 600 15px/22px var(--sans); margin: 22px 0 6px; }
  .movers { list-style: none; margin: 0; padding: 0; }
  .movers li { display: flex; flex-wrap: wrap; gap: 4px 12px; align-items: baseline; padding: 8px 0; border-top: 1px solid var(--border); font: 400 14px/20px var(--sans); }
  .movers a { font-weight: 600; }
  .mv { font-variant-numeric: tabular-nums; } .mv.dn { color: var(--accent-ink); }
  .soft { color: var(--soft); }
  .addr { display: block; font: 400 12px/16px var(--mono); color: var(--soft); }
  .links { position: sticky; top: var(--bar-h, 60px); z-index: 2; display: flex; gap: 4px 18px; overflow-x: auto; white-space: nowrap; margin: 20px 0 0; padding: 10px 0; background: var(--bg, var(--surface)); border-bottom: 1px solid var(--border); font: 500 14px/20px var(--sans); }
  .links a { color: var(--soft); text-decoration: none; } .links a:hover { color: var(--ink); text-decoration: underline; }
  .sec { scroll-margin-top: 120px; }
  .lead { font: 400 15px/23px var(--sans); color: var(--soft); margin: 0 0 14px; max-width: 46em; }
  .two { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 24px; align-items: start; }
  .card { margin: 0; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); padding: 14px 14px 10px; }
  .card svg { display: block; width: 100%; height: auto; }
  .grid { stroke: var(--border); stroke-width: 1; }
  .ax { font: 400 12px var(--sans); fill: var(--soft); } .ax.due { opacity: 0.55; }
  .band { fill: var(--ink); opacity: 0.08; }
  .mine { fill: none; stroke: var(--ink); stroke-width: 2; stroke-linejoin: round; }
  .all { fill: none; stroke: var(--soft); stroke-width: 1.5; stroke-dasharray: 5 4; }
  .pt { fill: var(--ink); stroke: var(--surface); stroke-width: 2; }
  .lab { font: 600 12px var(--sans); fill: var(--ink); }
  .key { display: flex; flex-wrap: wrap; gap: 4px 16px; margin-top: 6px; font: 400 12px/16px var(--sans); color: var(--soft); }
  .key span { display: inline-flex; align-items: center; gap: 6px; }
  .key i { display: inline-block; width: 18px; }
  .k-mine { border-top: 2px solid var(--ink); } .k-all { border-top: 2px dashed var(--soft); } .k-band { height: 8px; background: var(--ink); opacity: 0.1; }
  .seg { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; font: 400 13px/18px var(--sans); color: var(--soft); }
  .seg button { font: 500 13px/18px var(--sans); color: var(--ink); background: var(--surface); border: 1px solid var(--border); border-radius: 999px; padding: 4px 10px; cursor: pointer; }
  .seg button[aria-pressed='true'] { background: var(--ink); color: var(--surface); border-color: var(--ink); }
  h3 { font: 600 15px/22px var(--sans); margin: 0 0 8px; }
  .bars { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; max-width: 560px; }
  .bars li { display: grid; grid-template-columns: 150px minmax(40px, 1fr) 110px; gap: 10px; align-items: center; font: 400 14px/20px var(--sans); }
  .bar, .sharebar { display: block; height: 10px; background: var(--surface-2); border-radius: 999px; overflow: hidden; }
  .bar i, .sharebar i { display: block; height: 100%; background: var(--ink); border-radius: 999px; min-width: 0; }
  .sharebar { max-width: 560px; margin: 0 0 16px; }
  .r { text-align: right; }
  .soft { color: var(--soft); }
  .addr { display: block; font: 400 12px/16px var(--mono); color: var(--soft); }
  .note { font: 400 13px/18px var(--sans); color: var(--soft); margin: 12px 0 0; }
  table.narrow { max-width: 720px; }
  .st { display: inline-flex; align-items: center; gap: 6px; } .st.gone { color: var(--soft); }
  .plain { margin: 0 0 10px; padding-left: 18px; font: 400 15px/23px var(--sans); max-width: 46em; }
  @media (max-width: 1023px) {
    .two { grid-template-columns: 1fr; }
    .bars li { grid-template-columns: 1fr; gap: 2px; } .bars .r { text-align: left; color: var(--soft); }
  }
  .why { margin: 14px 0 0; padding: 10px 14px; background: var(--accent-soft); border-radius: var(--r); font: 400 14px/20px var(--sans); max-width: 46em; }
</style>
