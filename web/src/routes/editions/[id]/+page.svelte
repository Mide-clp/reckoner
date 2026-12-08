<!-- One day's edition: the day in a sentence, the proof card with a real verify in this browser, what was not
     recorded, the day's three parts, its share card, how to quote and verify it without the app, and its files. -->
<script lang="ts">
  import { me } from '#lib/me.svelte';
  import { following as F } from '#lib/copy/shell';
  import Credit from '#lib/components/Credit.svelte';
  import NotFoundPage from '#lib/components/NotFound.svelte';
  import { page } from '$app/state';
  import { edition as readEdition, NotFound, type EditionDetail } from '#lib/api';
  import { longDate, n, time } from '#lib/format';
  import { edition as W } from '#lib/copy/editions';
  import { APP } from '#lib/copy/app';
  import { shell } from '#lib/copy/shell';
  import { lists as LC } from '#lib/copy/lists';
  import { STAGE } from '#lib/copy/narratives';
  import { PUBLIC_RPCS, REFUSES_BROWSERS, sha256Hex, verifyEdition, type Outcome } from '#lib/verify';
  import Help from '#lib/components/Help.svelte';
  import ShareCard from '#lib/components/ShareCard.svelte';

  let d = $state<EditionDetail | null>(null);
  let failed = $state<'gone' | 'error' | null>(null);
  let phase = $state<'idle' | 'run' | 'done'>('idle');
  let out = $state<Outcome | null>(null);
  let copied = $state(false);

  const id = $derived(page.params.id ?? '');
  let tries = $state(0); // Try again reads the edition once more, without reloading the page
  $effect(() => {
    const want = id;
    void tries;
    d = null; failed = null; phase = 'idle'; out = null; held = null;
    readEdition(want).then((x) => { if (want === id) d = x; }).catch((e) => (failed = e instanceof NotFound ? 'gone' : 'error'));
  });

  const v = $derived.by(() => {
    if (!d) return null;
    const e = d.edition, c = d.contents ?? null, sealed = e.memo_status === 'confirmed' && !!e.memo_signature;
    const sealedOn = e.memo_block_time ? longDate(e.memo_block_time) : '';
    const name = (k: string) => LC.rows[k as keyof typeof LC.rows] ?? k;
    const hit = c ? c.narratives.narratives.filter((x) => x.warning_signs.length > 0 || x.changed_from) : [];
    const pads = c ? [...c.launchpads.launchpads].filter((p) => p.launches > 0).sort((a, b) => b.launches - a.launches) : [];
    // made more than 36 hours after the day began: put together later from what was saved that day
    const late = Date.parse(e.made_at) - Date.parse(e.day) > 36 * 3600000;
    return { e, c, sealed, sealedOn, late, name, hit, quiet: c ? c.narratives.narratives.length - hit.length : 0, pads,
      cite: W.cite(e.day, time(e.made_at), e.sha256, sealed ? e.memo_signature : null) };
  });
  const pstate = $derived(!v ? 'none' : v.e.memo_status === 'sent' || v.e.memo_status === 'sending' ? 'sent' : !v.sealed ? 'none' : phase === 'run' ? 'run' : phase === 'done' && out ? (out.state === 'ok' ? 'ok' : out.state === 'unreachable' ? 'down' : 'bad') : 'wait');

  async function run() {
    if (!d || !v || phase === 'run') return;
    phase = 'run';
    // public nodes that answer browsers first; the app's own read of Solana only when none answers
    const pub = PUBLIC_RPCS[d.cluster] ?? [];
    const rpcs = [...(d.rpc_url ? [d.rpc_url] : []), ...pub.filter((x) => x !== d!.rpc_url)].filter((x) => !REFUSES_BROWSERS.includes(x.replace(/\/$/, '')));
    try {
      out = await verifyEdition({ prefix: d.memo_prefix, sha: v.e.sha256, datasetHref: d.files[0].url, signature: v.e.memo_signature!, relay: `/api/editions/${v.e.day}/record`, rpcs });
    } catch {
      out = { state: 'unreachable', file: '', memo: null, blockTime: null };
    }
    phase = 'done';
  }
  let held = $state<{ name: string; ok: boolean } | null>(null);
  let fileInput = $state<HTMLInputElement | null>(null);
  async function hold(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f || !v) return;
    held = { name: f.name, ok: (await sha256Hex(await f.arrayBuffer())) === v.e.sha256 };
  }
  async function copy() {
    if (!v) return;
    try { await navigator.clipboard.writeText(v.cite); copied = true; setTimeout(() => (copied = false), 1600); } catch { /* the citation stays on the page to select */ }
  }
  const explorer = (sig: string, cluster: string) => `https://explorer.solana.com/tx/${sig}${cluster === 'mainnet-beta' ? '' : `?cluster=${cluster}`}`;
  const shortHash = (h: string) => `${h.slice(0, 12)}…${h.slice(-8)}`;
  // what the day held for the things the reader follows; theirs alone, and not in the sealed files
  let mineRows = $state<{ kind: string; name: string; sentence: string; href: string }[]>([]);
  $effect(() => {
    const day = page.params.id, w = me.wallet;
    mineRows = [];
    if (!w || !day) return;
    fetch(`/api/me/editions/${day}`, { headers: { accept: 'application/json' } }).then((r) => (r.ok ? r.json() : null)).then((b) => { if (page.params.id === day) mineRows = b?.mine ?? []; }).catch(() => {});
  });
