<!-- How it works: one pattern for all three features, each in that grammar,
     then what is rebuilt from history and where the data comes from. -->
<script lang="ts">
  import Credit from '#lib/components/Credit.svelte';
  import { listsCard, venues, type FoundPad } from '#lib/api';
  import { longDate } from '#lib/format';
  import { APP } from '#lib/copy/app';
  import { method as M } from '#lib/copy/method';
  import Help from '#lib/components/Help.svelte';
  import MyWallet from '#lib/components/MyWallet.svelte';
  import { me } from '#lib/me.svelte';
  import { signin } from '#lib/copy/shell';

  // the "gone" rule is the report card's own words, so the page and the numbers never disagree
  let gone = $state('pool money under $1,000, or 90% of its pool money lost since it first appeared, at any check within 24 hours');
  listsCard().then((c) => { if (c.gone_rule) gone = c.gone_rule; }).catch(() => {});
  let found = $state<FoundPad[] | null>(null);
  let readAt = $state<string | null>(null);
  venues().then((v) => { found = v.launchpads; readAt = v.venues_read; }).catch(() => { found = []; });
  // launchpads with tokens come first; more than three with none in the last day fold under one line
  const quiet = (p: FoundPad) => !p.active && p.tokens === 0;
  const foundQuiet = $derived((found ?? []).filter(quiet));
  const foundShown = $derived(foundQuiet.length > 3 ? (found ?? []).filter((p) => !quiet(p)) : (found ?? []));
  let quietOpen = $state(false);
  const venueName = (p: FoundPad) => found?.find((x) => x.id !== p.id && x.venue === p.venue && x.origin === 'configured')?.name ?? p.venue_name ?? p.venue;
  const parts = $derived([
    { id: 'lists', ...M.lists, rows: M.lists.rows(gone), href: '/' },
    { id: 'launchpads', ...M.pads, href: '/launchpads' },
    { id: 'narratives', ...M.narr, href: '/narratives' },
  ]);
</script>

<svelte:head><title>{M.title} · {APP}</title></svelte:head>

<section class="hb solo" aria-labelledby="verdict">
  <p class="promise">{M.title}</p>
  <h1 id="verdict">{M.head} <span>{M.sub}</span></h1>
  <p class="tour"><a class="btn accent" href="/guide">{M.tour}</a><span>{M.tourLine}</span></p>
</section>

