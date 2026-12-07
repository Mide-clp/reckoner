<!-- The wallet result: a pasted wallet's last 100 trades, each buy matched to a
     token that was on one of the recorded lists that UTC day. Reads GET /api/wallet/{w}/listed-buys. The address is
     not stored. ?view=narratives is the Narratives held tab: GET /api/wallet/{w}/narratives joined with
     /api/narratives/named for each narrative's stage and numbers. -->
<script lang="ts">
  import { me } from '#lib/me.svelte';
  import Follow from '#lib/components/Follow.svelte';
  import { following } from '#lib/copy/shell';
  import { signin } from '#lib/copy/shell';
  import Credit from '#lib/components/Credit.svelte';
  import NotFound from '#lib/components/NotFound.svelte';
  import { page } from '$app/state';
  import { listedBuys, walletNarratives, named, Refused, type ListedBuys, type WalletNarratives, type Named, type Holding } from '#lib/api';
  import { chg, said, date, longDate, time, usd as money } from '#lib/format';
  import { lists as L } from '#lib/copy/lists';
  import Help from '#lib/components/Help.svelte';
  import Stage from '#lib/components/Stage.svelte';
  import MyWallet from '#lib/components/MyWallet.svelte';
  import ResetAt from '#lib/components/ResetAt.svelte';

  const T = L.w;
  const NAME: Record<string, string> = L.rows;
  const addr = $derived(page.params.w ?? '');
  const short = $derived(addr.length > 10 ? `${addr.slice(0, 4)}…${addr.slice(-4)}` : addr);

  const view = $derived(page.url.searchParams.get('view') === 'narratives' ? 'narratives' : 'lists');
  const N = T.narr;

  let data = $state<ListedBuys | null>(null);
  let nd = $state<{ w: WalletNarratives; all: Named[] } | null>(null);
  let refused = $state('');
  // a daily limit: trying again today does not help, so no Try again
  let daily = $state(false);
  let resetsAt = $state<string | null>(null);
  let failed = $state(false);
  function load(w: string, v: string) {
    data = null; nd = null; refused = ''; daily = false; failed = false;
    const no = (e: unknown) => (e instanceof Refused ? ((refused = e.message), (daily = e.status === 429), (resetsAt = e.resetsAt)) : (failed = true));
    if (v === 'narratives') Promise.all([walletNarratives(w), named()]).then(([x, a]) => (nd = { w: x, all: a.named })).catch(no);
    else listedBuys(w).then((d) => (data = d)).catch(no);
  }
  // an address is 32 to 44 base58 letters and digits; anything else is not looked up
  const valid = $derived(/^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(addr));
  $effect(() => { if (valid) load(addr, view); });
  const ready = $derived(view === 'narratives' ? !!nd : !!data);
  const readAt = $derived(view === 'narratives' ? nd?.w.read_at : data?.read_at);
  // each held narrative with its numbers; fading and ended named in the headline
  const held = $derived(nd ? nd.w.held.map((h) => ({ h, x: nd!.all.find((x) => x.id === h.call_id) })).filter((r) => r.x) as { h: WalletNarratives['held'][number]; x: Named }[] : []);
  const fading = $derived(held.filter((r) => r.x.stage_now === 'fading' || r.x.stage_now === 'ended').map((r) => r.x.name));

  // the whole holding: worth under the dust line, or not known, is folded away, never left out
  const dusty = (h: Holding, line: number) => h.value_usd == null || h.value_usd < line;
  const worth = (h: Holding) => (h.value_usd == null ? N.notKnown : h.value_usd < 1 ? `$${h.value_usd.toFixed(2)}` : money(h.value_usd));
  let showDust = $state({ listed: false, unlisted: false });
  // long groups show 25 rows on a desk and 10 on a phone, then a button for the rest worth $1 or more
  let open = $state({ listed: false, unlisted: false });
  let show = $state(25);
  $effect(() => { const m = window.matchMedia('(min-width: 768px)'); const set = () => (show = m.matches ? 25 : 10); set(); m.addEventListener('change', set); return () => m.removeEventListener('change', set); });
  const own = $derived(!!me.wallet && me.wallet === addr);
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

<svelte:head><title>{view === 'narratives' ? T.titleNarr : T.title}</title></svelte:head>

