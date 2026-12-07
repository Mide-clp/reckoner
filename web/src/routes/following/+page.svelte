<!-- Following: every launchpad, narrative and wallet the signed-in reader follows, by kind, with Unfollow on each row.
     A row unfollowed here stays until the reader leaves the page, so it can be followed again at once. -->
<script lang="ts">
  import { APP } from '#lib/copy/app';
  import { following as W } from '#lib/copy/shell';
  import Help from '#lib/components/Help.svelte';
  import { askSignIn, follows, me, setFollow, type Followed, type Kind } from '#lib/me.svelte';

  const P = W.page;
  const KINDS: Kind[] = ['launchpad', 'narrative', 'wallet'];
  const short = (a: string) => `${a.slice(0, 4)}…${a.slice(-4)}`;
  const nameOf = (k: Kind, f: Followed) => (k === 'wallet' ? W.walletName(short(f.id)) : f.name || f.id);
  const hrefOf = (k: Kind, id: string) => (k === 'launchpad' ? `/launchpad/${id}` : k === 'narrative' ? `/narratives/${id}` : `/wallet/${id}`);

  // the rows as they were when the page opened, plus any followed since; unfollowed rows stay with Follow again
  let kept = $state<Record<Kind, Followed[]>>({ launchpad: [], narrative: [], wallet: [] });
  $effect(() => {
    for (const k of KINDS) {
      const have = new Set(kept[k].map((f) => f.id));
      const add = me.following[k].filter((f) => !have.has(f.id));
      if (add.length) kept[k] = [...kept[k], ...add];
    }
  });
  const n = $derived(me.following.launchpad.length + me.following.narrative.length + me.following.wallet.length);

  let busy = $state('');
  let said = $state('');
  let timer: ReturnType<typeof setTimeout> | undefined;
  async function toggle(k: Kind, f: Followed) {
    const name = nameOf(k, f);
    const on = !follows(k, f.id);
    busy = `${k}:${f.id}`;
    try { await setFollow(k, f.id, f.name ?? '', on); said = on ? W.now(name) : W.off(name); }
    catch (e) { said = (e as Error)?.message || W.failed; }
    busy = '';
    clearTimeout(timer); timer = setTimeout(() => (said = ''), 4000);
  }
</script>

<svelte:head><title>{P.title} · {APP}</title></svelte:head>

{#if !me.ready}
  <section class="hb solo" aria-busy="true"><p class="promise">{P.title}</p><div class="sk sk-h"></div></section>
{:else if !me.wallet}
  <section class="hb solo" aria-labelledby="verdict">
    <p class="promise">{P.title}</p>
    <h1 id="verdict">{P.out}</h1>
    <p><button type="button" class="btn accent" onclick={() => askSignIn(P.reason)}>{P.outGo}</button></p>
  </section>
{:else}
  <section class="hb solo" aria-labelledby="verdict">
    <p class="promise">{P.title}</p>
    <h1 id="verdict">{P.h(n)} <span>{P.sub(n)}</span></h1>
  </section>

  {#each KINDS as k (k)}
    <section class="fg" aria-labelledby={`fol-${k}-h`}>
      <div class="bh">
        <h2 id={`fol-${k}-h`}>{P.groups[k]}<Help key={`fol-${k}`} label={P.groups[k]} /></h2>
        {#if k === 'wallet'}<span class="meta">{P.wallets(me.following.wallet.length, me.maxWallets)}</span>{/if}
      </div>
      {#if kept[k].length === 0}
        <p class="none">{P.empty[k]} <a href={P.find[k][1]}>{P.find[k][0]}</a></p>
      {:else}
        <ul>
          {#each kept[k] as f (f.id)}
            {@const on = follows(k, f.id)}
            <li class:off={!on}>
              <a href={hrefOf(k, f.id)}>{nameOf(k, f)}</a>
              <button type="button" class="btn quiet" disabled={busy === `${k}:${f.id}`} aria-label={on ? P.unfollowLabel(nameOf(k, f)) : P.againLabel(nameOf(k, f))} onclick={() => toggle(k, f)}>{on ? P.unfollow : P.again}</button>
            </li>
          {/each}
        </ul>
      {/if}
    </section>
  {/each}
{/if}
<p class="toast" role="status">{said}</p>

<style>
  .fg { margin: 28px 0 0; }
  .fg ul { list-style: none; margin: 0; padding: 0; }
  .fg li { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 48px; padding: 6px 0; border-top: 1px solid var(--border); font: 400 15px/22px var(--sans); }
  .fg li a { font-weight: 600; min-width: 0; overflow-wrap: anywhere; }
  .fg li.off a { color: var(--soft); font-weight: 400; }
  .none { margin: 0; padding: 12px 0; border-top: 1px solid var(--border); color: var(--soft); font: 400 14px/20px var(--sans); }
  .toast { position: fixed; left: 50%; bottom: 20px; transform: translateX(-50%); z-index: 30; margin: 0; max-width: min(92vw, 520px); padding: 10px 14px; background: var(--ink); color: var(--surface); border-radius: var(--r-md); font: 400 14px/20px var(--sans); }
  .toast:empty { display: none; }
</style>
