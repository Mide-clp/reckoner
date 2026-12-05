<!-- How it works (PLAN-v3 redraw 12, prototype methodv3.js): one pattern for all three features, each in that grammar,
     then what is rebuilt from history and where the data comes from. -->
<script lang="ts">
  import { listsCard } from '#lib/api';
  import { APP } from '#lib/copy/app';
  import { method as M } from '#lib/copy/method';
  import Help from '#lib/components/Help.svelte';

  // the "gone" rule is the report card's own words, so the page and the numbers never disagree
  let gone = $state('pool money under $1,000, or 90% of its pool money lost since it first appeared, at any check within 24 hours');
  listsCard().then((c) => { if (c.gone_rule) gone = c.gone_rule; }).catch(() => {});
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
  <div class="src">
    {#each M.src.parts as [name, paths] (name)}<div><b>{name}</b>{#each paths as x (x)}<code>{x}</code>{/each}</div>{/each}
  </div>
</section>


<style>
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
  ul { margin: 8px 0 0; padding-left: 20px; } li { margin: 0 0 6px; }
  .src { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; }
  .src div { display: flex; flex-direction: column; gap: 4px; }
  .src b { font: 600 14px/20px var(--sans); margin-bottom: 2px; }
  code { font: 400 12.5px/18px var(--mono); color: var(--ink); overflow-wrap: anywhere; }
  @media (max-width: 1023px) { .three, .src { grid-template-columns: 1fr; } }
</style>
