<!-- The wallet result (A10a; HANDOFF redraw 9, 5 Dec 00:19): a pasted wallet's last 100 trades, each buy matched to a
     token that was on one of the recorded lists that UTC day. Reads GET /api/wallet/{w}/listed-buys. The address is
     not stored. The Narratives held tab (A10b) shows once it is built. -->
<script lang="ts">
  import { page } from '$app/state';
  import { listedBuys, Refused, type ListedBuys } from '#lib/api';
  import { chg, said, date, longDate, time } from '#lib/format';
  import { lists as L } from '#lib/copy/lists';
  import Help from '#lib/components/Help.svelte';

  const T = L.w;
  const NAME: Record<string, string> = L.rows;
  const addr = $derived(page.params.w ?? '');
  const short = $derived(addr.length > 10 ? `${addr.slice(0, 4)}…${addr.slice(-4)}` : addr);

  let data = $state<ListedBuys | null>(null);
  let refused = $state('');
  let failed = $state(false);
  function load(w: string) {
    data = null; refused = ''; failed = false;
    listedBuys(w).then((d) => (data = d)).catch((e) => (e instanceof Refused ? (refused = e.message) : (failed = true)));
  }
  $effect(() => load(addr));

  const hm = (s: string) => new Date(s).toISOString().slice(11, 16);
  const day = (s: string) => date(new Date(s).toISOString().slice(0, 10));
  const sol = (v: number) => `${v.toFixed(v < 1 ? 3 : 2)} SOL`;
  const usd = (v: number) => `$${v < 1 ? v.toFixed(2) : Math.round(v).toLocaleString('en-US')}`;
  const sub = (d: ListedBuys) => {
    if (d.mean_24h == null) return T.subNotYet;
    const dir = d.mean_24h < 0 ? 'down' : 'up';
    return d.with_change === 1 ? T.subOne(dir, said(d.mean_24h)) : T.sub(dir, said(d.mean_24h));
  };
</script>

<svelte:head><title>{T.title}</title></svelte:head>

<p class="crumbs"><a href="/">{T.crumbHome}</a> › {T.crumb} {short}</p>

