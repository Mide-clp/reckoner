<!-- One list: the home page's headline for this list, its days with
     whether each day's record is written to Solana, and every token that first appeared on it on one day, with its
     price then, its price 1 hour, 6 hours and a day later, and its pool money then and a day later. -->
<script lang="ts">
  import { askSignIn, me } from '#lib/me.svelte';
  import { following as F } from '#lib/copy/shell';
  import Credit from '#lib/components/Credit.svelte';
  // the three coin lists are CoinGecko's; the pool lists are GeckoTerminal's
  const credit = $derived<('coingecko' | 'geckoterminal')[]>([['search_trending', 'gainers', 'losers'].includes(page.params.id ?? '') ? 'coingecko' : 'geckoterminal']);
  import NotFoundPage from '#lib/components/NotFound.svelte';
  import { page } from '$app/state';
  import { listsCard, oneList, NotFound, type ListsCard, type OneList, type ListToken } from '#lib/api';
  import { chg, n, said, sizeSay, longDate, date, period, usd, dayTime, memoUrl, pct } from '#lib/format';
  import { APP } from '#lib/copy/app';
  import { lists as L } from '#lib/copy/lists';
  import Help from '#lib/components/Help.svelte';
  import RecordLine from '#lib/components/RecordLine.svelte';
  import ShareCard from '#lib/components/ShareCard.svelte';
  import { shell } from '#lib/copy/shell';

  const id = $derived(page.params.id ?? '');
  const day = $derived(page.url.searchParams.get('day') ?? undefined);
  let data = $state<OneList | null>(null);
  let card = $state<ListsCard | null>(null);
  let missing = $state(false);
  let failed = $state(false);
  let tries = $state(0);
  $effect(() => {
    const i = id, d = day;
    void tries;
    failed = false; missing = false;
    oneList(i, d, !!me.wallet).then((x) => (data = x)).catch((e) => (e instanceof NotFound ? (missing = true) : (failed = true)));
  });
  listsCard().then((c) => (card = c)).catch(() => {});

  const name = $derived((L.rows as Record<string, string>)[id] ?? id);
  const where = $derived(L.one.hit[id] ?? name);
  const row = $derived(card?.rows.find((r) => r.id === id) ?? null);
  const today = new Date().toISOString().slice(0, 10);
  const MIN = $derived(card?.min_tokens ?? 30);
  // every token of a day before yesterday is a day old, so its count will not grow
  const yesterday = new Date(Date.now() - 864e5).toISOString().slice(0, 10);
  const written = (d: { day: string; memo_status: string | null }) => (d.memo_status === 'confirmed' ? L.one.writtenYes : d.day >= today ? L.one.writtenToday : L.one.writtenWait);
  // never a blank cell. A reading not taken yet says when it is due; one that failed says so.
  const HRS = { '1h': 1, '6h': 6, '24h': 24 } as const;
  const due = (t: ListToken, h: keyof typeof HRS) => {
    const at = new Date(new Date(t.first_seen_at).getTime() + HRS[h] * 36e5);
    return L.one.due(at.toISOString().slice(11, 16), at.toISOString().slice(0, 10) > new Date().toISOString().slice(0, 10));
  };
  const cell = (t: ListToken, h: keyof typeof HRS) => {
    const r = t.at[h];
    if (!r) return { text: L.one.notYetKnown, soft: true };
    if (r.status === 'due') return { text: due(t, h), soft: true };
    return r.change != null ? { text: chg(r.change), soft: false } : { text: L.one.how[r.how ?? ''] ?? L.one.notRead, soft: true };
  };
  // a range over 500 points wide is said by the middle token, as on the home page
  const wide = (p: { range_24h?: { lo: number; hi: number }; at: Record<string, { median?: number }> }) => !!p.range_24h && p.range_24h.hi - p.range_24h.lo > 5 && p.at['24h'].median != null;
  const moneyDay = (t: ListToken) => {
    const r = t.at['24h'];
    if (r?.status === 'due') return { text: due(t, '24h'), soft: true };
    return r?.money != null && r.money > 0 ? { text: usd(r.money), soft: false } : { text: r ? L.one.notRead : L.one.notYetKnown, soft: true };
  };
  const money = (v: number | null | undefined) => (v != null && v > 0 ? { text: usd(v), soft: false } : { text: L.one.notRead, soft: true });
  const CAP = 30;
  let all = $state(false);
  $effect(() => { void id; void day; all = false; });
  const shown = $derived(data ? (all ? data.tokens : data.tokens.slice(0, CAP)) : []);
  const link = (t: ListToken) => (t.kind === 'pool' ? `https://www.geckoterminal.com/solana/pools/${t.member}` : `https://www.coingecko.com/en/coins/${t.member}`);
  const short = (a: string) => (a.length > 12 ? `${a.slice(0, 4)}…${a.slice(-4)}` : a);
