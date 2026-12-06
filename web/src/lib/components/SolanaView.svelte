<!-- Narratives, the Solana view: GeckoTerminal's busiest token groups through up to 20
     of their Solana pools a day, against Bitcoin. Names nothing and keeps no record; before 12 Dec every stage is Too early. -->
<script lang="ts">
  import Credit from '#lib/components/Credit.svelte';
  import { solanaView, type SolanaView, type NamedList } from '#lib/api';
  import { chg, date, longDate, n, nextDay } from '#lib/format';
  import { narratives as T } from '#lib/copy/narratives';
  import Help from '#lib/components/Help.svelte';
  import RecordLine from '#lib/components/RecordLine.svelte';
  import NarrViews from '#lib/components/NarrViews.svelte';
  import Stage from '#lib/components/Stage.svelte';

  let { bitcoin }: { bitcoin: NamedList['bitcoin'] } = $props();
  let data = $state<SolanaView | null>(null);
  let failed = $state(false);
  let all = $state(false);
  function load() {
    failed = false;
    solanaView().then((d) => (data = d)).catch(() => (failed = true));
  }
  load();
  const S = T.sol;
  const early = $derived(data?.early ?? true);
  const first = $derived(!!data && data.as_of === data.compared_with);
  const firstOn = $derived(data?.as_of ? date(nextDay(data.as_of)) : '');
  const cols = $derived(S.cols(early));
  const shown = $derived(data ? (all ? data.groups : data.groups.slice(0, 10)) : []);
</script>

<section class="hb solo" aria-labelledby="verdict">
  <p class="promise">{T.promise}</p>
  <RecordLine text={S.since} />
  <NarrViews solana={true} />
  {#if failed}
    <h1 id="verdict">{S.error}</h1><p><button class="btn quiet" onclick={load}>{T.tryAgain}</button></p>
  {:else if !data}
    <p role="status">{T.loading}</p><div class="sk sk-h"></div>
  {:else}
    {#if first || !data.total}
      <h1 id="verdict">{S.headFirst} <span>{S.subFirst}</span></h1>
    {:else if early}
      <h1 id="verdict">{S.headEarly(data.beating ?? 0, data.total)} <span>{S.subEarly(longDate(data.stages_from))}</span></h1>
    {:else}
      <h1 id="verdict">{S.headWeek(data.beating ?? 0, data.total)}</h1>
    {/if}
    {#if bitcoin}
      <p class="btcline"><svg viewBox="0 0 16 16" aria-hidden="true"><path d={bitcoin.change_30d < 0 ? 'M3 5L8 11L13 5' : 'M3 11L8 5L13 11'} /></svg><span>{T.btc(bitcoin.change_30d < 0, Math.abs(bitcoin.change_30d), bitcoin.from, bitcoin.to)}</span></p>
    {/if}
    <p class="def">{S.def(data.max_pools, data.min_pools)}</p>
  {/if}
</section>

{#if data && data.groups.length > 0}
  <section class="sec" aria-labelledby="sg-h">
    <div class="bh"><h2 id="sg-h">{S.tableH(longDate(data.as_of ?? data.from))}<Help key="tg-list" label={S.tableH(longDate(data.as_of ?? data.from))} /></h2><span class="meta">{S.tableMeta(shown.length, data.total ?? 0)}</span></div>
    <div class="scrollx">
      <table class="t nt">
        <thead><tr>
          <th scope="col">{cols.group}<Help key="col-tg" label={cols.group} tabbable={false} /></th>
          <th scope="col">{cols.stage}<Help key="narr-stage" label={cols.stage} tabbable={false} /></th>
          <th scope="col" class="r">{cols.vs}<Help key="tg-vs" label={cols.vs} tabbable={false} /></th>
          <th scope="col" class="r">{cols.vol}<Help key="tg-vol" label={cols.vol} tabbable={false} /></th>
          <th scope="col">{cols.top}<Help key="tg-top" label={cols.top} tabbable={false} /></th>
          <th scope="col" class="r">{cols.pools}<Help key="tg-pools" label={cols.pools} tabbable={false} /></th>
        </tr></thead>
        <tbody>
          {#each shown as g (g.id)}
            <tr>
              <td><b>{g.name}</b></td>
              <td data-label={cols.stage}>{#if g.stage === 'too_early'}<span class="soft">{data.stages_from ? S.stageFrom(date(data.stages_from)) : S.tooEarly}</span>{:else if g.stage === 'none'}<span class="soft">{S.noStage}</span>{:else}<Stage stage={g.stage} />{/if}</td>
              {#if first}
                <td class="r soft" data-label={cols.vs}>{T.firstOn(firstOn)}</td><td class="r soft" data-label={cols.vol}>{T.firstOn(firstOn)}</td><td class="soft" data-label={cols.top}>{T.firstOn(firstOn)}</td>
              {:else if g.change == null}
                <td colspan="3" class="soft" data-label={cols.vs}>{S.tooFew(g.counted, data.min_pools)}</td>
              {:else}
                <td class="r" data-label={cols.vs}><b>{chg(g.change)}</b></td>
                <td class="r" data-label={cols.vol}>{g.volume != null ? S.times(g.volume) : ''}</td>
                <td data-label={cols.top}>{#if g.top}{g.top.name}<small>{S.topWhen(chg(g.top.change), early)}</small>{/if}</td>
              {/if}
              <td class="r" data-label={cols.pools}>{n(g.pools)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if early}<p class="legend">{S.legendEarly(longDate(data.stages_from))}</p>{/if}
    {#if !all && data.groups.length > 10}<p><button class="btn quiet" onclick={() => (all = true)}>{S.showAll(data.groups.length)}</button></p>{/if}
    <Credit of={['coingecko', 'geckoterminal']} />
  </section>
{/if}

<style>
  .soft { color: var(--soft); }
  .legend { font: 400 13px/18px var(--sans); color: var(--soft); margin: 12px 0 0; max-width: 60em; }
</style>