<div class="three">
  {#each parts as p (p.id)}
    <section id={p.id} aria-labelledby={`m-${p.id}`}>
      <h2 id={`m-${p.id}`}>{p.h}<Help key="m-part" label={p.h} /></h2>
      <p class="g">{p.q}</p>
      <dl>
        {#each p.rows as [dt, dd] (dt)}<div><dt>{dt}</dt><dd>{dd}</dd></div>{/each}
      </dl>
      <a class="go" href={p.href}>{p.go}</a>
    </section>
  {/each}
</div>

<section class="blk" id="before" aria-labelledby="m-before">
  <h2 id="m-before">{M.before.h}<Help key="m-before" label={M.before.h} /></h2>
  <p class="lead">{M.before.lead}</p>
  <ul>
    <li><b>{M.before.own[0]}</b> {M.before.own[1]}</li>
    <li><b>{M.before.rebuilt[0]}</b> {M.before.rebuilt[1]}</li>
  </ul>
</section>

<section class="blk" id="sources" aria-labelledby="m-src">
  <h2 id="m-src">{M.src.h}<Help key="m-sources" label={M.src.h} /></h2>
  <p class="lead">{M.src.lead}</p>
  <Credit of={['coingecko', 'geckoterminal', 'solana']} logo variant="full" />
  <div class="src">
    {#each M.src.parts as [name, what] (name)}<div><b>{name}</b><span>{what}</span></div>{/each}
  </div>
</section>

{#snippet foundRow(p: FoundPad)}
  <tr><td><b>{p.name}</b></td><td>{M.found.how(p.origin, venueName(p))}</td><td>{p.origin === 'configured' || !p.added_at ? '' : longDate(p.added_at)}</td><td class="num">{M.found.tokens(p.tokens, p.active, p.origin === 'configured' && !!found?.some((x) => x.id !== p.id && x.venue === p.venue))}</td></tr>
{/snippet}

<section class="blk" id="found" aria-labelledby="m-found">
  <div class="bh"><h2 id="m-found">{M.found.h}<Help key="m-found" label={M.found.h} /></h2>{#if readAt}<span class="meta">{M.found.meta(longDate(readAt))}</span>{/if}</div>
  <p class="lead">{M.found.lead}</p>
  {#if found && found.length}
    <div class="scrollx">
      <table class="t plain">
        <thead><tr>
          <th scope="col">{M.found.cols.pad}<Help key="col-found-pad" label={M.found.cols.pad} tabbable={false} /></th>
          <th scope="col">{M.found.cols.how}<Help key="col-found-how" label={M.found.cols.how} tabbable={false} /></th>
          <th scope="col">{M.found.cols.since}<Help key="col-found-since" label={M.found.cols.since} tabbable={false} /></th>
          <th scope="col" class="num">{M.found.cols.tokens}<Help key="col-found-tokens" label={M.found.cols.tokens} tabbable={false} /></th>
        </tr></thead>
        <tbody>
          {#each foundShown as p (p.id)}{@render foundRow(p)}{/each}
          {#if foundQuiet.length > 3}
            <tr class="fold"><td colspan="4"><button type="button" aria-expanded={quietOpen} onclick={() => (quietOpen = !quietOpen)}>{quietOpen ? M.found.foldHide(foundQuiet.length) : M.found.foldShow(foundQuiet.length)}</button></td></tr>
            {#if quietOpen}{#each foundQuiet as p (p.id)}{@render foundRow(p)}{/each}{/if}
          {/if}
        </tbody>
      </table>
    </div>
  {:else if found}<p class="lead">{M.found.none}</p>{/if}
</section>

<section class="blk" id="privacy" aria-labelledby="m-priv">
  <div class="bh"><h2 id="m-priv">{M.privacy.h}<Help key="m-privacy" label={M.privacy.h} /></h2><span class="meta">{M.privacy.meta}</span></div>
  <div class="scrollx">
    <table class="t plain">
      <thead><tr>
        <th scope="col">{M.privacy.cols.who}<Help key="col-priv-who" label={M.privacy.cols.who} tabbable={false} /></th>
        <th scope="col">{M.privacy.cols.what}<Help key="col-priv-what" label={M.privacy.cols.what} tabbable={false} /></th>
        <th scope="col">{M.privacy.cols.long}<Help key="col-priv-long" label={M.privacy.cols.long} tabbable={false} /></th>
      </tr></thead>
      <tbody>{#each M.privacy.rows as [who, what, long], i (i)}<tr><td><b>{who}</b></td><td>{what}</td><td>{long}</td></tr>{/each}</tbody>
    </table>
  </div>
  {#if me.ready && me.wallet}<MyWallet wallet={me.wallet} />{:else if me.ready}<p class="lead"><b>{signin.del}</b> {M.privacy.delOut}</p>{/if}
  <p class="lead">{M.privacy.foot}</p>
</section>


<style>
  .tour { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; margin: 16px 0 0; font: 400 14px/20px var(--sans); color: var(--soft); }
  .three { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px; margin: 8px 0 36px; }
  .three section { padding: 20px 22px; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); display: flex; flex-direction: column; scroll-margin-top: calc(var(--np, 56px) + 16px); }
  .three h2 { font: 600 20px/28px var(--serif); margin: 0; }
  .three .g { font: 500 15px/22px var(--sans); color: var(--accent-ink); margin: 4px 0 14px; }
  dl { margin: 0 0 16px; flex: 1; }
  dl div { padding: 10px 0; border-top: 1px solid var(--border); }
  dt { font: 600 14px/20px var(--sans); margin: 0 0 2px; }
  dd { margin: 0; font: 400 14px/21px var(--sans); color: var(--soft); }
  .go { font: 500 14px/20px var(--sans); }
  .blk { margin: 0 0 32px; max-width: 60em; }
  .blk h2 { font: 600 18px/26px var(--serif); margin: 0 0 8px; }
  .lead { margin: 0 0 10px; color: var(--soft); }
  .bh { display: flex; gap: 6px 20px; align-items: baseline; flex-wrap: wrap; margin: 0 0 8px; }
  .bh h2 { margin: 0; }
  .meta { font: 400 13px/18px var(--sans); color: var(--soft); }
  tr.fold td { padding: 0; background: var(--surface-2); }
  tr.fold button { width: 100%; text-align: left; padding: 12px 16px; font: 500 14px/20px var(--sans); color: var(--ink); background: none; border: 0; cursor: pointer; text-decoration: underline; text-decoration-color: var(--border-strong); text-underline-offset: 3px; }
  tr.fold button:hover { text-decoration-color: var(--ink); }
  #found, #privacy { scroll-margin-top: calc(var(--np, 56px) + 16px); }
  ul { margin: 8px 0 0; padding-left: 20px; } li { margin: 0 0 6px; }
  .src { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; }
  .src div { display: flex; flex-direction: column; gap: 4px; }
  .src b { font: 600 14px/20px var(--sans); margin-bottom: 2px; }
  .src span { font: 400 14px/21px var(--sans); color: var(--soft); }
  @media (max-width: 1023px) { .three, .src { grid-template-columns: 1fr; } }
</style>
