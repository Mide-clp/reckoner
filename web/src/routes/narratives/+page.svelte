<!-- Narratives. Five-second test: what it is
     for (the promise), what it says now (how many beat Bitcoin, which are fading), what to do (open one). Reads
     GET /api/narratives/named. Not drawn yet: nothing; the wallet box shows once a narrative is named. -->
<script lang="ts">
  import Credit from '#lib/components/Credit.svelte';
  import { named, type NamedList, type Named } from '#lib/api';
  import { chg, date, longDate, n, nextDay } from '#lib/format';
  import { APP } from '#lib/copy/app';
  import { narratives as T, STAGE_ORDER } from '#lib/copy/narratives';
  import Help from '#lib/components/Help.svelte';
  import RecordLine from '#lib/components/RecordLine.svelte';
  import Stage from '#lib/components/Stage.svelte';
  import NarrViews from '#lib/components/NarrViews.svelte';
  import SolanaView from '#lib/components/SolanaView.svelte';
  import WalletPaste from '#lib/components/WalletPaste.svelte';
  import { lists as LW } from '#lib/copy/lists';
  import { page } from '$app/state';

  const solana = $derived(page.url.searchParams.get('view') === 'solana');

  let data = $state<NamedList | null>(null);
  let failed = $state(false);
  let showRuns = $state(false);
  function load() {
    failed = false;
    named().then((d) => (data = d)).catch(() => (failed = true));
  }
  load();

  const today = new Date().toISOString().slice(0, 10);
  const daysSince = (d: string) => Math.round((Date.parse(today) - Date.parse(d)) / 864e5);
  const hits = (x: Named) => x.warning_signs.filter((s) => s.hit).length;
  const names = (a: Named[]) => (a.length < 2 ? a.map((x) => x.name).join('') : a.slice(0, -1).map((x) => x.name).join(', ') + ' and ' + a[a.length - 1].name);
  // building first, then emerging, fading and ended; best against Bitcoin first within a stage
  const rows = $derived(data ? [...data.named].sort((a, b) => (STAGE_ORDER[a.stage_now] - STAGE_ORDER[b.stage_now]) || ((b.since ?? 0) - (a.since ?? 0))) : []);
  // a narrative has a number once it has a reading after the day it was named
  const hasNumber = (x: Named) => x.since_series.length > 1 && x.since != null;
  const allToday = $derived(!!data && data.named.length > 0 && !data.named.some(hasNumber));
  const lastNamed = $derived(data?.named.reduce((m, x) => (x.named_on > m ? x.named_on : m), '') ?? '');
  const lastRun = $derived(data?.runs[0] ?? null);

  // a word-sized line of its coins against Bitcoin since the naming; 0 is Bitcoin
  function spark(x: Named, w = 96, h = 26) {
    const vs = x.since_series.map((p) => p.v);
    if (vs.length < 3) return null; // under three points the figure stands alone
    const lo = Math.min(0, ...vs), hi = Math.max(0.01, ...vs), y = (v: number) => 2 + (h - 4) * (1 - (v - lo) / (hi - lo)), xs = (i: number) => 1 + (w - 2) * i / (vs.length - 1);
    return { w, h, zero: y(0), d: 'M' + vs.map((v, i) => `${xs(i).toFixed(1)} ${y(v).toFixed(1)}`).join('L') };
  }
</script>

<svelte:head><title>{T.title}: which kinds of coins are beating Bitcoin · {APP}</title></svelte:head>

