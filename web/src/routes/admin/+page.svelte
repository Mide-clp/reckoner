<!-- Admin: the state of updates and the pause switch. Only a signed-in admin wallet gets it; anyone else sees the
     not-found page, and the routes behind it answer as if they were not there. -->
<script lang="ts">
  import { me, send } from '#lib/me.svelte';
  import { admin as A } from '#lib/copy/shell';
  import { APP } from '#lib/copy/app';
  import { n, time } from '#lib/format';
  import NotFound from '#lib/components/NotFound.svelte';

  type Loop = { name: string; label: string; schedule: string; ceiling: number; state: string; last_finished: string | null; last_error: string | null; calls_today: number };
  type Ops = { paused: boolean; paused_at: string | null; loops: Loop[]; calls_today: number; calls_ceiling: number;
    publisher: { balance_sol?: number } | null; keys?: { coingecko: boolean; rpc_configured: boolean; publisher: boolean } };

  let ops = $state<Ops | null>(null);
  let failed = $state(false);
  let busy = $state(false);
  async function load() {
    const r = await fetch('/api/ops', { headers: { accept: 'application/json' } });
    if (r.ok) ops = await r.json();
  }
  $effect(() => { if (me.admin) load().catch(() => {}); });
  async function flip(pause: boolean) {
    busy = true; failed = false;
    try { await send('POST', pause ? '/api/collect/pause' : '/api/collect/resume'); await load(); } catch { failed = true; }
    busy = false;
  }
</script>

<svelte:head>{#if me.admin}<title>{A.title} · {APP}</title>{/if}</svelte:head>

{#if !me.ready}
  <section class="hb solo" aria-busy="true"><p role="status">{A.loading}</p></section>
{:else if !me.admin}
  <NotFound />
{:else}
  <section class="hb solo">
    <p class="promise">{A.title}</p>
    <h1>{ops?.paused ? A.paused(ops.paused_at ? time(ops.paused_at) : '') : A.running}</h1>
    <p class="def">{A.lead}</p>
    {#if ops}
      <p class="def">{A.calls(n(ops.calls_today), n(ops.calls_ceiling))} {ops.publisher?.balance_sol != null ? A.publisher(String(ops.publisher.balance_sol)) : A.noPublisher}</p>
      <p><button type="button" class="btn accent" disabled={busy} onclick={() => flip(!ops!.paused)}>{ops.paused ? A.resume : A.pause}</button></p>
      {#if failed}<p class="def" role="alert">{A.failed}</p>{/if}
    {/if}
  </section>
  {#if ops}
    {#if ops.keys}
      <section class="sec">
        <div class="bh"><h2>{A.keys.h}</h2></div>
        <table class="t">
          <tbody>
            <tr><td>{A.keys.coingecko}</td><td>{ops.keys.coingecko ? A.keys.yes : A.keys.no}</td></tr>
            <tr><td>{A.keys.rpc}</td><td>{ops.keys.rpc_configured ? A.keys.yes : A.keys.no}</td></tr>
            <tr><td>{A.keys.publisher}</td><td>{ops.keys.publisher ? A.keys.yes : A.keys.no}</td></tr>
          </tbody>
        </table>
      </section>
    {/if}
    <section class="sec">
      <div class="bh"><h2>{A.loopsH}</h2></div>
      <div class="scrollx">
        <table class="t">
          <thead><tr><th scope="col">{A.cols.job}</th><th scope="col">{A.cols.when}</th><th scope="col">{A.cols.state}</th><th scope="col">{A.cols.last}</th><th scope="col" class="r">{A.cols.calls}</th><th scope="col">{A.cols.error}</th></tr></thead>
          <tbody>
            {#each ops.loops as l (l.name)}
              <tr>
                <td>{l.label}</td><td>{l.schedule}</td><td>{l.state}</td>
                <td>{l.last_finished ? time(l.last_finished) : ''}</td>
                <td class="r">{l.ceiling ? `${n(l.calls_today)} of ${n(l.ceiling)}` : ''}</td>
                <td>{l.last_error ?? ''}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    </section>
  {/if}
{/if}
