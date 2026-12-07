<!-- Since your last visit: what changed in what a signed-in reader follows. Only the reader sees it. -->
<script lang="ts">
  import { me } from '#lib/me.svelte';
  import { following as W } from '#lib/copy/shell';
  import { dayTime, date } from '#lib/format';

  type Item = { kind: string; id?: string; name: string; sentence: string; at: string; href: string };
  type Since = { first_visit: boolean; since?: string; items: Item[]; more?: number; following: Record<string, { id: string; name?: string }[]> };
  let d = $state<Since | null>(null);
  let asked = '';
  $effect(() => {
    if (!me.wallet || asked === me.wallet) return;
    asked = me.wallet;
    fetch('/api/me/since', { headers: { accept: 'application/json' } }).then((r) => (r.ok ? r.json() : null)).then((b) => (d = b)).catch(() => {});
  });
  const short = (a: string) => `${a.slice(0, 4)}…${a.slice(-4)}`;
  const mine = $derived([
    ...me.following.launchpad.map((f) => ({ href: `/launchpad/${f.id}`, name: f.name || f.id })),
    ...me.following.narrative.map((f) => ({ href: `/narratives/${f.id}`, name: f.name || f.id })),
    ...me.following.wallet.map((f) => ({ href: `/wallet/${f.id}`, name: W.walletName(short(f.id)) })),
  ]);
</script>

{#if me.wallet && d}
  <section class="since" aria-labelledby="since-h">
    <div class="sh"><h2 id="since-h">{W.sinceH}</h2>{#if d.since}<span>{W.last(dayTime(d.since))}</span>{/if}{#if mine.length}<a class="all" href="/following">{W.page.all} ({mine.length})</a>{/if}</div>
    {#if mine.length === 0}
      <p>{W.none}</p>
      <p class="links">{#each W.noneLinks as [t, h] (h)}<a href={h}>{t}</a>{/each}</p>
    {:else}
      {#if d.first_visit}<p>{W.first}</p>
      {:else if d.items.length === 0}<p>{W.nothing}</p>
      {:else}
        <ul>
          {#each d.items as it, i (i)}
            <li><span class="k">{W.kinds[it.kind] ?? it.kind}</span><a href={it.href}>{it.name}</a><span class="s">{it.sentence}</span><span class="d">{date(it.at.slice(0, 10))}</span></li>
          {/each}
        </ul>
        {#if d.more}<p><a href="/editions">{W.more(d.more)}</a></p>{/if}
      {/if}
      <p class="links"><span>{W.youFollow}</span>{#each mine as f (f.href)}<a href={f.href}>{f.name}</a>{/each}</p>
    {/if}
  </section>
{/if}

<style>
  .since { margin: 20px 0 0; padding: 16px 18px; background: var(--surface); border-radius: var(--r-lg); box-shadow: var(--sh-card), 0 0 0 1px var(--border); }
  .sh { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 14px; margin-bottom: 8px; }
  .sh .all { margin-left: auto; font: 500 14px/20px var(--sans); }
  h2 { font: 600 18px/26px var(--serif); margin: 0; }
  .sh span, .k, .d { color: var(--soft); font: 400 13px/18px var(--sans); }
  p { margin: 0 0 8px; font: 400 14px/20px var(--sans); }
  ul { list-style: none; margin: 0 0 10px; padding: 0; }
  li { display: grid; grid-template-columns: 90px minmax(100px, 180px) 1fr auto; gap: 4px 12px; padding: 8px 0; border-top: 1px solid var(--border); font: 400 14px/20px var(--sans); align-items: baseline; }
  li a { font-weight: 600; }
  .links { display: flex; flex-wrap: wrap; gap: 4px 14px; margin: 0; color: var(--soft); }
  @media (max-width: 767px) { li { grid-template-columns: 1fr auto; } .k { grid-column: 1; grid-row: 1; } .d { grid-column: 2; grid-row: 1; } li a, .s { grid-column: 1 / -1; } }
</style>