{#snippet btcLine()}
  {#if data?.bitcoin}
    {@const b = data.bitcoin}
    <p class="btcline"><svg viewBox="0 0 16 16" aria-hidden="true"><path d={b.change_30d < 0 ? 'M3 5L8 11L13 5' : 'M3 11L8 5L13 11'} /></svg><span>{T.btc(b.change_30d < 0, Math.abs(b.change_30d), b.from, b.to)}</span></p>
  {/if}
{/snippet}

{#snippet runsTable()}
  <div class="scrollx">
    <table class="t runs">
      <thead><tr><th scope="col">{T.runCols.day}<Help key="col-run-day" label={T.runCols.day} tabbable={false} /></th><th scope="col" class="r">{T.runCols.looked}<Help key="col-looked" label={T.runCols.looked} tabbable={false} /></th><th scope="col" class="r">{T.runCols.placed}<Help key="col-placed" label={T.runCols.placed} tabbable={false} /></th><th scope="col" class="r">{T.runCols.named}<Help key="col-named" label={T.runCols.named} tabbable={false} /></th><th scope="col">{T.runCols.note}<Help key="col-note" label={T.runCols.note} tabbable={false} /></th></tr></thead>
      <tbody>
        {#each data?.runs ?? [] as r (r.day)}
          <tr><td>{longDate(r.day)}</td><td class="r" data-label={T.runCols.looked}>{n(r.categories)}</td><td class="r" data-label={T.runCols.placed}>{n(r.placed)}</td><td class="r" data-label={T.runCols.named}>{n(r.named)}</td><td data-label={T.runCols.note}>{T.late(r.note)}</td></tr>
        {/each}
      </tbody>
    </table>
  </div>
{/snippet}

{#if solana}
  <SolanaView bitcoin={data?.bitcoin ?? null} />
{:else if failed}
  <section class="err"><h1>{T.error}</h1><p><button class="btn quiet" onclick={load}>{T.tryAgain}</button></p></section>
{:else if !data}
  <section class="hb solo" aria-busy="true"><p class="promise">{T.title}</p><p role="status">{T.loading}</p><div class="sk sk-h"></div></section>
{:else}
  <section class="hb solo" aria-labelledby="verdict">
    <p class="promise">{T.promise}</p>
    <RecordLine text={T.since} />
    <NarrViews solana={false} />
    {#if data.named.length === 0}
      <h1 id="verdict">{T.noneHead} <span>{T.noneSub}</span></h1>
      {@render btcLine()}
      {#if lastRun}<p class="def">{T.today(longDate(lastRun.day))} {T.runSay(lastRun.categories, lastRun.placed, lastRun.named)} {T.nextCheck}</p>{/if}
    {:else if allToday}
      <h1 id="verdict">{T.headlineFirst(data.named.length, longDate(lastNamed || today))} <span>{T.firstSub}</span></h1>
      {@render btcLine()}
    {:else}
      {@const fading = data.named.filter((x) => x.stage_now === 'fading')}
      {@const known = data.named.filter(hasNumber)}
      {@const fresh = data.named.filter((x) => !hasNumber(x) && x.named_on === today)}
      <h1 id="verdict">{T.headline(known.filter((x) => (x.since ?? 0) > 0).length, known.length, data.named.length - known.length)} <span>{fresh.length ? T.freshSub(fresh.length, longDate(nextDay(today))) + ' ' : ''}{T.fadingSub(fading.length, names(fading))}</span></h1>
      {@render btcLine()}
    {/if}
    <p class="def">{T.def}</p>
  </section>

  {#if data.named.length > 0}
    <section class="sec" aria-labelledby="nl-h">
      <div class="bh"><h2 id="nl-h">{T.tableH(longDate(today))}<Help key="narr-list" label={T.tableH(longDate(today))} /></h2><span class="meta">{T.tableMeta}</span></div>
      <div class="scrollx">
        <table class="t nt">
          <thead><tr>
            <th scope="col">{T.cols.name}<Help key="col-narr" label={T.cols.name} tabbable={false} /></th>
            <th scope="col">{T.cols.stage}<Help key="narr-stage" label={T.cols.stage} tabbable={false} /></th>
            <th scope="col">{T.cols.named}<Help key="narr-named" label={T.cols.named} tabbable={false} /></th>
            <th scope="col" class="r">{T.cols.since}<Help key="narr-since" label={T.cols.since} tabbable={false} /></th>
            <th scope="col">{T.cols.top}<Help key="narr-top" label={T.cols.top} tabbable={false} /></th>
            <th scope="col" class="r">{T.cols.ahead}<Help key="narr-ahead" label={T.cols.ahead} tabbable={false} /></th>
            <th scope="col">{T.cols.signs}<Help key="narr-signs" label={T.cols.signs} tabbable={false} /></th>
          </tr></thead>
          <tbody>
            {#each rows as x (x.id)}
              {@const sp = spark(x)}
              <tr>
                <td><a class="nm" href={`/narratives/${x.id}`}>{x.name}</a></td>
                <td data-label={T.cols.stage}><Stage stage={x.stage_now} /></td>
                <td data-label={T.cols.named}>{date(x.named_on)}<small>{T.daysAgo(daysSince(x.named_on))}</small></td>
                <td class="r bs" data-label={T.cols.since}>
                  <span class="bsw">
                    {#if sp}<svg class="nsp {x.stage_now}" width={sp.w} height={sp.h} viewBox="0 0 {sp.w} {sp.h}" aria-hidden="true"><line x1="0" x2={sp.w} y1={sp.zero} y2={sp.zero} class="nsp-zero" /><path d={sp.d} class="nsp-line" /></svg>{/if}
                    {#if hasNumber(x)}<b>{chg(x.since)}</b>{:else}<span class="soft">{T.firstOn(date(nextDay(x.named_on)))}</span>{/if}
                  </span>
                </td>
                <td data-label={T.cols.top}>{#if x.top_coin_week}{x.top_coin_week.symbol}<small>{T.thisWeek(chg(x.top_coin_week.change_7d))}</small>{:else}<span class="soft">{T.firstOn(date(nextDay(x.named_on)))}</span>{/if}</td>
                <td class="r" data-label={T.cols.ahead}>{x.ahead_this_week[1] > 0 ? T.of(x.ahead_this_week[0], x.ahead_this_week[1]) : ''}</td>
                <td data-label={T.cols.signs}><span class="pips" aria-hidden="true">{#each x.warning_signs as s (s.key)}<i class={s.hit ? 'broken' : 'holding'}></i>{/each}</span>{T.of(hits(x), x.warning_signs.length)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <p class="legend">
        {#each ['emerging', 'building', 'fading', 'ended'] as const as s (s)}<span><Stage stage={s} /> {T.legend[s]}</span>{/each}
        <span><span class="pips"><i class="holding"></i></span>{T.legend.notHit}</span><span><span class="pips"><i class="broken"></i></span>{T.legend.hit}</span>
      </p>
      <p class="legend"><span>{T.legendCoins}</span></p>
      <Credit of={['coingecko']} />
    </section>
  {/if}

  <section class="sec" aria-labelledby="rn-h">
    <div class="bh"><h2 id="rn-h">{T.runsH}<Help key="narr-runs" label={T.runsH} /></h2><span class="meta">{T.runsMeta}</span></div>
    {#if data.named.length === 0}
      {@render runsTable()}
    {:else}
      {#if lastRun}<p class="lead">{T.today(longDate(lastRun.day))} {T.runSay(lastRun.categories, lastRun.placed, lastRun.named)}</p>{/if}
      {#if showRuns}{@render runsTable()}{:else}<p><button class="btn quiet" onclick={() => (showRuns = true)}>{T.showRuns(data.runs.length)}</button></p>{/if}
    {/if}
    <Credit of={['coingecko']} />
  </section>
  <!-- the wallet box shows once a narrative has been named -->
  {#if data.named.length > 0}<WalletPaste h={LW.wallet.narrH} lead={LW.wallet.narrLead} view="narratives" note={LW.wallet.narrNote} />{/if}
{/if}

<style>
  .nm { font-weight: 600; }
  td.bs { white-space: nowrap; }
  .bsw { display: inline-flex; align-items: center; gap: 12px; justify-content: flex-end; }
  .bsw b { font-weight: 600; min-width: 4.2em; text-align: right; }
  .soft { color: var(--soft); }
  .legend { display: flex; gap: 8px 22px; flex-wrap: wrap; font: 400 13px/18px var(--sans); color: var(--soft); margin: 12px 0 0; }
  .lead { margin: 0 0 10px; color: var(--soft); max-width: 60em; }
  .runs td:last-child { color: var(--soft); font-size: 13px; }
</style>
