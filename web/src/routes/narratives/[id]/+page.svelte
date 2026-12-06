<!-- One narrative. The fixed sentence, its coins
     against Bitcoin since it was named, the 7-day result, its warning signs with the reading on the day and the latest,
     and the coins it had that day. Reads GET /api/narratives/named. Not drawn yet: the looking-back line and sharing. -->
<script lang="ts">
  import Follow from '#lib/components/Follow.svelte';
  import Credit from '#lib/components/Credit.svelte';
  import NotFound from '#lib/components/NotFound.svelte';
  import { page } from '$app/state';
  import { named, type NamedList } from '#lib/api';
  import { chg, chgSay, date, longDate, n, price, usd } from '#lib/format';
  import { APP } from '#lib/copy/app';
  import { narratives as T, signText, signValue } from '#lib/copy/narratives';
  import Help from '#lib/components/Help.svelte';
  import Stage from '#lib/components/Stage.svelte';
  import ShareCard from '#lib/components/ShareCard.svelte';
  import { shell } from '#lib/copy/shell';

  let data = $state<NamedList | null>(null);
  let failed = $state(false);
  function load() {
    failed = false;
    named().then((d) => (data = d)).catch(() => (failed = true));
  }
  load();

  const id = $derived(Number(page.params.id));
  const x = $derived(data?.named.find((c) => c.id === id) ?? null);
  const today = new Date().toISOString().slice(0, 10);
  const age = $derived(x ? Math.round((Date.parse(today) - Date.parse(x.named_on)) / 864e5) : 0);
  const due7 = $derived(x ? new Date(Date.parse(x.named_on) + 7 * 864e5).toISOString().slice(0, 10) : '');
  const d7 = $derived(x?.since_series.find((p) => p.day === due7)?.v ?? null);
  const hits = $derived(x ? x.warning_signs.filter((s) => s.hit).length : 0);
  const moved = $derived(!!x && x.since_series.length > 1 && x.since != null);

  // the line: its coins against Bitcoin since the naming, 0 is Bitcoin; 7 days and each hit sign marked
  let w = $state(900);
  const chart = $derived.by(() => {
    if (!x || (x.since_series.length < 2 && x.looking_back.length < 2)) return null;
    const phone = w < 600, h = phone ? 240 : 290, L = 56, R = 20, Tp = 30, B = 30;
    const s = x.since_series, vs = s.map((p) => p.v), bk = x.looking_back.map((p) => p.v);
    const lo = Math.min(-0.05, ...vs, ...bk) - 0.02, hi = Math.max(0.05, ...vs, ...bk) + 0.03;
    // the looking-back line in the left third, apart from what happened after the naming
    const xc = bk.length > 1 ? L + (w - L - R) * (phone ? 0.3 : 0.34) : L;
    const xb = (i: number) => L + (xc - 12 - L) * i / (bk.length - 1);
    // the days after the naming sit on a scale of at least 30 days, so one day is never drawn as wide as the looking back
    const span = Math.max(30, s.length - 1);
    const xi = (i: number) => xc + (w - R - xc) * i / span, y = (v: number) => Tp + (h - Tp - B) * (1 - (v - lo) / (hi - lo));
    const step = hi - lo <= 0.6 ? 0.1 : hi - lo <= 1.2 ? 0.2 : 0.5;
    const ticks: number[] = [];
    for (let t = Math.ceil(lo / step) * step; t <= hi; t += step) ticks.push(+t.toFixed(2));
    const line = 'M' + vs.map((v, i) => `${xi(i).toFixed(1)} ${y(v).toFixed(1)}`).join('L');
    const back = bk.length > 1 ? 'M' + bk.map((v, i) => `${xb(i).toFixed(1)} ${y(v).toFixed(1)}`).join('L') : '';
    const at = (d: string) => s.findIndex((p) => p.day === d);
    const breaks = x.warning_signs.map((c) => (c.hit_on ? at(c.hit_on) : -1)).filter((i) => i >= 0);
    return { h, L, R, Tp, B, ticks, y, line, back, xc, backFrom: x.looking_back[0]?.day, area: s.length > 2 ? `${line}L${xi(s.length - 1)} ${y(0)}L${xi(0)} ${y(0)}Z` : '', x0: xi(0), xn: xi(span), span, xl: xi(s.length - 1), k7: at(due7), xi, vs, s, breaks, phone, first: breaks.length ? Math.min(...breaks) : -1 };
  });
