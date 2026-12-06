<!-- One edition: verdict, the base under it, frozen and sealed defined together, and the proof card with a real verify in
     this browser. Under it: that week in brief, how to cite and verify it without Half-Life, and its files.
     Prototype edition.html and edition.js; STAGES 8. -->
<script lang="ts">
  import NotFoundPage from '#lib/components/NotFound.svelte';
  import { page } from '$app/state';
  import { edition as readEdition, NotFound, type EditionDetail } from '#lib/api';
  import { date, longDate, n, oneIn, pct, said, time } from '#lib/format';
  import { edition as W, editions as E } from '#lib/copy/editions';
  import { APP } from '#lib/copy/app';
  import { shell } from '#lib/copy/shell';
  import { lists as LC } from '#lib/copy/lists';
  import { sha256Hex, verifyEdition, type Outcome } from '#lib/verify';
  import Help from '#lib/components/Help.svelte';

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
    d = null; failed = null; phase = 'idle'; out = null;
    readEdition(want).then((x) => { if (want === id) d = x; }).catch((e) => (failed = e instanceof NotFound ? 'gone' : 'error'));
  });

  const v = $derived.by(() => {
    if (!d) return null;
    const e = d.edition, h = e.headline ?? d.dataset?.headline ?? null, sealed = e.memo_status === 'confirmed' && !!e.memo_signature;
    const sealedOn = e.memo_block_time ? longDate(e.memo_block_time) : '';
    return { e, h, launches: e.launches ?? d.dataset?.launches ?? 0, sealed, sealedOn, short: `Week of ${date(e.week_of)}`, range: !!e.week_to, frozenOn: longDate(e.frozen_at), cite: W.cite(e.id, e.label, time(e.frozen_at), e.dataset_sha256, sealed ? e.memo_signature : null) };
  });
  // three sections, one seal: only when the edition's file holds Lists and Narratives
  const three = $derived.by(() => {
    const ds = d?.dataset;
    if (!ds || (!ds.lists && !ds.narratives)) return null;
    const L = ds.lists ?? null, N = ds.narratives ?? null;
    const judged = (L?.rows ?? []).filter((r) => !r.too_few && r.mean_24h != null);
    const tr = judged.find((r) => r.id === 'trending_pools') ?? null;
    let lfig = W.three.listsFew, rnd = '';
    if (tr && tr.mean_24h != null) {
      const lv = tr.lo_24h != null && tr.hi_24h != null && tr.lo_24h < 0 && tr.hi_24h > 0;
      lfig = lv ? LC.headline.level : tr.mean_24h < 0 ? LC.headline.down(said(tr.mean_24h)) : LC.headline.up(said(tr.mean_24h));
      const c = tr.comparison;
      if (c && !c.too_few && c.mean_24h != null) rnd = W.three.random(c.mean_24h);
    }
    const by = [...judged].sort((a, b) => a.mean_24h! - b.mean_24h!);
    const name = (id?: string) => LC.rows[(id ?? '') as keyof typeof LC.rows] ?? id ?? '';
    const calls = N?.calls ?? [];
    const fading = calls.filter((c) => c.stage === 'fading');
    const shown = [...fading, ...calls.filter((c) => c.stage !== 'fading')].slice(0, 2);
    return { L, N, lfig, rnd, worst: by.length > 1 ? by[0] : null, best: by.length > 1 ? by[by.length - 1] : null, name, fading, shown };
  });
  const pstate = $derived(!v ? 'none' : v.e.memo_status === 'sent' ? 'sent' : !v.sealed ? 'none' : phase === 'run' ? 'run' : phase === 'done' && out ? (out.fileOk && out.error ? 'wait' : out.fileOk && out.memoOk ? 'ok' : 'bad') : 'wait');

  async function run() {
    if (!d || !v || phase === 'run') return;
    phase = 'run';
    // a public Solana RPC, the same one the core reads; without one, the record cannot be read from this browser
    const rpc = d.rpc_url || (d.cluster === 'mainnet-beta' ? 'https://api.mainnet-beta.solana.com' : `https://api.${d.cluster}.solana.com`);
    try {
      out = await verifyEdition({ id: v.e.id, sha: v.e.dataset_sha256, datasetHref: d.dataset_href, signature: v.e.memo_signature!, rpc });
    } catch {
      out = { file: '', fileOk: false, memo: null, memoOk: false, blockTime: null, error: 'file' };
    }
    phase = 'done';
  }
  let held = $state<{ name: string; ok: boolean } | null>(null);
  let fileInput = $state<HTMLInputElement | null>(null);
  async function hold(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f || !v) return;
    held = { name: f.name, ok: (await sha256Hex(await f.arrayBuffer())) === v.e.dataset_sha256 };
  }
  async function copy() {
    if (!v) return;
    try { await navigator.clipboard.writeText(v.cite); copied = true; setTimeout(() => (copied = false), 1600); } catch { /* the citation stays on the page to select */ }
  }
  const explorer = (sig: string, cluster: string) => `https://explorer.solana.com/tx/${sig}${cluster === 'mainnet-beta' ? '' : `?cluster=${cluster}`}`;
  const shortHash = (h: string) => `${h.slice(0, 12)}…${h.slice(-8)}`;
