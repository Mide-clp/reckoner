// The live figures the Guide shows, read from the app's own API. Anything that cannot be read, or is based on too few
// tokens, is left out (null or missing): the Guide then leaves that sentence out instead of printing a made-up figure.
import { meta, lifeTables, listsCard, named, type CardPart } from '#lib/api';
import { n, pct, longDate, chgSay } from '#lib/format';
import { lists as W } from '#lib/copy/lists';

export type GuideRow = { survival: number | null };
export type GuideList = { id: string; name: string; avg: number | null; lo: number | null; hi: number | null };
export type GuideData = {
  live: Record<string, string>; rows: GuideRow[]; lists: GuideList[]; random: GuideList | null; pads: string[]; attribution: string;
};

const IDS = ['trending_pools', 'trending_search_pools', 'search_trending', 'gainers', 'losers', 'new_pools'];

export async function loadGuideData(): Promise<GuideData> {
  const [m, lt, card, nm] = await Promise.all([
    meta().catch(() => null), lifeTables().catch(() => null), listsCard().catch(() => null), named().catch(() => null),
  ]);
  const live: Record<string, string> = {};
  if (m) live.mode_line = m.data_kind === 'synthetic' ? 'Sample data.' : m.mode === 'replay' ? `Numbers from ${longDate(m.recorded_on ?? m.as_of)}.` : 'Live.';
  if (m && m.followed_since_start > 0) live.launches_followed = n(m.followed_since_start);

  // the week's survival table (the launchpad chart, and the shares in the journey)
  const all = lt?.all;
  const arows = all?.rows ?? [];
  const at = (age: string) => arows.find((r) => r.age === age)?.survival ?? null;
  const rows = arows.slice(0, 5).map((r) => ({ survival: r.survival }));
  if (at('1h') != null) live.s1h = pct(at('1h'));
  if (at('24h') != null) live.gone24h = pct(1 - (at('24h') as number));
  if (at('7d') != null) live.s7d = pct(at('7d'));
  if (lt?.sentence?.text) live.sentence = lt.sentence.text;
  const pads = (lt?.tables ?? []).map((t) => t.name).slice(0, 5);
  if (pads.length) live.pad_names = pads.join(', ');

  // the report card: a dot and a likely range per list, once a list has enough tokens
  const min = card?.min_tokens ?? 30;
  const fig = (p: CardPart) => (p.at['24h'].n >= min ? { avg: p.at['24h'].mean, lo: p.range_24h?.lo ?? null, hi: p.range_24h?.hi ?? null } : { avg: null, lo: null, hi: null });
  const lists: GuideList[] = IDS.map((id) => {
    const r = (card?.rows ?? []).find((x) => x.id === id);
    return { id, name: (W.rows as Record<string, string>)[id] ?? id, ...(r ? fig(r) : { avg: null, lo: null, hi: null }) };
  });
  const trending = (card?.rows ?? []).find((r) => r.id === 'trending_pools');
  const random: GuideList | null = { id: 'random', name: W.rows.random, ...(trending ? fig(trending.comparison) : { avg: null, lo: null, hi: null }) };
  if (card?.from) {
    live.lists_n = String((card.rows ?? []).length);
    live.days_n = String(Math.round((new Date(card.to).getTime() - new Date(card.from).getTime()) / 864e5) + 1);
  }
  if (trending && trending.at['24h'].n >= min) {
    live.trend_n = n(trending.at['24h'].n);
    live.trend_say = `On average, a token on Solana's trending list was ${chgSay(trending.at['24h'].mean)} a day later.`;
  }
  if (random.avg != null) live.rand_avg = chgSay(random.avg);

  // narratives
  if (nm && (nm.named ?? []).length) {
    live.narr_n = String(nm.named.length);
    const beat = nm.named.filter((x) => x.since_series.length > 1 && (x.since ?? 0) > 0).length;
    live.narr_say = `${beat} of ${nm.named.length} narratives are beating Bitcoin since they were named.`;
  }
  return { live, rows, lists, random, pads, attribution: m?.attribution ?? 'Data by CoinGecko API' };
}