</script>

<svelte:head><title>{v ? W.title(v.e.day) : `Daily edition · ${APP}`}</title></svelte:head>

{#snippet glyph(k: string)}
  {#if k === 'ok'}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2.5 19.5 5.6v5.8c0 4.5-3.2 8-7.5 9.6-4.3-1.6-7.5-5.1-7.5-9.6V5.6z" /><path d="m8.6 12.2 2.5 2.5 4.7-5" /></svg>
  {:else if k === 'bad'}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2.5 19.5 5.6v5.8c0 4.5-3.2 8-7.5 9.6-4.3-1.6-7.5-5.1-7.5-9.6V5.6z" /><path d="m9.4 9.4 5.2 5.2M14.6 9.4l-5.2 5.2" /></svg>
  {:else if k === 'run'}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3.5a8.5 8.5 0 1 1-8.5 8.5" /></svg>
  {:else if k === 'wait' || k === 'sent' || k === 'down'}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2.5 19.5 5.6v5.8c0 4.5-3.2 8-7.5 9.6-4.3-1.6-7.5-5.1-7.5-9.6V5.6z" /></svg>
  {:else}<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="8.5" /><path d="M8.5 12h7" /></svg>{/if}
{/snippet}

{#if failed === 'gone'}
  <NotFoundPage what="edition" />
{:else if failed}
  <section class="err"><h1>{W.loadError}</h1><p><button class="btn quiet" onclick={() => tries++}>{shell.tryAgain}</button> <a href="/editions">{W.allLink}</a></p></section>
{:else if !v || !d}
  <section class="hb" aria-busy="true"><div><div class="sk sk-h"></div><div class="sk sk-h short"></div></div><div class="hcard"><div class="sk sk-card"></div></div></section>
{:else}
  {@const c = v.c}
  <p class="crumbs"><a href="/editions">{W.all}</a> › {longDate(v.e.day)}</p>
  <section class="hb" aria-labelledby="verdict">
    <div>
      <p class="promise">{W.promise(v.e.day)}</p>
      <h1 id="verdict">{c ? W.verdict(c.launchpads.all.launches, c.launchpads.every_launch_read) : W.missing}</h1>
      <p class="def">{@html v.sealed ? W.defSealed(v.sealedOn, v.late ? longDate(v.e.made_at) : '') : W.defNot}</p>
      <p class="days">{#if d.previous}<a href={`/editions/${d.previous}`}>‹ {W.older}</a>{/if}{#if d.next}<a href={`/editions/${d.next}`}>{W.newer} ›</a>{/if}</p>
    </div>
    <div class="hcard proof {pstate}" aria-live="polite">
      <div class="st">{@render glyph(pstate)}<b>{W.state[pstate as keyof typeof W.state]}</b><Help key="proof" label={W.state[pstate as keyof typeof W.state]} /></div>
      {#if pstate === 'none'}<p class="why">{W.why.none}</p>
      {:else if pstate === 'sent'}<p class="why">{W.why.sent}</p>
      {:else if pstate === 'wait'}<p class="why">{W.why.wait(v.sealedOn)}</p>
      {:else if pstate === 'down'}<p class="why">{W.why.rpc}</p>
      {:else if pstate === 'run'}<p class="why">{W.why.run}</p>
      {:else if pstate === 'ok'}<p class="why">{out?.via === 'relay' ? W.why.okThrough : W.why.okDirect}</p>
      {:else if pstate === 'bad'}<p class="why">{out?.state === 'file' ? W.why.badFile : `${W.why.badMemo(v.sealedOn)}${out?.via === 'relay' ? ` ${W.why.through}` : ''}`}</p>{/if}
      <p class="pacts">
        {#if v.sealed}<button type="button" class="btn accent" aria-disabled={phase === 'run'} onclick={run}>{pstate === 'down' ? W.tryAgain : phase === 'done' ? W.again : W.verify}</button>
        {:else}<a class="btn quiet" href="#files">{W.seeFiles}</a>{/if}
      </p>
    </div>
  </section>

  {#if c && c.gaps.length}
    <section class="gaps" aria-labelledby="gaps-h">
      <h2 id="gaps-h">{W.gapsH}<Help key="ed-gaps" label={W.gapsH} /></h2>
      <ul>{#each c.gaps as g, i (i)}<li>{g.what}</li>{/each}</ul>
      <p>{W.gapsFoot}</p>
    </section>
  {/if}

  {#if me.wallet && mineRows.length}
    <section class="sec" aria-labelledby="you-h">
      <div class="sec-head"><h2 id="you-h" class="small">{F.ed.dayH}<Help key="ed-you" label={F.ed.dayH} /></h2><span class="meta">{F.ed.dayNote}</span></div>
      <ul class="you">{#each mineRows as it, i (i)}<li><span>{F.kinds[it.kind] ?? it.kind}</span><a href={it.href}>{it.name}</a><span>{it.sentence}</span></li>{/each}</ul>
    </section>
  {/if}

  {#if c}
    <div class="three">
      <section aria-labelledby="t-lists">
        <h2 id="t-lists">{W.three.lists}<Help key="ed-lists" label={W.three.lists} /></h2>
        <p class="fig">{W.three.listed(c.lists.rows.reduce((a, r) => a + r.tokens, 0))}</p>
        <ul>{#each c.lists.rows as r (r.list)}<li>{W.three.row(v.name(r.list), r.after_1h?.mean ?? null, r.after_6h?.mean ?? null, r.tokens)}</li>{/each}</ul>
        {#if c.lists.day_before_rows.length}
          <h3>{W.three.beforeH(c.lists.day_before)}</h3>
          <ul>{#each c.lists.day_before_rows as r (r.list)}<li>{W.three.before(v.name(r.list), r.after_24h?.mean ?? null, r.after_24h?.lo ?? null, r.after_24h?.hi ?? null, r.gone ?? 0, r.gone_of ?? 0, r.after_24h?.median ?? null, !!r.after_24h?.middle_token)}{#if r.after_24h?.mean != null && r.after_24h.still_trading && r.after_24h.typical_move != null}{W.three.moves(r.after_24h.typical_move, r.after_24h.went_up ?? 0, r.after_24h.still_trading, r.after_24h.stale ?? 0, (r.gone_of ?? 0) > 0)}{/if}</li>{/each}</ul>
        {/if}
        <a class="go" href="/">{W.three.listsGo}</a>
        <Credit of={['coingecko', 'geckoterminal']} />
      </section>
      <section aria-labelledby="t-pads">
        <h2 id="t-pads">{W.three.pads}<Help key="ed-pads" label={W.three.pads} /></h2>
        <p class="fig">{c.launchpads.every_launch_read ? W.three.padsEvery : W.three.padsPart}</p>
        <ul>{#each c.launchpads.all.trading as t (t.launched + t.age)}<li>{W.three.trading(t.launched, t.age, t.still_trading, t.of, t.launched === c.day)}</li>{/each}</ul>
        <h3>{W.three.pads}: {n(c.launchpads.all.launches)}</h3>
        <ul>{#each v.pads.slice(0, 6) as p (p.id)}<li>{W.three.padRow(p.name, p.launches)}</li>{/each}{#if v.pads.length > 6}<li>{W.three.padRow(W.three.others, v.pads.slice(6).reduce((a, p) => a + p.launches, 0))}</li>{/if}</ul>
        <a class="go" href="/launchpads">{W.three.padsGo}</a>
        <Credit of={['geckoterminal']} />
      </section>
      <section aria-labelledby="t-narr">
        <h2 id="t-narr">{W.three.narr}<Help key="ed-narr" label={W.three.narr} /></h2>
        <p class="fig">{c.narratives.checked ? W.three.named(c.narratives.named_today) : W.three.notChecked}</p>
        <ul>
          {#each v.hit.slice(0, 6) as x (x.name + x.named)}<li>{W.three.call(x.name, (STAGE[x.stage] ?? x.stage).toLowerCase(), x.warning_signs.length)}</li>{/each}
          {#if v.quiet > 0}<li>{W.three.quiet(v.quiet)}</li>{/if}
        </ul>
        <a class="go" href="/narratives">{W.three.narrGo}</a>
        <Credit of={['coingecko']} />
      </section>
    </div>
    <p class="one-seal"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2.5 19.5 5.6v5.8c0 4.5-3.2 8-7.5 9.6-4.3-1.6-7.5-5.1-7.5-9.6V5.6z" /></svg>{W.three.seal}</p>
  {/if}

  <div class="two">
    <section aria-labelledby="share-h">
      <div class="sec-head"><h2 id="share-h" class="small">{W.shareH}<Help key="ed-share" label={W.shareH} /></h2></div>
      {#if c}<ShareCard kind="edition" id={v.e.day} label={W.shareH} />{/if}
    </section>
    <section aria-labelledby="cite-h">
      <div class="sec-head"><h2 id="cite-h" class="small">{W.citeH}<Help key="cite" label={W.citeH} /></h2></div>
      <div class="prose">
        <p class="cite">{v.cite}</p>
        <p class="ui acts-row"><button type="button" class="btn quiet" onclick={copy}>{copied ? W.copied : W.copy}</button><button type="button" class="btn quiet" onclick={() => fileInput?.click()}>{W.hold}</button><input type="file" hidden bind:this={fileInput} onchange={hold} /></p>
        {#if held}<p class="held" role="status"><b>{held.ok ? W.holdOk : W.holdBad}</b> {held.ok ? W.holdOkWhy(held.name) : W.holdBadWhy(held.name)}</p>{/if}
        <p>{v.sealed ? W.howSealed : W.howNot}</p>
        <p class="cmd">shasum -a 256 {v.e.file}</p>
        {#if v.sealed && v.e.memo_signature}<p class="ui"><a href={explorer(v.e.memo_signature, d.cluster)} target="_blank" rel="noopener">{W.explorer}</a></p>{/if}
      </div>
    </section>
  </div>

  <section class="sec" id="files" aria-labelledby="files-h">
    <div class="sec-head"><h2 id="files-h" class="small">{W.filesH(v.e.day)}<Help key="files" label={W.filesH(v.e.day)} /></h2><span class="meta">{W.filesMeta(d.files.length)}</span></div>
    <div class="scrollx">
      <table class="t">
        <thead><tr>
          <th scope="col">{W.cols.file}<Help key="col-file" label={W.cols.file} tabbable={false} /></th>
          <th scope="col">{W.cols.what}<Help key="col-file-what" label={W.cols.what} tabbable={false} /></th>
          <th scope="col" class="r">{W.cols.bytes}<Help key="col-bytes" label={W.cols.bytes} tabbable={false} /></th>
          <th scope="col">{W.cols.fp}<Help key="fingerprint" label={W.cols.fp} tabbable={false} /></th>
          <th scope="col"><span class="vh">{W.download}</span></th>
        </tr></thead>
        <tbody>
          {#each d.files as f (f.name)}
            <tr>
              <td>{#if f.sha256 === v.e.sha256}<b>{f.name}</b>{:else}{f.name}{/if}</td>
              <td data-label={W.cols.what}>{W.what[f.what] ?? f.what}</td>
              <td class="r" data-label={W.cols.bytes}>{n(f.bytes)}</td>
              <td data-label={W.cols.fp}><span class="mono-cut" title={f.sha256}>{shortHash(f.sha256)}</span></td>
              <td class="r nolab"><a href={f.url} download data-sveltekit-reload>{W.download}</a></td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="foot">{W.filesFoot(v.e.file, v.sealed)}</p>
  </section>
{/if}

<style>
  /* Three sections, one seal */
  .three { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; margin: 8px 0 32px; }
  .three section { padding: 18px 20px; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); display: flex; flex-direction: column; gap: 8px; }
  .three h2 { font: 600 18px/26px var(--serif); margin: 0; display: flex; gap: 6px; align-items: baseline; }
  .three .fig { font: 500 17px/24px var(--sans); margin: 0; }
  .three ul { margin: 0; padding-left: 18px; font: 400 14px/21px var(--sans); color: var(--soft); } .three li { margin: 2px 0; }
  .three .go { margin-top: auto; padding-top: 6px; font: 500 14px/20px var(--sans); }
  .one-seal { font: 400 13px/18px var(--sans); color: var(--soft); margin: -20px 0 28px; display: flex; gap: 8px; align-items: center; }
  .one-seal svg { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.6; flex: none; }
  @media (max-width: 1023px) { .three { grid-template-columns: 1fr; } .one-seal { margin-top: -16px; } }
  .three h3 { font: 600 13px/18px var(--sans); color: var(--soft); margin: 8px 0 0; }
  .gaps { margin: 0 0 24px; padding: 14px 18px; border-radius: var(--r-lg); background: var(--surface-2); }
  .gaps h2 { font: 600 15px/22px var(--sans); margin: 0 0 4px; display: flex; gap: 6px; align-items: baseline; }
  .gaps ul { margin: 0; padding-left: 18px; font: 400 14px/21px var(--sans); }
  .gaps p { margin: 6px 0 0; font: 400 13px/18px var(--sans); color: var(--soft); }
  .days { display: flex; gap: 16px; font: 500 14px/20px var(--sans); margin: 8px 0 0; }
  .you { list-style: none; margin: 0; padding: 0; } .you li { display: grid; grid-template-columns: 90px minmax(100px, 200px) 1fr; gap: 4px 12px; padding: 8px 0; border-top: 1px solid var(--border); font: 400 14px/20px var(--sans); } .you li span:first-child { color: var(--soft); font-size: 13px; } .you a { font-weight: 600; }
  @media (max-width: 767px) { .you li { grid-template-columns: 1fr; } }
</style>