{#snippet addrLine()}
  <p class="addr"><span>{T.crumb} <code>{short}</code></span><span>{T.checked(time(readAt))}</span><Credit inline of={['geckoterminal', 'coingecko']} />{#if me.wallet !== addr}<Follow kind="wallet" id={addr} name={following.walletName(short)} />{/if}</p>
{/snippet}
{#snippet tabs()}
  <nav class="tabs2" aria-label={T.tabs.aria}>
    <a href={`/wallet/${addr}`} aria-current={view === 'lists' ? 'page' : undefined}>{T.tabs.lists}</a>
    <a href={`/wallet/${addr}?view=narratives`} aria-current={view === 'narratives' ? 'page' : undefined}>{T.tabs.narratives(own)}</a>
  </nav>
{/snippet}

{#if valid}<p class="crumbs"><a href={view === 'narratives' ? '/narratives' : '/'}>{view === 'narratives' ? T.crumbNarr : T.crumbHome}</a> › {T.crumb} {short}</p>{/if}

{#if !valid}
  <NotFound what="wallet" />
{:else if failed}
  <section class="err"><h1>{L.wallet.failed}</h1><p><button class="btn accent" onclick={() => load(addr, view)}>{T.tryAgain}</button></p></section>
{:else if refused}
  {#if /sign in/i.test(refused)}
    <section class="err"><h1>{refused}</h1>{#if daily}<p>{following.moreAt} <ResetAt at={resetsAt} />.</p>{/if}<p><button class="btn accent" onclick={() => window.dispatchEvent(new Event('sign-in'))}>{signin.button}</button> <a href="/">{T.linkLists}</a></p></section>
  {:else}
    <section class="err"><h1>{refused}</h1>{#if daily}<p>{following.moreAt} <ResetAt at={resetsAt} />.</p>{/if}<p>{#if !daily}<button class="btn accent" onclick={() => load(addr, view)}>{T.tryAgain}</button> {/if}<a href="/">{T.linkLists}</a></p></section>
  {/if}
{:else if !ready}
  <section class="hb solo" aria-busy="true"><p role="status" class="note2">{view === 'narratives' ? N.loading : L.wallet.loading}</p><div class="sk sk-h"></div><div class="sk sk-t"></div></section>
{:else if view === 'narratives' && nd}
  {@const w = nd.w}
  {@const sum = (g: string) => w.holdings.filter((h) => h.group === g).reduce((a, h) => a + (h.value_usd ?? 0), 0)}
  {@const parts = [['g1', 'nh-h', N.bar.named, sum('named')], ['g2', 'ls-h', N.bar.listed, sum('listed')], ['g3', 'ul-h', N.bar.unlisted, sum('unlisted')]] as [string, string, string, number][]}
  <section class="hb solo lh" aria-labelledby="verdict">
    <h1 id="verdict">{N.whole(own, w.tokens, w.worth_usd)} <span>{N.split(w.coins_in, w.coins_out, w.not_coins)}{held.length ? ' ' + N.fading(fading) : ''}</span></h1>
    {@render addrLine()}
  </section>
  {@render tabs()}
  {#if w.worth_usd > 0}
    <figure class="whole" aria-label={N.bar.aria}>
      <div class="wbar" aria-hidden="true">{#each parts as [c, , lab, v] (c)}{#if v > 0}<i class={c} style="width: {(100 * v / w.worth_usd).toFixed(2)}%" title="{lab}: {money(v)}"></i>{/if}{/each}</div>
      <figcaption class="wkey">{#each parts as [c, id, lab, v] (c)}<span><i class={c}></i><a href="#{id}">{lab}</a> <b>{money(v)}</b></span>{/each}</figcaption>
    </figure>
    {#if w.total > w.tokens}<p class="note2 partial">{N.partial(own, w.tokens, w.total)}</p>{/if}
  {/if}
  <section class="blk" aria-labelledby="nh-h">
    <div class="bh"><h2 id="nh-h">{N.tableH}<Help key="w-narr-h" label={N.tableH} /></h2>{#if held.length}<span class="meta">{N.meta(date(w.read_at.slice(0, 10)), w.coins_out)}</span>{/if}</div>
    {#if !held.length}
      <div class="empty1"><b>{N.namedNone}</b><p>{N.follows(nd.all.length)} <a href="/narratives">{N.noneLink}</a>.</p></div>
    {:else}
      <div class="scrollx">
        <table class="t">
          <thead><tr>
            <th scope="col">{N.cols.name}<Help key="col-narr" label={N.cols.name} tabbable={false} /></th>
            <th scope="col">{N.cols.stage}<Help key="narr-stage" label={N.cols.stage} tabbable={false} /></th>
            <th scope="col">{N.cols.coins}<Help key="col-held" label={N.cols.coins} tabbable={false} /></th>
            <th scope="col" class="r">{N.cols.worth}<Help key="col-worth" label={N.cols.worth} tabbable={false} /></th>
            <th scope="col" class="r">{N.cols.since}<Help key="narr-since" label={N.cols.since} tabbable={false} /></th>
            <th scope="col">{N.cols.signs}<Help key="narr-signs" label={N.cols.signs} tabbable={false} /></th>
          </tr></thead>
          <tbody>
            {#each held as r (r.h.call_id)}
              {@const hit = r.x.warning_signs.filter((s) => s.hit).length}
              <tr>
                <td><a class="nm" href={`/narratives/${r.x.id}`}>{r.x.name}</a></td>
                <td data-label={N.cols.stage}><Stage stage={r.x.stage_now} /></td>
                <td data-label={N.cols.coins}>{r.h.coins.map((c) => c.symbol || c.coin).join(', ')}</td>
                <td class="r" data-label={N.cols.worth}>{r.h.worth_usd != null ? money(r.h.worth_usd) : ''}</td>
                <td class="r" data-label={N.cols.since}>{r.x.since_series.length > 1 && r.x.since != null ? chg(r.x.since) : T.notYet}</td>
                <td data-label={N.cols.signs}><span class="pips" aria-hidden="true">{#each r.x.warning_signs as s (s.key)}<i class={s.hit ? 'broken' : 'holding'}></i>{/each}</span>{N.of(hit, r.x.warning_signs.length)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <p class="note2">{N.note}</p>
    {/if}
    <Credit of={['coingecko']} />
  </section>

  {@const listed = w.holdings.filter((h) => h.group === 'listed')}
  {@const unlisted = w.holdings.filter((h) => h.group === 'unlisted')}
  {#if listed.length}
    {@const big = listed.filter((h) => !dusty(h, w.dust_usd))}
    {@const small = listed.filter((h) => dusty(h, w.dust_usd))}
    {@const rows = [...(open.listed ? big : big.slice(0, show)), ...(showDust.listed ? small : [])]}
    <section class="blk" aria-labelledby="ls-h">
      <div class="bh"><h2 id="ls-h">{N.listedH}<Help key="w-listed-h" label={N.listedH} /></h2><span class="meta">{N.listedMeta}</span></div>
      <div class="scrollx">
        <table class="t">
          <thead><tr>
            <th scope="col">{N.cols2.coin}</th>
            <th scope="col" class="r">{N.cols2.worth}<Help key="col-worth" label={N.cols2.worth} tabbable={false} /></th>
            <th scope="col">{N.cols2.groups}<Help key="col-coin-groups" label={N.cols2.groups} tabbable={false} /></th>
          </tr></thead>
          <tbody>
            {#each rows as h, i (h.coin + ':' + i)}
              <tr>
                <td><a class="nm" href={`https://www.coingecko.com/en/coins/${h.coin}`} rel="noopener" target="_blank">{h.symbol || h.coin}</a>{#if h.name && h.name !== h.symbol}<small>{h.name}</small>{/if}</td>
                <td class="r" data-label={N.cols2.worth}>{worth(h)}</td>
                <td data-label={N.cols2.groups}>{#if h.categories?.length}{h.categories.join(', ')}{:else}<span class="soft">{N.noGroup}</span>{/if}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if !open.listed && big.length > show}<p class="fold"><button type="button" class="linkb" onclick={() => (open.listed = true)}>{N.more(big.length - show)}</button></p>{/if}
      {#if small.length}<p class="fold"><button type="button" class="linkb" onclick={() => (showDust.listed = !showDust.listed)}>{showDust.listed ? N.dustHide : N.dust(small.length)}</button></p>{/if}
      <p class="note2">{N.listedNote}</p>
      <Credit of={['coingecko']} />
    </section>
  {/if}
  {#if unlisted.length}
    {@const big = unlisted.filter((h) => !dusty(h, w.dust_usd))}
    {@const small = unlisted.filter((h) => dusty(h, w.dust_usd))}
    {@const rows = [...(open.unlisted ? big : big.slice(0, show)), ...(showDust.unlisted ? small : [])]}
    {@const anyPad = unlisted.some((h) => h.launchpad)}
    <section class="blk" aria-labelledby="ul-h">
      <div class="bh"><h2 id="ul-h">{N.unlistedH}<Help key="w-unlisted-h" label={N.unlistedH} /></h2><span class="meta">{N.unlistedMeta}</span></div>
      {#if !anyPad}<p class="note2 above">{w.launches_from ? N.noneChecked(longDate(w.launches_from)) : N.noneCheckedNoDate}</p>{/if}
      <div class="scrollx">
        <table class="t">
          <thead><tr>
            <th scope="col">{N.cols2.token}</th>
            <th scope="col" class="r">{N.cols2.worth}<Help key="col-worth" label={N.cols2.worth} tabbable={false} /></th>
            {#if anyPad}<th scope="col">{N.cols2.pad}<Help key="col-pad-from" label={N.cols2.pad} tabbable={false} /></th>{/if}
            <th scope="col" class="r">{N.cols2.pool}<Help key="col-pool-last" label={N.cols2.pool} tabbable={false} /></th>
            <th scope="col">{N.cols2.state}<Help key="col-trading" label={N.cols2.state} tabbable={false} /></th>
          </tr></thead>
          <tbody>
            {#each rows as h, i (h.mint + ':' + i)}
              <tr>
                <td><b>{h.symbol || `${(h.mint ?? '').slice(0, 4)}…`}</b>{#if h.name && h.name !== h.symbol}<small>{h.name}</small>{/if}</td>
                <td class="r" data-label={N.cols2.worth}>{worth(h)}</td>
                {#if anyPad}<td data-label={N.cols2.pad}>{#if h.launchpad}<a href={`/launchpad/${h.launchpad.id}`}>{h.launchpad.name}</a>{:else}<span class="soft">{N.notChecked}</span>{/if}</td>{/if}
                <td class="r" data-label={N.cols2.pool}>{#if h.pool_usd != null}{money(h.pool_usd)}<small>{h.checked_at ? N.on(day(h.checked_at)) : N.now}</small>{:else}<span class="soft">{N.notKnown}</span>{/if}</td>
                <td data-label={N.cols2.state}>{#if h.trading === true}<span class="og kept"><svg viewBox="0 0 12 12" aria-hidden="true"><path d="M2.5 6.5 5 9l4.5-6" /></svg>{N.trading}</span>{:else if h.trading === false}<span class="og gone"><svg viewBox="0 0 12 12" aria-hidden="true"><path d="M3 3l6 6M9 3 3 9" /></svg>{N.below(money(w.line_usd))}</span>{:else}<span class="soft">{N.notKnown}</span>{/if}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if !open.unlisted && big.length > show}<p class="fold"><button type="button" class="linkb" onclick={() => (open.unlisted = true)}>{N.more(big.length - show)}</button></p>{/if}
      {#if small.length}<p class="fold"><button type="button" class="linkb" onclick={() => (showDust.unlisted = !showDust.unlisted)}>{showDust.unlisted ? N.dustHide : N.dust(small.length)}</button></p>{/if}
      <p class="note2">{N.unlistedNote(money(w.line_usd), anyPad, own)}</p>
      <Credit of={['coingecko', 'geckoterminal']} />
    </section>
  {/if}
  <p class="links"><a href={`/wallet/${addr}`}>{N.linkLists}</a><a href="/narratives">{N.linkAll}</a></p>
{:else if data}
  {@const d = data}
  <section class="hb solo lh" aria-labelledby="verdict">
    {#if d.listed.length}
      <h1 id="verdict">{T.head(d.tokens)} <span>{sub(d)}{d.other_buys ? ' ' + T.others(d.other_buys) : ''}</span></h1>
    {:else}
      <h1 id="verdict">{d.trades === 0 ? L.wallet.noTrades : L.wallet.none(d.lists_from ? longDate(d.lists_from) : '')}</h1>
    {/if}
    {@render addrLine()}
  </section>
  {@render tabs()}

  {#if !d.listed.length}
    <div class="empty1"><b>{d.trades === 0 ? T.noTradesH : T.noneH}</b><p>{d.trades === 0 ? T.noTrades : T.none(d.lists_from ? longDate(d.lists_from) : '')} <a href="/">{T.noneLink}</a>.</p></div>
  {:else}
    <div class="cmp2">
      <div><b>{d.mean_24h != null ? chg(d.mean_24h) : T.notYet}</b><span>{T.fig.avg(d.with_change || d.tokens)}</span></div>
      <div><b>{d.gone_of ? `${d.gone} of ${d.gone_of}` : T.notYet}</b><span>{T.fig.gone(d.gone_of || d.tokens)}</span></div>
      <div><b>{d.other_buys}</b><span>{T.fig.others}</span></div>
    </div>
    <section class="blk" aria-labelledby="lb-h">
      <div class="bh"><h2 id="lb-h">{T.tableH}<Help key="w-buys" label={T.tableH} /></h2><span class="meta">{T.tableMeta}</span></div>
      <div class="scrollx">
        <table class="t">
          <thead><tr>
            <th scope="col">{T.cols.token}<Help key="col-w-token" label={T.cols.token} tabbable={false} /></th>
            <th scope="col">{T.cols.bought}<Help key="col-bought" label={T.cols.bought} tabbable={false} /></th>
            <th scope="col" class="r">{T.cols.paid}<Help key="col-paid" label={T.cols.paid} tabbable={false} /></th>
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
      <p class="note2">{T.note}{d.other_buys ? ' ' + T.othersNote(d.other_buys) : ''}</p>
      <Credit of={['geckoterminal', 'coingecko']} />
    </section>
  {/if}
  {#if d.others?.length}
    <section class="blk" aria-labelledby="ob-h">
      <div class="bh"><h2 id="ob-h">{T.othersH}<Help key="w-others-h" label={T.othersH} /></h2><span class="meta">{T.othersMeta}</span></div>
      <div class="scrollx">
        <table class="t">
          <thead><tr>
            <th scope="col">{T.oCols.token}</th>
            <th scope="col">{T.oCols.pad}<Help key="col-pad-from" label={T.oCols.pad} tabbable={false} /></th>
            <th scope="col" class="r">{T.oCols.buys}<Help key="col-buys" label={T.oCols.buys} tabbable={false} /></th>
            <th scope="col" class="r">{T.oCols.paid}<Help key="col-paid" label={T.oCols.paid} tabbable={false} /></th>
            <th scope="col">{T.oCols.last}<Help key="col-last-bought" label={T.oCols.last} tabbable={false} /></th>
          </tr></thead>
          <tbody>
            {#each d.others as o (o.mint)}
              <tr>
                <td><b>{o.symbol || o.name || `${o.mint.slice(0, 4)}…`}</b>{#if o.name && o.symbol && o.name !== o.symbol}<small>{o.name}</small>{/if}</td>
                <td data-label={T.oCols.pad}>{#if o.launchpad}<a href={`/launchpad/${o.launchpad.id}`}>{o.launchpad.name}</a>{:else if o.coin}<span class="soft">{T.listedCoin}</span>{:else}<span class="soft">{T.unknownToken}</span>{/if}</td>
                <td class="r" data-label={T.oCols.buys}>{o.buys}</td>
                <td class="r" data-label={T.oCols.paid}>{o.paid_usd != null ? usd(o.paid_usd) : ''}</td>
                <td data-label={T.oCols.last}>{day(o.last_bought_at)}, {hm(o.last_bought_at)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <Credit of={['geckoterminal']} />
    </section>
  {/if}
  <p class="links"><a href={`/wallet/${addr}?view=narratives`}>{T.linkNarr(own)}</a><a href="/">{T.linkLists}</a></p>
{/if}
<MyWallet wallet={addr} />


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
  .nm { font-weight: 600; }
  .empty1 { padding: 22px; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); margin: 0 0 28px; max-width: 46em; }
  .empty1 b { display: block; font: 600 16px/22px var(--sans); margin-bottom: 4px; }
  .empty1 p { margin: 0; color: var(--soft); }
  .note2 { font: 400 13px/20px var(--sans); color: var(--soft); margin: 10px 0 0; max-width: 60em; }
  .sk-t { height: 300px; }
  .fold { margin: 10px 0 0; }
  .whole { margin: 0 0 28px; }
  .partial { margin: -18px 0 28px; }
  .wbar { display: flex; height: 14px; border-radius: 4px; overflow: hidden; background: var(--surface-2); gap: 2px; }
  .wbar i { display: block; min-width: 3px; }
  .g1 { background: var(--ink); } .g2 { background: var(--soft); } .g3 { background: repeating-linear-gradient(135deg, var(--accent) 0 3px, var(--accent-soft) 3px 6px); }
  .wkey { display: flex; gap: 6px 22px; flex-wrap: wrap; margin: 10px 0 0; font: 400 14px/20px var(--sans); color: var(--soft); }
  .wkey span { display: inline-flex; gap: 7px; align-items: center; }
  .wkey i { width: 12px; height: 12px; border-radius: 3px; display: inline-block; }
  .wkey b { color: var(--ink); font-weight: 600; } .wkey a { color: var(--soft); }
  .og.kept svg, .og.gone svg { width: 12px; height: 12px; stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round; }
  .note2.above { margin: 0 0 10px; }
  .linkb { background: none; border: 0; padding: 0; font: 500 14px/20px var(--sans); color: var(--ink); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
  @media (max-width: 1023px) { .lh h1 { font-size: 25px; line-height: 32px; } .cmp2 { grid-template-columns: 1fr; } }
</style>
