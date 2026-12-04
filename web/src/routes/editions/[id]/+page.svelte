<!-- One edition: verdict, the base under it, frozen and sealed defined together, and the proof card with a real verify in
     this browser. Under it: that week in brief, how to cite and verify it without Half-Life, and its files.
     Prototype edition.html and edition.js; STAGES 8. -->
<script lang="ts">
  import { page } from '$app/state';
  import { edition as readEdition, NotFound, type EditionDetail } from '#lib/api';
  import { date, longDate, n, oneIn, pct, time } from '#lib/format';
  import { edition as W, editions as E } from '#lib/copy/editions';
  import { APP } from '#lib/copy/app';
  import { shell } from '#lib/copy/shell';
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
    return { e, h, launches: e.launches ?? d.dataset?.launches ?? 0, sealed, sealedOn, short: `Week of ${date(e.week_of)}`, frozenOn: longDate(e.frozen_at), cite: W.cite(e.id, e.label, time(e.frozen_at), e.dataset_sha256, sealed ? e.memo_signature : null) };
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
  <section class="err"><h1>{W.missing}</h1><p><a href="/editions">{W.allLink}</a></p></section>
{:else if failed}
  <section class="err"><h1>{W.loadError}</h1><p><button class="btn quiet" onclick={() => tries++}>{shell.tryAgain}</button> <a href="/editions">{W.allLink}</a></p></section>
{:else if !v || !d}
  <section class="hb" aria-busy="true"><div><div class="sk sk-h"></div><div class="sk sk-h short"></div></div><div class="hcard"><div class="sk sk-card"></div></div></section>
{:else}
  {@const h = v.h}
  <p class="crumbs"><a href="/editions">{W.all}</a> › No. {v.e.id}</p>
  <section class="hb" aria-labelledby="verdict">
    <div>
      <p class="promise">{W.promise(v.e.id)}</p>
      <h1 id="verdict">{h?.share.value != null ? E.verdict(v.short, oneIn(h.share.value), pct(h.share.value)) : E.verdictFew(v.short)}</h1>
      {#if h && h.share.n < v.launches}<p class="based">{W.based(h.share.n, v.launches)}</p>{/if}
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

  <div class="two">
    <section class="brief" aria-labelledby="brief-h">
      <h2 id="brief-h">{W.briefH}</h2>
      <ul>{#each v.e.note.slice(0, 6) as t, i (i)}<li>{t}</li>{/each}</ul>
      <p class="bfoot">{W.briefFoot(time(v.e.frozen_at))}</p>
    </section>
    <section aria-labelledby="cite-h">
      <div class="sec-head"><h2 id="cite-h" class="small">{W.citeH}</h2></div>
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
          <th scope="col">{W.cols.file}</th>
          <th scope="col" class="r">{W.cols.rows}<Help key="rows" label={W.cols.rows} tabbable={false} /></th>
          <th scope="col" class="r">{W.cols.bytes}</th>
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