{#if failed}
  <section class="err"><h1>{L.wallet.failed}</h1><p><button class="btn accent" onclick={() => load(addr)}>{T.tryAgain}</button></p></section>
{:else if refused}
  <section class="err"><h1>{refused}</h1><p><a href="/">{T.linkLists}</a></p></section>
{:else if !data}
  <section class="hb solo" aria-busy="true"><p role="status" class="note2">{L.wallet.loading}</p><div class="sk sk-h"></div><div class="sk sk-t"></div></section>
{:else}
  {@const d = data}
  <section class="hb solo lh" aria-labelledby="verdict">
    {#if d.listed.length}
      <h1 id="verdict">{T.head(d.tokens)} <span>{sub(d)}</span></h1>
    {:else}
      <h1 id="verdict">{L.wallet.none(d.lists_from ? longDate(d.lists_from) : '')}</h1>
    {/if}
    <p class="addr"><span>{T.crumb} <code>{short}</code></span><span>{T.checked(time(d.read_at))}</span><span>{T.source}</span></p>
  </section>

  <nav class="tabs2" aria-label={T.tabs.aria}><a href={`/wallet/${addr}`} aria-current="page">{T.tabs.lists}</a></nav>

  {#if !d.listed.length}
    <div class="empty1"><b>{T.noneH}</b><p>{T.none(d.lists_from ? longDate(d.lists_from) : '')} <a href="/">{T.noneLink}</a>.</p></div>
  {:else}
    <div class="cmp2">
      <div><b>{d.mean_24h != null ? chg(d.mean_24h) : T.notYet}</b><span>{T.fig.avg(d.with_change || d.tokens)}</span></div>
      <div><b>{d.gone_of ? `${d.gone} of ${d.gone_of}` : T.notYet}</b><span>{T.fig.gone(d.gone_of || d.tokens)}</span></div>
      <div><b>{d.other_buys}</b><span>{T.fig.others}</span></div>
    </div>
    <section class="blk" aria-labelledby="lb-h">
      <div class="bh"><h2 id="lb-h">{T.tableH}</h2><span class="meta">{T.tableMeta}</span></div>
      <div class="scrollx">
        <table class="t">
          <thead><tr>
            <th scope="col">{T.cols.token}</th>
            <th scope="col">{T.cols.bought}</th>
            <th scope="col" class="r">{T.cols.paid}</th>
            <th scope="col">{T.cols.list}<Help key="w-list" label={T.cols.list} tabbable={false} /></th>
            <th scope="col">{T.cols.appeared}<Help key="w-appeared" label={T.cols.appeared} tabbable={false} /></th>
            <th scope="col" class="r">{T.cols.later}<Help key="list-change" label={T.cols.later} tabbable={false} /></th>
            <th scope="col">{T.cols.outcome}<Help key="list-gone" label={T.cols.outcome} tabbable={false} /></th>
          </tr></thead>
          <tbody>
            {#each d.listed as b, i (b.bought_at + b.mint + i)}
              <tr>
                <td><b>{b.symbol || b.name || `${b.mint.slice(0, 4)}…`}</b>{#if b.name && b.symbol && !b.name.startsWith(b.symbol + ' /')}<small>{b.name}</small>{/if}</td>
                <td data-label={T.cols.bought}>{day(b.bought_at)}, {hm(b.bought_at)}</td>
                <td class="r" data-label={T.cols.paid}>{b.paid_sol != null ? sol(b.paid_sol) : b.paid_usd != null ? usd(b.paid_usd) : ''}</td>
                <td data-label={T.cols.list}><a href={`/list/${b.list}`}>{NAME[b.list] ?? b.list}</a><small>{T.rank(b.rank)}{b.lists > 1 ? ', ' + T.alsoOn(b.lists - 1) : ''}</small></td>
                <td data-label={T.cols.appeared}>{hm(b.appeared_at)}<small>{b.appeared_before ? T.before : T.after}</small></td>
                <td class="r" data-label={T.cols.later}>{b.change_24h != null ? chg(b.change_24h) : T.notYet}</td>
                <td data-label={T.cols.outcome}>
                  {#if b.gone === true}<span class="og gone"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M2 3.5H6V7.5H10V11.5H14" /></svg>{T.gone}</span>
                  {:else if b.gone === false}<span class="og kept"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M2 8H14" /></svg>{T.kept}</span>
                  {:else if b.change_24h != null}<span class="soft">{T.coin}</span>
                  {:else}<span class="soft">{T.notYet}</span>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <p class="note2">{T.note}</p>
      {#if d.other_buys}<p class="note2">{T.others(d.other_buys)}</p>{/if}
    </section>
  {/if}
  <p class="links"><a href="/">{T.linkLists}</a></p>
{/if}

<style>
  .lh { padding-bottom: 22px; }
  .lh h1 { font-size: 34px; line-height: 42px; }
  .addr { margin: 12px 0 0; font: 400 13px/18px var(--sans); color: var(--soft); display: flex; gap: 6px 14px; flex-wrap: wrap; align-items: baseline; }
  .addr code { font: 400 13px/18px var(--mono); color: var(--ink); }
  .tabs2 { display: flex; gap: 4px; border-bottom: 1px solid var(--border); margin: 0 0 18px; }
  .tabs2 a { padding: 10px 14px; font: 500 14px/20px var(--sans); color: var(--soft); text-decoration: none; border-bottom: 2px solid transparent; margin-bottom: -1px; }
  .tabs2 a[aria-current='page'] { color: var(--ink); border-bottom-color: var(--ink); }
  .cmp2 { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; margin: 0 0 24px; }
  .cmp2 div { padding: 16px 18px; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); }
  .cmp2 b { display: block; font: 650 26px/32px var(--sans); letter-spacing: -0.02em; }
  .cmp2 span { display: block; font: 400 13px/18px var(--sans); color: var(--soft); margin-top: 2px; }
  .blk { margin: 0 0 28px; }
  .bh { display: flex; gap: 6px 20px; align-items: baseline; flex-wrap: wrap; margin: 0 0 12px; }
  .og { display: inline-flex; gap: 6px; align-items: center; white-space: nowrap; }
  .og svg { width: 14px; height: 14px; fill: none; stroke: currentColor; stroke-width: 1.6; }
  .og.gone { color: var(--accent-ink); font-weight: 500; }
  .og.kept, .soft { color: var(--soft); }
  .empty1 { padding: 22px; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); margin: 0 0 28px; max-width: 46em; }
  .empty1 b { display: block; font: 600 16px/22px var(--sans); margin-bottom: 4px; }
  .empty1 p { margin: 0; color: var(--soft); }
  .note2 { font: 400 13px/20px var(--sans); color: var(--soft); margin: 10px 0 0; max-width: 60em; }
  .sk-t { height: 300px; }
  @media (max-width: 1023px) { .lh h1 { font-size: 25px; line-height: 32px; } .cmp2 { grid-template-columns: 1fr; } }
</style>
