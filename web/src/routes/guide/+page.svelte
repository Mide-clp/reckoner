<!-- The Guide, "A tour of {APP}". One drawn model, built part by
     part and then travelled by three journeys. The drawing is the engine in #lib/guide/engine.ts; the words are in
     #lib/copy/guide.ts; the figures come from the app's own API (#lib/guide/data.ts). Under the drawing: How to use it,
     The whole (three stills and the parts list), one line each for the rest, and All terms. -->
<script lang="ts">
  import { replaceState } from '$app/navigation';
  import { APP } from '#lib/copy/app';
  import { guide as G, slug } from '#lib/copy/guide';
  import Help from '#lib/components/Help.svelte';
  import { loadGuideData, type GuideData } from '#lib/guide/data';
  import { mountGuide } from '#lib/guide/engine';
  import '#lib/guide/guide.css';

  let data = $state<GuideData | null>(null);
  let root = $state<HTMLElement | null>(null);
  loadGuideData().then((d) => (data = d));

  const terms = G.words.reduce((k: number, g: [string, unknown[]]) => k + g[1].length, 0);
  // the address bar follows the drawing (?step=, ?view=, ?detail=) without a navigation
  function setUrl(u: string) { try { replaceState(u, {}); } catch { /* the router is not ready yet */ } }

  $effect(() => {
    if (!root || !data) return;
    return mountGuide(root, { G, APP, live: data.live, rows: data.rows, lists: data.lists, random: data.random, pads: data.pads, attribution: data.attribution, setUrl });
  });
</script>

<svelte:head><title>A tour of {APP} · {APP}</title></svelte:head>

<div class="gpage">
  <p class="crumbs"><a href="/method">How it works</a> › A tour of {APP}</p>
  <div class="dateline"><span class="lab">Guide</span><span class="lab">A tour of {APP}</span></div>
  <div class="lede">
    <h1>How {APP} works: <b>something is listed, launched or named on a date</b>, and {APP} counts what happened next.</h1>
    <div class="side">Click any part to see what it means for you and where you meet it in the app.</div>
  </div>

  {#if !data}
    <p class="gload" role="status">Loading the tour.</p>
  {:else}
    <div bind:this={root}>
      <div data-gx-host></div>
      <div class="gbelow">
        <section class="gsec" id="use">
          <h2>How to use it <Help key="guide-use" label="How to use it" tabbable={false} /></h2>
          <ol class="use">
            {#each G.use as u (u.action)}
              <li><b>{u.page}</b><a class="btn2 q" href={u.href}>{u.action}</a></li>
            {/each}
          </ol>
        </section>
        <section class="gsec" id="whole">
          <h2>The whole <Help key="guide-whole" label="The whole" tabbable={false} /></h2>
          <ol class="stills">
            {#each G.views as t (t.key)}
              <li><button type="button" data-still={t.key} aria-label="{t.name}: {t.line}"><span class="sv" data-sv={t.key}></span><span class="t"><b>{t.name}</b></span></button></li>
            {/each}
          </ol>
          <table class="gt bomt">
            <thead><tr>
              <th>No.</th>
              <th>Part <Help key="guide-part" label="Part" tabbable={false} /></th>
              <th>For you <Help key="guide-for-you" label="For you" tabbable={false} /></th>
              <th>Where <Help key="guide-where" label="Where" tabbable={false} /></th>
            </tr></thead>
            <tbody>
              {#each G.parts as p (p.n)}
                <tr data-part={p.n}><td><span class="bn">{p.n}</span></td><td>{p.name}</td><td class="s">{p.line}</td><td class="s"><a href={p.where.href}>{p.where.page}</a></td></tr>
              {/each}
            </tbody>
          </table>
        </section>
        <section class="gsec rest" id="rest">
          <p class="never1"><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M8 1.5 13.5 4v4c0 3.2-2.4 5.5-5.5 6.5C4.9 13.5 2.5 11.2 2.5 8V4z" /><path d="m5.5 8 2 2 3-3.5" /></svg>{G.neverLine}</p>
          <p class="att1"><span><b>{data.attribution}.</b> {G.sourcesLine} {data.live.mode_line ?? ''}</span></p>
          <p class="words1"><button type="button" class="lnk" data-words>{G.wordsName} ({terms})</button></p>
        </section>
        <dialog class="gwords" id="words" aria-label={G.wordsName}>
          <div class="gw-head"><h2>{G.wordsName}</h2><button type="button" class="btn2 q" data-wclose>Close</button></div>
          <div class="gloss">
            {#each G.words as g (g[0])}
              <div><h4>{g[0]}</h4><dl>
                {#each g[1] as wd (wd[0])}<dt id="term-{slug(wd[0])}">{wd[0]}</dt><dd>{wd[1]}</dd>{/each}
              </dl></div>
            {/each}
          </div>
        </dialog>
        <div class="tpop" role="dialog" aria-modal="false" hidden><b></b><span></span><button type="button" class="lnk" data-words>In {G.wordsName} <span aria-hidden="true">›</span></button></div>
      </div>
    </div>
  {/if}
</div>

<style>
  .gload { color: var(--soft); font: 400 14px/21px var(--sans); padding: 24px 0; }
</style>