</script>

<svelte:head><title>{name} · {APP}</title></svelte:head>

{#if missing}
  <NotFoundPage what="list" />
{:else if failed}
  <section class="err"><h1>{L.error}</h1><p><button class="btn quiet" onclick={() => tries++}>{L.tryAgain}</button></p></section>
{:else if !data}
  <section class="hb solo" aria-busy="true"><p class="promise">{name}</p><p role="status">{L.loading}</p><div class="sk sk-h"></div></section>
{:else}
  <section class="hb solo" aria-labelledby="verdict">
    <p class="promise"><a href="/">{L.one.back}</a> · {name}</p>
    {#if !row || row.at['24h'].n === 0}
      <h1 id="verdict">{L.one.firstDay(where, card?.from ? L.whenLater(card.from) : '')}</h1>
    {:else if row.at['24h'].n < (card?.min_tokens ?? 30)}
      <h1 id="verdict">{L.one.tooFew(where, row.at['24h'].n, card?.min_tokens ?? 30)}</h1>
    {:else}
      {@const m = row.at['24h'].mean}
      {@const clear = !!row.range_24h && (row.range_24h.lo > 0 || row.range_24h.hi < 0)}
      {@const mid = row.at['24h'].median ?? 0}
      <h1 id="verdict">{wide(row) ? L.one.headlineMiddle(where, mid < 0 ? 'down' : 'up', said(mid)) : L.one.headline(where, clear ? (m < 0 ? 'down' : 'up') : 'level', said(m))}</h1>
      {#if wide(row) && card?.from}<p class="def">{L.underMiddle(row.at['24h'].n, period(card.from.slice(0, 10), new Date(new Date(card.to).getTime() - 864e5).toISOString().slice(0, 10), true))}</p>
      {:else if row.range_24h && card?.from}<p class="def">{L.under(row.at['24h'].n, period(card.from.slice(0, 10), new Date(new Date(card.to).getTime() - 864e5).toISOString().slice(0, 10), true), sizeSay(row.range_24h.lo), sizeSay(row.range_24h.hi))}</p>{/if}
    {/if}
    {#if id === 'new_pools'}<p class="def">{L.one.noComparison}. {L.ownRandom}.</p>{/if}
    {#if card?.from}<RecordLine text={`${L.record(longDate(card.from))} ${card.records?.on_solana ? L.proof : L.proofNot}`} />{/if}
    <!-- the card exists once the day-later average does -->
    {#if row && row.at['24h'].n >= (card?.min_tokens ?? 30) && row.range_24h && !wide(row)}<ShareCard kind="list" id={id} label={shell.shareH} />{/if}
  </section>

  <section class="sec" aria-labelledby="days-h">
    <div class="bh"><h2 id="days-h">{L.one.daysH}<Help key="days" label={L.one.daysH} /></h2></div>
    <div class="scrollx">
      <table class="t days">
        <thead><tr><th scope="col">{L.one.dayCols.day}<Help key="col-day" label={L.one.dayCols.day} tabbable={false} /></th><th scope="col" class="r">{L.one.dayCols.n}<Help key="list-n" label={L.one.dayCols.n} tabbable={false} /></th><th scope="col" class="r">{L.one.dayCols.d1}<Help key="list-range" label={L.one.dayCols.d1} tabbable={false} /></th><th scope="col" class="r">{L.one.dayCols.gone}<Help key="list-gone" label={L.one.dayCols.gone} tabbable={false} /></th><th scope="col">{L.one.written}<Help key="list-written" label={L.one.written} tabbable={false} /></th></tr></thead>
        <tbody>
          {#each data.days as d (d.day)}
            <tr aria-selected={d.day === data.day}>
              <td><a href={`/list/${id}?day=${d.day}`} data-sveltekit-noscroll>{d.day === today ? L.one.today(date(d.day)) : date(d.day)}</a>{#each d.gaps ?? [] as g (g.from)}<small class="gapnote">{L.one.gap(g.from, g.to)}</small>{/each}</td>
              <td class="r" data-label={L.one.dayCols.n}>{d.day === today ? L.one.soFar(d.tokens) : n(d.tokens)}</td>
              <td class="r" data-label={L.one.dayCols.d1}>{#if d.mean_24h != null}<b>{chg(d.mean_24h)}</b>{#if d.lo_24h != null && d.hi_24h != null} <small>({chg(d.lo_24h)} to {chg(d.hi_24h)})</small>{/if}{:else}<span class="soft">{d.day < yesterday && d.n_24h ? L.cellFewDone(d.n_24h) : L.cellFew(d.n_24h ?? 0)}</span>{/if}</td>
              <td class="r" data-label={L.one.dayCols.gone}>{#if (d.gone_of ?? 0) >= MIN}{pct(d.gone / d.gone_of)}{:else if !d.gone_of && (d.n_24h ?? 0) > 0}<span class="soft">{L.goneNone}</span>{:else}<span class="soft">{d.day < yesterday && d.gone_of ? L.cellFewDone(d.gone_of) : L.cellFew(d.gone_of ?? 0)}</span>{/if}</td>
              <td data-label={L.one.written}>{#if d.memo_status === 'confirmed' && d.signature && d.written_at}<a href={memoUrl(d.signature, data.cluster)} target="_blank" rel="noopener">{dayTime(d.written_at)}</a>{:else}{written(d)}{/if}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    {#if data.days.some((d) => d.gaps?.length)}<p class="note2">{L.one.gapNote}</p>{/if}
    {#if me.wallet}
      <p class="hist"><a class="btn quiet" href={`/api/me/lists/${id}.csv`} download>{F.history.csv}</a></p>
    {:else if me.ready && (data.older_days ?? 0) > 0}
      <p class="hist">{F.history.older(data.older_days ?? 0)} <button type="button" class="btn quiet" onclick={() => askSignIn(F.history.reason)}>{F.signInGo}</button></p>
    {/if}
    <Credit of={credit} />
  </section>

  <section class="sec" aria-labelledby="tok-h">
    <div class="bh"><h2 id="tok-h">{L.one.tokensH(longDate(data.day))}<Help key="day-tokens" label={L.one.tokensH(longDate(data.day))} /></h2><span class="meta">{n(data.tokens.length)}</span></div>
    {#if data.tokens.length === 0}
      <p class="def">{L.one.tokensNone}</p>
    {:else}
      <div class="scrollx">
        <table class="t toks">
          <thead><tr>
            <th scope="col">{L.one.cols.token}<Help key="col-token" label={L.one.cols.token} tabbable={false} /></th>
            <th scope="col" class="r">{L.one.cols.h1}<Help key="list-change" label={L.one.cols.h1} tabbable={false} /></th>
            <th scope="col" class="r">{L.one.cols.h6}<Help key="list-change" label={L.one.cols.h6} tabbable={false} /></th>
            <th scope="col" class="r">{L.one.cols.d1}<Help key="list-change" label={L.one.cols.d1} tabbable={false} /></th>
            <th scope="col" class="r">{L.one.cols.moneyThen}<Help key="list-money" label={L.one.cols.moneyThen} tabbable={false} /></th>
            <th scope="col" class="r">{L.one.cols.moneyDay}<Help key="list-gone" label={L.one.cols.moneyDay} tabbable={false} /></th>
            <th scope="col">{L.one.gecko}<Help key="col-gecko" label={L.one.gecko} tabbable={false} /></th>
          </tr></thead>
          <tbody>
            {#each shown as t (t.member)}
              {@const m0 = money(t.money_then)}
              {@const m1 = moneyDay(t)}
              <tr>
                <td>{t.name ?? t.symbol ?? t.member}<small>{t.kind === 'pool' ? short(t.member) : (t.symbol ? t.symbol.toUpperCase() : '')}{t.kind === 'pool' || t.symbol ? ' · ' : ''}{data.day === t.first_seen_at.slice(0, 10) ? t.first_seen_at.slice(11, 16) + ' UTC' : ''}</small></td>
                {#each ['1h', '6h', '24h'] as const as h (h)}
                  {@const c = cell(t, h)}
                  <td class="r" class:soft={c.soft} data-label={L.one.cols[h === '1h' ? 'h1' : h === '6h' ? 'h6' : 'd1']}>{c.text}</td>
                {/each}
                <td class="r" class:soft={m0.soft} data-label={L.one.cols.moneyThen}>{m0.text}</td>
                <td class="r" class:soft={m1.soft} data-label={L.one.cols.moneyDay}>{m1.text}</td>
                <td data-label={L.one.gecko}><a href={link(t)} rel="noopener" target="_blank" aria-label={L.one.openOn(t.name ?? t.symbol ?? t.member, t.kind === 'pool')}>{t.kind === 'pool' ? L.one.open : L.one.geckoCoin}</a></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if data.tokens.some((t) => t.kind === 'pool')}<p class="note2">{L.one.howNote}</p>{/if}
      {#if !all && data.tokens.length > CAP}<p><button class="btn quiet" onclick={() => (all = true)}>{L.one.showAll(data.tokens.length)}</button></p>{/if}
    {/if}
    <Credit of={credit} />
  </section>
{/if}

<style>
  .gapnote { display: block; font: 400 12px/16px var(--sans); color: var(--soft); margin-top: 2px; }
  .note2 { font: 400 13px/18px var(--sans); color: var(--soft); max-width: 46em; margin: 10px 0 0; }
  td.soft { color: var(--soft); }
  .hist { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; margin: 12px 0 0; font: 400 14px/20px var(--sans); color: var(--soft); }
</style>