</script>

<svelte:head><title>{v ? W.title(v.e.id) : `Weekly edition · ${APP}`}</title></svelte:head>

{#snippet glyph(k: string)}
  {#if k === 'ok'}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2.5 19.5 5.6v5.8c0 4.5-3.2 8-7.5 9.6-4.3-1.6-7.5-5.1-7.5-9.6V5.6z" /><path d="m8.6 12.2 2.5 2.5 4.7-5" /></svg>
  {:else if k === 'bad'}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2.5 19.5 5.6v5.8c0 4.5-3.2 8-7.5 9.6-4.3-1.6-7.5-5.1-7.5-9.6V5.6z" /><path d="m9.4 9.4 5.2 5.2M14.6 9.4l-5.2 5.2" /></svg>
  {:else if k === 'run'}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3.5a8.5 8.5 0 1 1-8.5 8.5" /></svg>
  {:else if k === 'wait' || k === 'sent'}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2.5 19.5 5.6v5.8c0 4.5-3.2 8-7.5 9.6-4.3-1.6-7.5-5.1-7.5-9.6V5.6z" /></svg>
  {:else}<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="8.5" /><path d="M8.5 12h7" /></svg>{/if}
{/snippet}

{#if failed === 'gone'}
  <NotFoundPage what="edition" />
{:else if failed}
  <section class="err"><h1>{W.loadError}</h1><p><button class="btn quiet" onclick={() => tries++}>{shell.tryAgain}</button> <a href="/editions">{W.allLink}</a></p></section>
{:else if !v || !d}
  <section class="hb" aria-busy="true"><div><div class="sk sk-h"></div><div class="sk sk-h short"></div></div><div class="hcard"><div class="sk sk-card"></div></div></section>
{:else}
  {@const h = v.h}
  <p class="crumbs"><a href="/editions">{W.all}</a> › No. {v.e.id}</p>
  <section class="hb" aria-labelledby="verdict">
    <div>
      <p class="promise">{v.range ? W.promiseRange(v.e.id) : three ? W.promiseAll(v.e.id) : W.promise(v.e.id)}</p>
      <h1 id="verdict">{v.range ? E.verdictRange(v.e.label) : h?.share.value != null ? E.verdict(v.short, oneIn(h.share.value), pct(h.share.value)) : E.verdictFew(v.short)}</h1>
      {#if !v.range && h && h.share.n < v.launches}<p class="based">{W.based(h.share.n, v.launches)}</p>{/if}
      <p class="def">{@html v.sealed ? W.defSealed(v.frozenOn) : W.defNot(v.frozenOn)}</p>
    </div>
    <div class="hcard proof {pstate}" aria-live="polite">
      <div class="st">{@render glyph(pstate)}<b>{W.state[pstate as keyof typeof W.state]}</b><Help key="proof" label={W.state[pstate as keyof typeof W.state]} /></div>
      {#if pstate === 'none'}<p class="why">{W.why.none}</p>
      {:else if pstate === 'sent'}<p class="why">{W.why.sent}</p>
      {:else if pstate === 'wait'}<p class="why">{out?.error ? W.why.rpc : W.why.wait(v.sealedOn)}</p>
      {:else if pstate === 'run'}<p class="why">{W.why.run}</p>
      {:else if pstate === 'ok'}<p class="why">{W.why.ok(v.sealedOn)}</p>
      {:else if pstate === 'bad'}<p class="why">{out && !out.fileOk ? W.why.badFile : W.why.badMemo(v.sealedOn)}</p>{/if}
      <p class="pacts">
        {#if v.sealed}<button type="button" class="btn accent" aria-disabled={phase === 'run'} onclick={run}>{phase === 'done' ? W.again : W.verify}</button>
        {:else}<a class="btn quiet" href="#files">{W.seeFiles}</a>{/if}
      </p>
    </div>
  </section>

  {#if three}
    {@const t = three}
    <div class="three">
      <section aria-labelledby="t-lists">
        <h2 id="t-lists">{W.three.lists}<Help key="ed-lists" label={W.three.lists} /></h2>
        {#if t.L}
          <p class="fig">{t.lfig} {#if t.rnd}<span>{t.rnd}</span>{/if}</p>
          <ul>
            {#if t.worst && t.worst.mean_24h != null}<li>{W.three.worst(t.name(t.worst.id), t.worst.mean_24h, t.worst.lo_24h, t.worst.hi_24h)}</li>{/if}
            {#if t.best && t.best.mean_24h != null}<li>{W.three.best(t.name(t.best.id), t.best.mean_24h, t.best.lo_24h, t.best.hi_24h)}</li>{/if}
            {#if t.L.days.length}<li>{W.three.listDays(t.L.days.length)}</li>{/if}
          </ul>
        {:else}<p class="fig">{W.three.listsFew}</p>{/if}
        <a class="go" href="/">{W.three.listsGo}</a>
      </section>
      <section aria-labelledby="t-pads">
        <h2 id="t-pads">{W.three.pads}<Help key="ed-pads" label={W.three.pads} /></h2>
        {#if v.range}<p class="fig">{W.three.padsRange}</p>{:else}
        <p class="fig">{h?.share.value == null ? W.three.padsFew : oneIn(h.share.value) ? W.three.padsFig(oneIn(h.share.value)!) : W.three.padsPct(pct(h.share.value))} <span>{W.three.padsWhen(v.e.label.replace(/^Week of /, 'the week of '))}</span></p>
        <ul>{#each v.e.note.slice(1, 3) as x, i (i)}<li>{x}</li>{/each}</ul>{/if}
        <a class="go" href="/launchpads">{W.three.padsGo}</a>
      </section>
      <section aria-labelledby="t-narr">
        <h2 id="t-narr">{W.three.narr}<Help key="ed-narr" label={W.three.narr} /></h2>
        {#if t.N}
          <p class="fig">{W.three.fading(t.fading.length, t.N.day)} <span>{W.three.named(t.N.named_this_week)}</span></p>
          <ul>
            {#each t.shown as c (c.id)}<li>{W.three.call(c.name, c.signs_hit, c.warning_signs, c.vs_bitcoin)}</li>{/each}
            <li>{W.three.every}</li>
          </ul>
        {:else}<p class="fig">{W.three.named(0)}</p>{/if}
        <a class="go" href="/narratives">{W.three.narrGo}</a>
      </section>
    </div>
    <p class="one-seal"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2.5 19.5 5.6v5.8c0 4.5-3.2 8-7.5 9.6-4.3-1.6-7.5-5.1-7.5-9.6V5.6z" /></svg>{W.three.seal}</p>
  {/if}

  <div class="two">
    <section class="brief" aria-labelledby="brief-h">
      <h2 id="brief-h">{v.range ? W.briefRange : three ? W.briefPads : W.briefH}<Help key="brief" label={v.range ? W.briefRange : three ? W.briefPads : W.briefH} /></h2>
      <ul>{#each v.e.note.slice(0, 6) as t, i (i)}<li>{t}</li>{/each}</ul>
      <p class="bfoot">{W.briefFoot(time(v.e.frozen_at))}</p>
    </section>
    <section aria-labelledby="cite-h">
      <div class="sec-head"><h2 id="cite-h" class="small">{W.citeH}<Help key="cite" label={W.citeH} /></h2></div>
      <div class="prose">
        <p class="cite">{v.cite}</p>
        <p class="ui acts-row"><button type="button" class="btn quiet" onclick={copy}>{copied ? W.copied : W.copy}</button><button type="button" class="btn quiet" onclick={() => fileInput?.click()}>{W.hold}</button><input type="file" hidden bind:this={fileInput} onchange={hold} /></p>
        {#if held}<p class="held" role="status"><b>{held.ok ? W.holdOk : W.holdBad}</b> {held.ok ? W.holdOkWhy(held.name) : W.holdBadWhy(held.name)}</p>{/if}
        <p>{v.sealed ? W.howSealed : W.howNot}</p>
        <p class="cmd">shasum -a 256 {d.files.find((f) => f.sha256 === v.e.dataset_sha256)?.name ?? d.files[0]?.name}</p>
        {#if v.sealed && v.e.memo_signature}<p class="ui"><a href={explorer(v.e.memo_signature, d.cluster)} target="_blank" rel="noopener">{W.explorer}</a></p>{/if}
      </div>
    </section>
  </div>

  <section class="sec" id="files" aria-labelledby="files-h">
    <div class="sec-head"><h2 id="files-h" class="small">{W.filesH(v.e.id)}<Help key="files" label={W.filesH(v.e.id)} /></h2><span class="meta">{W.filesMeta(d.files.length)}</span></div>
    <div class="scrollx">
      <table class="t">
        <thead><tr>
          <th scope="col">{W.cols.file}<Help key="col-file" label={W.cols.file} tabbable={false} /></th>
          <th scope="col" class="r">{W.cols.rows}<Help key="rows" label={W.cols.rows} tabbable={false} /></th>
          <th scope="col" class="r">{W.cols.bytes}<Help key="col-bytes" label={W.cols.bytes} tabbable={false} /></th>
          <th scope="col">{W.cols.fp}<Help key="fingerprint" label={W.cols.fp} tabbable={false} /></th>
          <th scope="col"><span class="vh">{W.download}</span></th>
        </tr></thead>
        <tbody>
          {#each d.files as f (f.name)}
            <tr>
              <td>{#if f.sha256 === v.e.dataset_sha256}<b>{f.name}</b>{:else}{f.name}{/if}</td>
              <td class="r" data-label={W.cols.rows}>{f.rows == null ? '' : n(f.rows)}</td>
              <td class="r" data-label={W.cols.bytes}>{n(f.bytes)}</td>
              <td data-label={W.cols.fp}><span class="mono-cut" title={f.sha256}>{shortHash(f.sha256)}</span></td>
              <td class="r nolab"><a href={f.href} download data-sveltekit-reload>{W.download}</a></td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <p class="foot">{W.filesFoot(d.files.find((f) => f.sha256 === v.e.dataset_sha256)?.name ?? '', v.sealed)}</p>
  </section>
{/if}

<style>
  /* Three sections, one seal */
  .three { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; margin: 8px 0 32px; }
  .three section { padding: 18px 20px; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); display: flex; flex-direction: column; gap: 8px; }
  .three h2 { font: 600 18px/26px var(--serif); margin: 0; display: flex; gap: 6px; align-items: baseline; }
  .three .fig { font: 500 17px/24px var(--sans); margin: 0; } .three .fig span { color: var(--soft); }
  .three ul { margin: 0; padding-left: 18px; font: 400 14px/21px var(--sans); color: var(--soft); } .three li { margin: 2px 0; }
  .three .go { margin-top: auto; padding-top: 6px; font: 500 14px/20px var(--sans); }
  .one-seal { font: 400 13px/18px var(--sans); color: var(--soft); margin: -20px 0 28px; display: flex; gap: 8px; align-items: center; }
  .one-seal svg { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.6; flex: none; }
  @media (max-width: 1023px) { .three { grid-template-columns: 1fr; } .one-seal { margin-top: -16px; } }
</style>