</script>

<svelte:head><title>{x?.name ?? T.title} · {APP}</title></svelte:head>

{#if failed}
  <section class="err"><h1>{T.error}</h1><p><button class="btn quiet" onclick={load}>{T.tryAgain}</button></p></section>
{:else if !data}
  <section class="hb solo" aria-busy="true"><p role="status">{T.loading}</p><div class="sk sk-h"></div></section>
{:else if !x}
  <NotFound what="narrative" />
{:else}
  <section class="hb solo" aria-labelledby="verdict">
    <p class="promise"><a href="/narratives">{T.title}</a> · {x.name}</p>
    <h1 id="verdict">
      {moved ? T.one.headline(x.name, longDate(x.named_on), chgSay(x.since ?? 0)) : T.one.headlineToday(x.name)}
      <span>{T.one.sub(hits, x.warning_signs.length, x.stage_now)}</span>
    </h1>
    {#if data.bitcoin}
      {@const b = data.bitcoin}
      <p class="btcline"><svg viewBox="0 0 16 16" aria-hidden="true"><path d={b.change_30d < 0 ? 'M3 5L8 11L13 5' : 'M3 11L8 5L13 11'} /></svg><span>{T.btc(b.change_30d < 0, Math.abs(b.change_30d), b.from, b.to)}</span></p>
    {/if}
    <p class="who"><Stage stage={x.stage_now} /><span>{T.one.namedBy}</span></p>
    <p style="margin: 12px 0 0"><Follow kind="narrative" id={String(x.id)} name={x.name} /></p>
  </section>

  <section class="chart" aria-labelledby="ch-h">
    <div class="top"><h2 id="ch-h">{T.one.chartH}<Help key="narr-since" label={T.one.chartH} /></h2><span class="meta">{age === 0 ? T.one.chartMetaToday(x.coins.length) : T.one.chartMeta(date(x.named_on), date(x.since_series.at(-1)?.day ?? today), x.coins.length)}</span></div>
    <div bind:clientWidth={w}>
      {#if chart}
        {@const c = chart}
        <svg viewBox="0 0 {w} {c.h}" width={w} height={c.h} role="img" aria-label={T.one.chartAria(x.since_series.length > 1 ? chg(x.since) : null, !!c.back)}>
          {#each c.ticks as t (t)}
            <line x1={c.L} x2={w - c.R} y1={c.y(t)} y2={c.y(t)} class={t === 0 ? 'bl-zero' : 'bl-grid'} />
            <text x={c.L - 8} y={c.y(t) + 4} text-anchor="end" class="bl-ax">{t === 0 ? T.one.zero : chg(t).replace('.0%', '%')}</text>
          {/each}
          {#if c.back}<path d={c.back} class="bl-back" /><text x={c.xc - 16} y={c.Tp - 12} text-anchor="end" class="bl-back-lab">{c.phone ? T.one.backShort : T.one.back90}</text>{/if}
          {#if c.area}<path d={c.area} class="bl-area" /><path d={c.line} class="bl-line" />{/if}
          <line x1={c.x0} x2={c.x0} y1={c.Tp - 8} y2={c.h - c.B} class="bl-call" /><text x={c.x0 + 6} y={c.Tp - 12} class="bl-call-lab">{T.one.namedMark(date(x.named_on))}</text>
          {#if !c.area && c.s.length > 1}<circle cx={c.xl} cy={c.y(c.vs[c.vs.length - 1])} r="4" class="bl-mark" /><text x={c.xl + 10} y={c.y(c.vs[c.vs.length - 1]) + 4} class="bl-call-lab">{c.phone ? T.one.dotShort(chg(c.vs[c.vs.length - 1]), c.s.length - 1) : T.one.dot(chg(c.vs[c.vs.length - 1]), c.s.length - 1)}</text>{/if}
          {#if c.area && c.k7 >= 0}<circle cx={c.xi(c.k7)} cy={c.y(c.vs[c.k7])} r="5" class="bl-mark" />{/if}
          {#each c.breaks as k (k)}<line x1={c.xi(k)} x2={c.xi(k)} y1={c.h - c.B - 10} y2={c.h - c.B} class="bl-break" />{/each}
          {#if c.first >= 0}
            {@const right = c.xi(c.first) > w * 0.6}
            <text x={right ? c.xi(c.first) - 6 : c.xi(c.first) + 6} y={c.h - c.B - 14} text-anchor={right ? 'end' : 'start'} class="bl-call-lab">{c.phone ? T.one.signHitShort : T.one.signHit}</text>
          {/if}
          {#if c.xn - c.L >= 80 || !c.phone}<text x={c.L} y={c.h - 8} class="bl-ax">{date(c.backFrom ?? c.s[0].day)}</text>{/if}<text x={c.xn} y={c.h - 8} text-anchor="end" class="bl-ax">{c.span === 30 ? T.one.span30 : date(c.s[c.s.length - 1].day)}</text>
        </svg>
        {#if x.since_series.length < 2}<p class="wait">{T.one.chartWait}</p>{/if}
        {#if c.back}<p class="backnote"><svg width="22" height="8" aria-hidden="true"><path d="M1 4H21" class="bl-back" /></svg>{T.one.backNote}</p>{/if}
      {:else}
        <p class="wait">{T.one.chartWait}</p>
      {/if}
    </div>
    <p class="sent">{d7 != null ? T.one.d7(chgSay(d7)) : T.one.d7Due(age, longDate(due7))}</p>
    <p class="src">{T.one.src}</p>
    <Credit of={['coingecko']} words="price" />
  </section>

  <section class="after" aria-label={T.one.fig7}>
    <div><b>{#if d7 != null}{chg(d7)}{:else}<span class="nyet">{T.notYet}</span>{/if}</b><span>{d7 != null ? T.one.fig7 : `${T.one.fig7}. ${T.one.due(date(due7))}`}</span></div>
    <div><b>{#if moved}{chg(x.since)}{:else}<span class="nyet">{T.notYet}</span>{/if}</b><span>{moved ? T.one.figNow(age) : T.one.firstPrice}</span></div>
    <div><b>{T.of(hits, x.warning_signs.length)}</b><span>{T.one.figSigns}</span></div>
  </section>

  {#if moved}<section class="sec" aria-label={shell.shareH}><ShareCard kind="narrative" id={x.id} label={shell.shareH} /></section>{/if}

  <section class="sec" aria-labelledby="cd-h">
    <div class="bh"><h2 id="cd-h">{T.one.signsH(hits, x.warning_signs.length)}<Help key="narr-signs" label={T.cols.signs} /></h2><span class="meta">{T.one.signsMeta}</span></div>
    <div class="scrollx">
      <table class="t">
        <thead><tr>
          <th scope="col">{T.one.signCols.sign}<Help key="col-sign" label={T.one.signCols.sign} tabbable={false} /></th>
          <th scope="col">{T.one.signCols.atNaming}<Help key="at-naming" label={T.one.signCols.atNaming} tabbable={false} /></th>
          <th scope="col">{T.one.signCols.latest}<Help key="last-read" label={T.one.signCols.latest} tabbable={false} /></th>
          <th scope="col">{T.one.signCols.hit}<Help key="col-hit" label={T.one.signCols.hit} tabbable={false} /></th>
          <th scope="col">{T.one.signCols.hitOn}<Help key="col-hit-on" label={T.one.signCols.hitOn} tabbable={false} /></th>
        </tr></thead>
        <tbody>
          {#each x.warning_signs as s (s.key)}
            <tr>
              <td>{signText(s.key, s.op, s.threshold)}</td>
              <td data-label={T.one.signCols.atNaming}>{signValue(s.key, s.at_call)}</td>
              <td data-label={T.one.signCols.latest}>{#if s.latest != null}{signValue(s.key, s.latest)}<small>{s.latest_day ? date(s.latest_day) : ''}</small>{:else}<span class="nyet">{T.one.notRead}</span>{/if}</td>
              <td data-label={T.one.signCols.hit}>
                {#if s.hit}<span class="cst broken"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8" /></svg>{T.one.hit}</span>
                {:else}<span class="cst holding"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="m3 8 3.5 3.5L13 5" /></svg>{T.one.notHit}</span>{/if}
              </td>
              <td data-label={T.one.signCols.hitOn} class:nohit={!s.hit_on}>{s.hit_on ? date(s.hit_on) : ''}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="note">{T.one.signsNote}</p>
    <Credit of={['coingecko']} />
  </section>

  <section class="sec" aria-labelledby="mm-h">
    <div class="bh"><h2 id="mm-h">{T.one.coinsH(x.coins.length)}<Help key="narr-coins" label={T.one.coinsH(x.coins.length)} /></h2><span class="meta">{T.one.coinsMeta}</span></div>
    <div class="scrollx">
      <table class="t">
        <thead><tr><th scope="col">{T.one.coinCols.coin}<Help key="col-coin" label={T.one.coinCols.coin} tabbable={false} /></th><th scope="col" class="r">{T.one.coinCols.cap}<Help key="col-cap" label={T.one.coinCols.cap} tabbable={false} /></th><th scope="col" class="r">{T.one.coinCols.price}<Help key="col-price-day" label={T.one.coinCols.price} tabbable={false} /></th></tr></thead>
        <tbody>
          {#each x.coins as m (m.rank)}
            <tr>
              <td><b>{m.symbol ?? m.coin}</b>{#if x.top_coin_week?.coin === m.coin} <span class="chip">{T.one.topChip}</span>{/if}<small>{m.name ?? m.coin}</small></td>
              <td class="r" data-label={T.one.coinCols.cap}>{m.market_cap ? usd(m.market_cap) : ''}</td>
              <td class="r" data-label={T.one.coinCols.price}>{m.price_usd ? price(m.price_usd) : ''}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="links"><a href="/narratives">{T.one.back}</a></p>
    <Credit of={['coingecko']} />
  </section>
{/if}

<style>
  .who { margin: 14px 0 0; display: flex; gap: 8px 14px; flex-wrap: wrap; align-items: center; font: 400 14px/20px var(--sans); color: var(--soft); }
  .chart { margin: 8px 0 28px; padding: 18px 20px 14px; background: var(--surface); border-radius: var(--r-xl); box-shadow: var(--sh-card), 0 0 0 1px var(--border); }
  .chart .top { display: flex; gap: 8px 20px; align-items: baseline; flex-wrap: wrap; }
  .chart h2 { font: 600 18px/26px var(--serif); margin: 0; }
  .chart .meta { font: 400 13px/18px var(--sans); color: var(--soft); }
  .chart svg { display: block; width: 100%; height: auto; margin-top: 10px; }
  .chart .sent { margin: 10px 0 0; font: 400 15px/22px var(--sans); }
  .chart .src { margin: 6px 0 0; font: 400 12px/16px var(--sans); color: var(--soft); }
  .wait { margin: 18px 0 8px; color: var(--soft); }
  .bl-zero { stroke: var(--border-strong); stroke-width: 1; stroke-dasharray: 4 3; }
  .bl-grid { stroke: var(--border); stroke-width: 1; }
  .bl-line { fill: none; stroke: var(--ink); stroke-width: 2.2; stroke-linejoin: round; }
  .bl-back { fill: none; stroke: var(--soft); stroke-width: 1.6; stroke-dasharray: 2 4; stroke-linecap: round; }
  svg text.bl-back-lab { font: 500 12px/1 var(--sans); fill: var(--soft); }
  .backnote { display: flex; gap: 8px; align-items: center; margin: 8px 0 0; font: 400 13px/18px var(--sans); color: var(--soft); }
  .chart .backnote svg { flex: none; width: 22px; height: 8px; margin: 0; }
  .bl-area { fill: var(--ink); opacity: 0.05; }
  .bl-call { stroke: var(--accent-ink); stroke-width: 1.5; }
  .bl-mark { fill: var(--surface); stroke: var(--ink); stroke-width: 2; }
  .bl-break { stroke: var(--accent-ink); stroke-width: 2; }
  svg text.bl-call-lab { font: 600 12px/1 var(--sans); fill: var(--accent-ink); }
  svg text.bl-ax { font: 400 12px/1 var(--sans); fill: var(--soft); }
  .after { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; margin: 0 0 32px; }
  .after div { padding: 16px 18px; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); }
  .after b { display: block; font: 650 28px/34px var(--sans); letter-spacing: -0.02em; }
  .after span { display: block; font: 400 13px/18px var(--sans); color: var(--soft); margin-top: 2px; }
  .after .nyet, .nyet { font: 400 16px/34px var(--sans); color: var(--soft); display: inline; }
  td .nyet { line-height: inherit; font-size: inherit; }
  .note { margin: 10px 0 0; max-width: 60em; color: var(--soft); }
  .links { font: 400 14px/20px var(--sans); display: flex; gap: 6px 20px; flex-wrap: wrap; margin: 16px 0 8px; }
  @media (max-width: 760px) { td.nohit { display: none !important; } }
  @media (max-width: 1023px) { .after { grid-template-columns: 1fr; } .chart { padding: 14px; } }
</style>
