<!-- One list (PLAN-v3.1 Mon 7; HANDOFF redraw 2, 5 Dec 00:14): the home page's headline for this list, its days with
     whether each day's record is written to Solana, and every token that first appeared on it on one day, with its
     price then, its price 1 hour, 6 hours and a day later, and its pool money then and a day later. -->
<script lang="ts">
  import { page } from '$app/state';
  import { listsCard, oneList, NotFound, type ListsCard, type OneList, type ListReading } from '#lib/api';
  import { chg, n, said, sizeSay, longDate, date, period, usd } from '#lib/format';
  import { APP } from '#lib/copy/app';
  import { lists as L } from '#lib/copy/lists';
  import Help from '#lib/components/Help.svelte';
  import RecordLine from '#lib/components/RecordLine.svelte';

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
    oneList(i, d).then((x) => (data = x)).catch((e) => (e instanceof NotFound ? (missing = true) : (failed = true)));
  });
  listsCard().then((c) => (card = c)).catch(() => {});

  const name = $derived((L.rows as Record<string, string>)[id] ?? id);
  const where = $derived(L.one.hit[id] ?? name);
  const row = $derived(card?.rows.find((r) => r.id === id) ?? null);
  const today = new Date().toISOString().slice(0, 10);
  const written = (d: { day: string; memo_status: string | null }) => (d.memo_status === 'confirmed' ? L.one.writtenYes : d.day >= today ? L.one.writtenToday : L.one.writtenWait);
  const cell = (r: ListReading | undefined) => (r?.change != null ? chg(r.change) : '');
  const money = (v: number | null | undefined) => (v == null ? '' : usd(v));
  const short = (a: string) => (a.length > 12 ? `${a.slice(0, 4)}…${a.slice(-4)}` : a);
</script>

<svelte:head><title>{name} · {APP}</title></svelte:head>

{#if missing}
  <section class="err"><h1>{L.one.notFound}</h1><p><a href="/">{L.one.back}</a></p></section>
{:else if failed}
  <section class="err"><h1>{L.error}</h1><p><button class="btn quiet" onclick={() => tries++}>{L.tryAgain}</button></p></section>
{:else if !data}
  <section class="hb solo" aria-busy="true"><p class="promise">{name}</p><p role="status">{L.loading}</p><div class="sk sk-h"></div></section>
{:else}
  <section class="hb solo" aria-labelledby="verdict">
    <p class="promise"><a href="/">{L.one.back}</a> · {name}</p>
    {#if !row || row.at['24h'].n === 0}
      <h1 id="verdict">{L.one.firstDay(where, card?.from ? longDate(new Date(new Date(card.from).getTime() + 864e5).toISOString()) : '')}</h1>
    {:else if row.at['24h'].n < (card?.min_tokens ?? 30)}
      <h1 id="verdict">{L.one.tooFew(where, row.at['24h'].n, card?.min_tokens ?? 30)}</h1>
    {:else}
      {@const m = row.at['24h'].mean}
      {@const clear = !!row.range_24h && (row.range_24h.lo > 0 || row.range_24h.hi < 0)}
      <h1 id="verdict">{L.one.headline(where, clear ? (m < 0 ? 'down' : 'up') : 'level', said(m))}</h1>
      {#if row.range_24h && card?.from}<p class="def">{L.under(row.at['24h'].n, period(card.from.slice(0, 10), new Date(new Date(card.to).getTime() - 864e5).toISOString().slice(0, 10), true), sizeSay(row.range_24h.lo), sizeSay(row.range_24h.hi))}</p>{/if}
    {/if}
    {#if id === 'new_pools'}<p class="def">{L.one.noComparison}. {L.ownRandom}.</p>{/if}
    {#if card?.from}<RecordLine text={`${L.record(longDate(card.from))} ${L.proof}`} />{/if}
  </section>

  <section class="sec" aria-labelledby="days-h">
    <div class="bh"><h2 id="days-h">{L.one.daysH}</h2></div>
    <div class="scrollx">
      <table class="t days">
        <thead><tr><th scope="col">{L.one.dayCols.day}</th><th scope="col" class="r">{L.one.dayCols.n}<Help key="list-n" label={L.one.dayCols.n} tabbable={false} /></th><th scope="col">{L.one.written}<Help key="list-written" label={L.one.written} tabbable={false} /></th></tr></thead>
        <tbody>
          {#each data.days as d (d.day)}
            <tr aria-selected={d.day === data.day}>
              <td><a href={`/list/${id}?day=${d.day}`} data-sveltekit-noscroll>{date(d.day)}</a></td>
              <td class="r" data-label={L.one.dayCols.n}>{n(d.tokens)}</td>
              <td data-label={L.one.written}>{written(d)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>

  <section class="sec" aria-labelledby="tok-h">
    <div class="bh"><h2 id="tok-h">{L.one.tokensH(longDate(data.day))}</h2><span class="meta">{n(data.tokens.length)}</span></div>
    {#if data.tokens.length === 0}
      <p class="def">{L.one.tokensNone}</p>
    {:else}
      <div class="scrollx">
        <table class="t toks">
          <thead><tr>
            <th scope="col">{L.one.cols.token}</th>
            <th scope="col" class="r">{L.one.cols.h1}<Help key="list-change" label={L.one.cols.h1} tabbable={false} /></th>
            <th scope="col" class="r">{L.one.cols.h6}<Help key="list-change" label={L.one.cols.h6} tabbable={false} /></th>
            <th scope="col" class="r">{L.one.cols.d1}<Help key="list-change" label={L.one.cols.d1} tabbable={false} /></th>
            <th scope="col" class="r">{L.one.cols.moneyThen}<Help key="list-money" label={L.one.cols.moneyThen} tabbable={false} /></th>
            <th scope="col" class="r">{L.one.cols.moneyDay}<Help key="list-gone" label={L.one.cols.moneyDay} tabbable={false} /></th>
          </tr></thead>
          <tbody>
            {#each data.tokens as t (t.member)}
              <tr>
                <td>{t.name ?? t.symbol ?? t.member}<small>{t.kind === 'pool' ? short(t.member) : t.member} · {data.day === t.first_seen_at.slice(0, 10) ? t.first_seen_at.slice(11, 16) + ' UTC' : ''}</small></td>
                <td class="r" data-label={L.one.cols.h1}>{cell(t.at['1h'])}</td>
                <td class="r" data-label={L.one.cols.h6}>{cell(t.at['6h'])}</td>
                <td class="r" data-label={L.one.cols.d1}>{cell(t.at['24h'])}</td>
                <td class="r" data-label={L.one.cols.moneyThen}>{money(t.money_then)}</td>
                <td class="r" data-label={L.one.cols.moneyDay}>{money(t.at['24h']?.money)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </section>
{/if}
