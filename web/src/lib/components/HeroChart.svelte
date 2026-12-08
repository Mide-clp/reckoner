<!-- The first read's small chart: the share still trading from birth through each check, as steps. One line in
     ink, and an optional grey dashed line for all launchpads. Only checks with a share are drawn. A check with too
     few tokens ends the line there, and the label says so. -->
<script lang="ts">
  import type { Row } from '#lib/api';
  import { AGE_TICK, AGE_WORD, pct } from '#lib/format';
  import { chart } from '#lib/copy/front';

  let { rows, ages, name, compare = null, half = null }: {
    rows: Row[]; ages: string[]; name: string; compare?: Row[] | null; half?: string | null;
  } = $props();

  let w = $state(560);
  const big = $derived(w > 520);
  const H = $derived(big ? 280 : 220);
  const L = 44, T = 30, B = 34;
  const R = $derived(big ? (compare ? 120 : 64) : 24);
  const pw = $derived(Math.max(100, w - L - R));
  const ph = $derived(H - T - B);
  const X = (i: number) => L + (pw * i) / ages.length;
  const Y = (v: number) => T + ph * (1 - v);

  function path(rs: Row[]) {
    let d = `M${X(0)},${Y(1)}`, last: number | null = null, li = 0;
    for (let i = 0; i < ages.length; i++) {
      const r = rs.find((x) => x.age === ages[i]);
      if (!r || r.survival == null) break;
      // the line never rises: an age above the one before it is drawn as a dot of its own
      if (last != null && r.survival > last) break;
      d += ` H${X(i + 1)} V${Y(r.survival)}`;
      last = r.survival; li = i + 1;
    }
    return { d: d + ` H${X(li) + (big ? 20 : 10)}`, last, li };
  }
  const p = $derived(path(rows));
  const pa = $derived(compare ? path(compare) : null);
  const points = $derived(ages.map((a, i) => ({ a, i: i + 1, r: rows.find((x) => x.age === a) })).filter((x) => x.r && x.r.survival != null));
  const hi = $derived(half ? ages.indexOf(half) + 1 : -1);
  // far more than half gone at the first check: the percent says it, a "half" label would undersell it
  const farGone = $derived(hi === 1 && (rows.find((r) => r.age === ages[0])?.survival ?? 1) < 0.25);
  // under its step when there is room; above the low line, clear of the share labels, when the step is near the floor
  const halfY = $derived.by(() => { const s = rows.find((r) => r.age === half)?.survival ?? 0.5; return s < 0.3 ? Y(0.5) - 8 : Math.min(Y(s) + 20, Y(0) - 6); });
  const label = $derived(chart.aria(name, points.map((x) => `${pct(x.r!.survival)} at ${AGE_WORD[x.a]}`)));
  // end labels kept apart
  const ends = $derived.by(() => {
    let yt = p.last == null ? null : Y(p.last), ya = pa?.last == null ? null : Y(pa.last);
    // on a phone the line's own label sits just above its last dot; the all-launchpads label keeps the top right
    if (!big) { if (yt != null) yt = Math.max(T - 8, yt - 16); if (ya != null) ya = T - 8; }
    else if (yt != null && ya != null && Math.abs(yt - ya) < 18) { const m = (yt + ya) / 2; if (yt >= ya) { yt = m + 9; ya = m - 9; } else { ya = m + 9; yt = m - 9; } }
    return { yt, ya };
  });
</script>

<div class="hc-chart" bind:clientWidth={w}>
  <svg width={w} height={H} viewBox="0 0 {w} {H}" role="img" aria-label={label}>
    {#each [0, 0.5, 1] as v (v)}
      <line x1={L} x2={L + pw} y1={Math.round(Y(v)) + 0.5} y2={Math.round(Y(v)) + 0.5} class={v ? 'hl' : 'ax'} />
      <text x={L - 8} y={Y(v) + 4} text-anchor="end">{v === 1 ? '100%' : v ? '50%' : '0'}</text>
    {/each}
    {#if pa}<path d={pa.d} class="lg" fill="none" stroke-dasharray="5 4" stroke-width="1.5" />{/if}
    <path d={p.d + ` V${Y(0)} H${X(0)} Z`} class="hero-area" />
    <path d={p.d} class="ln" fill="none" stroke-width="2.5" />
    <!-- on a phone "launch" starts at the left edge, clear of the first tick's name -->
    <text x={big ? X(0) : 2} y={H - 10}>{chart.born}</text>
    {#each ages as a, i (a)}
      <!-- on a phone the 6 hours and 3 days ticks go unlabelled -->
      {#if big || (a !== '6h' && a !== '3d')}<text x={X(i + 1)} y={H - 10} text-anchor={!big && i === ages.length - 1 ? 'end' : 'middle'}>{AGE_TICK[a]}</text>{/if}
    {/each}
    {#each points as q (q.a)}
      {#if q.i > p.li}
        <circle cx={X(q.i)} cy={Y(q.r!.survival!)} r="4" class="hero-apart" /><text x={X(q.i)} y={Y(q.r!.survival!) - 10} text-anchor="middle" class="s">{pct(q.r!.survival)}</text>
      {:else if q.i === p.li}
        <circle cx={X(q.i)} cy={Y(q.r!.survival!)} r="5" class="hero-end" />
      {:else}
        <circle cx={X(q.i)} cy={Y(q.r!.survival!)} r="3.5" class="fi" />
        {#if big || q.i === 1}<text x={X(q.i) + 6} y={Y(q.r!.survival!) - 10} class="sb">{pct(q.r!.survival)}</text>{/if}
      {/if}
    {/each}
    {#if ends.yt != null}
      <text x={big ? X(p.li) + 26 : Math.min(X(p.li) + 14, L + pw)} y={ends.yt + 4} text-anchor={big ? 'start' : 'end'} class="hero-endlab">{compare ? `${name} ${pct(p.last)}` : pct(p.last)}</text>
    {/if}
    {#if pa && ends.ya != null}
      <text x={big ? X(pa.li) + 26 : L + pw} y={ends.ya + 4} text-anchor={big ? 'start' : 'end'} class="s">{chart.all(pct(pa.last))}</text>
    {/if}
    {#if hi > 0 && p.li >= hi && !farGone}
      <text x={X(hi) + 8} y={halfY} class="g halo">{chart.halfGone(AGE_TICK[half ?? '1h'])}</text>
    {/if}
  </svg>
  {#if points.some((q) => q.i > p.li)}<p class="hc-apart">{chart.apart}</p>{/if}
</div>

<style>
  .hero-apart { fill: var(--surface); stroke: var(--soft); stroke-width: 1.8; }
  .hc-apart { margin: 6px 0 0; font: 400 13px/18px var(--sans); color: var(--soft); }
</style>
