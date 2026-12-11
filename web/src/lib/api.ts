// The reader app reads only the core's public API. Every figure it prints comes from here, with its own count and period.
import type { Share } from './format';

export type Age = { key: string; hours: number; label: string; has_figure: boolean };
export type Week = { from: string; to: string; label: string; n: number; first?: string; first_at?: string; partial?: boolean };
export type Meta = {
  app: string; strip: string;
  as_of: string; read_at: string; paused: boolean; paused_at: string | null;
  attribution: string; attribution_url: string;
  ages: Age[]; cohort: Week; first_figure: Record<string, string>;
  last_edition: { day: string } | null;
  followed_since_start: number; every_launch_from: string | null;
};
export type Row = {
  age: string; at_risk: number; alive: number; dead: number; not_yet: number; unread: number;
  survival: number | null; lo: number | null; hi: number | null; figure_id?: string;
};
export type Table = {
  launchpad: string; name: string; n: number; from: string; to: string; period: string; partial: boolean; weighted: boolean;
  half_gone_by: string; half_life: string | null; born_estimate: number | null; sampled_share: number | null;
  rows: Row[]; sentence?: { text: string };
};
export type Headline = { figure_id: string; age: string; share: Share; label: string; period: string; weighted: boolean; due: string | null };
export type LifeTables = {
  as_of: string; cohort: Week; weeks: Week[]; definition: string; floor: number; alive: string;
  headline: Headline | null; all: Table; tables: Table[]; sentence?: { text: string };
};
export type EdGap = { part: string; from?: string; to?: string; what: string };
export type Edition = {
  day: string; sha256: string; file: string; made_at: string; memo: string; label: string;
  memo_status: 'unsigned' | 'sending' | 'sent' | 'confirmed' | 'failed'; memo_signature: string | null; memo_slot: number | null; memo_block_time: string | null;
  memo_tx_url?: string; publisher: string | null;
};
export type EditionItem = Edition & { no: number; gaps: EdGap[]; launches: number | null; listed: number | null; named: number | null; trending_1d: number | null; trading_1d: Share | null; has_7d: boolean };
export type EditionFile = { name: string; what: string; sha256: string; url: string; bytes: number };
export type EdAfter = { n: number; mean: number | null; lo?: number; hi?: number; median?: number; middle_token?: boolean;
  still_trading?: number; went_up?: number; went_down?: number; middle_still_trading?: number; typical_move?: number; stale?: number };
export type EdListRow = { list: string; tokens: number; after_1h?: EdAfter; after_6h?: EdAfter; after_24h?: EdAfter; gone?: number; gone_of?: number };
export type EdTrading = { launched: string; age: string; still_trading: number; of: number; not_checked: number };
export type EdPad = { id: string; name: string; launches: number; every_launch_read: boolean; trading: EdTrading[] };
export type EdNarrative = { name: string; named: string; stage: string; changed_from?: string; warning_signs: string[]; result_days?: number };
export type EdContents = {
  day: string; sealed_as_of: string; gaps: EdGap[];
  lists: { record: { file: string; sha256: string; items: number } | null; rows: EdListRow[]; day_before: string; day_before_rows: EdListRow[] };
  launchpads: { every_launch_read: boolean; all: EdPad; launchpads: EdPad[] };
  narratives: { checked: boolean; named_today: string[]; narratives: EdNarrative[] };
};
export type EditionDetail = {
  edition: Edition; files: EditionFile[]; cluster: string; rpc_url: string; memo_prefix: string;
  previous: string | null; next: string | null; contents?: EdContents; contents_error?: string;
};

export class NotFound extends Error {}

async function get<T>(path: string, f: typeof fetch = fetch): Promise<T> {
  const r = await f(path, { headers: { accept: 'application/json' } });
  if (r.status === 404) throw new NotFound(path);
  if (!r.ok) throw new Error(`${path}: ${r.status}`);
  return r.json() as Promise<T>;
}

// meta is read once a minute at most; every page needs it for the badge and the footer
let metaP: { at: number; p: Promise<Meta> } | null = null;
export function meta(): Promise<Meta> {
  if (!metaP || Date.now() - metaP.at > 60_000) metaP = { at: Date.now(), p: get<Meta>('/api/meta') };
  metaP.p.catch(() => (metaP = null));
  return metaP.p;
}

export const lifeTables = (cohort?: string) => get<LifeTables>('/api/life-tables' + (cohort ? `?cohort=${encodeURIComponent(cohort)}` : ''));
export const editions = () => get<{ cluster: string; editions: EditionItem[] }>('/api/editions');
export const edition = (id: string | number) => get<EditionDetail>(`/api/editions/${encodeURIComponent(String(id))}`);

/** The week a page shows and the week before it, for "Since last week".
 *  The cohort is the latest full week. While it has no tokens (a new copy, its first week still running), the week in
 *  progress is shown instead, named as such, so a reader sees figures from the first hour. */
export type Pair = { week: LifeTables; prev: LifeTables | null; partial: boolean };
export async function weekPair(): Promise<Pair> {
  let week = await lifeTables();
  let partial = !!week.cohort.partial;
  if (!week.cohort.n) {
    const p = week.weeks.filter((w) => w.partial && w.n > 0).at(-1);
    if (p) { week = await lifeTables(p.from); partial = true; }
  }
  const before = week.weeks.filter((w) => !w.partial && w.from < week.cohort.from).at(-1);
  let prev: LifeTables | null = null;
  if (before && before.n > 0) prev = await lifeTables(before.from).catch(() => null);
  return { week, prev, partial };
}

// The report card: GET /api/lists/card
export type CardHorizon = { n: number; mean: number; median?: number; too_few: boolean } & CardMoves;
/** One age of a list. Of its n tokens, still_trading had a market at that check; went_up, went_down, middle_still_trading
 *  and typical_move (the middle size of their changes) are over those. stale tokens (no trade, price unchanged) are not in n. */
export type CardMoves = { still_trading?: number; went_up?: number; went_down?: number; middle_still_trading?: number; typical_move?: number; stale?: number };
/** empty_at_start: pools left out of every number because they held under $1,000, or an unknown amount, when they first appeared. */
export type CardPart = { tokens: number; empty_at_start?: number; at: Record<'1h' | '6h' | '24h', CardHorizon>; gone: { n: number; of: number; share: number }; range_24h?: { lo: number; hi: number } };
/** compared: the listed tokens that got a comparison token, the like to read `comparison` against. */
export type CardRow = CardPart & { id: string; comparison: CardPart; compared?: CardPart; draws: Record<string, number>; diff_24h?: number };
export type ListsCard = { from: string | null; to: string; min_tokens: number; gone_rule: string; rows: CardRow[]; records?: { made: number; on_solana: number; latest?: { day: string; signature: string } }; cluster?: string };
export const listsCard = () => get<ListsCard>('/api/lists/card');

// Every launchpad followed (How it works): GET /api/venues
export type FoundPad = { id: string; name: string; venue: string; venue_name: string | null; origin: string; added_at: string | null; active: boolean; tokens: number };
export const venues = () => get<{ launchpads: FoundPad[]; venues_read: string | null }>('/api/venues');

// One list: GET /api/lists/{id}?day=
/** change is the change the list's numbers count (-1 once the pool emptied); how says why a check has none. */
export type ListReading = { status: string; change: number | null; how?: 'counted' | 'lost' | 'stale' | 'empty_start' | 'wrong' | ''; money: number | null };
export type ListToken = { member: string; kind: string; name: string | null; symbol: string | null; base_mint: string | null; first_seen_at: string; first_rank: number; price_then: number | null; money_then: number | null; at: Partial<Record<'1h' | '6h' | '24h', ListReading>> };
export type ListDay = { day: string; tokens: number; sha256: string | null; memo_status: string | null; signature: string | null; written_at: string | null; n_24h: number; mean_24h: number | null; lo_24h: number | null; hi_24h: number | null; gone: number; gone_of: number; gaps?: { from: string; to: string }[] };
export type OneList = { id: string; days: ListDay[]; day: string; tokens: ListToken[]; cluster?: string; older_days?: number };
/** whole: a signed-in reader's own answer, with every day of the list's history. */
export const oneList = (id: string, day?: string, whole = false) => get<OneList>(`/api/${whole ? 'me/' : ''}lists/${encodeURIComponent(id)}` + (day ? `?day=${encodeURIComponent(day)}` : ''));

// Narratives: every narrative the detector has named, newest first, with its coins as frozen that day
export type Sign = { key: string; op: string; threshold: number; at_call: number; latest: number | null; latest_day: string | null; hit: boolean; hit_on: string | null };
export type Named = {
  id: number; category_id: string; name: string; named_on: string; made_at: string; stage: string; stage_now: string; top_coin: string | null;
  coins: { rank: number; coin: string; symbol: string | null; name: string | null; price_usd: number | null; market_cap: number | null }[];
  warning_signs: Sign[];
  since_series: { day: string; v: number }[]; since: number | null; looking_back: { day: string; v: number }[];
  top_coin_week: { coin: string; symbol: string; change_7d: number } | null;
  ahead_this_week: [number, number];
};
export type NarrativeRun = { day: string; categories: number; placed: number; named: number; note: string | null };
export type NamedList = { named: Named[]; runs: NarrativeRun[]; bitcoin: { day: string; from: number; to: number; change_30d: number } | null };
export const named = () => get<NamedList>('/api/narratives/named');

// Narratives, the Solana view: GeckoTerminal's busiest token groups through their Solana pools
export type SolanaGroup = { id: string; name: string; pools: number; counted: number; change: number | null; volume: number | null; top: { name: string; pool: string; change: number } | null; stage: string };
export type SolanaView = { from: string; stages_from: string; min_pools: number; max_pools: number; as_of?: string; compared_with?: string; early?: boolean; total?: number; beating?: number; groups: SolanaGroup[] };
export const solanaView = () => get<SolanaView>('/api/narratives/solana');

/** A pasted wallet's buys of tokens that were on a list that UTC day. The wallet is never stored. */
export type ListedBuy = {
  mint: string; name: string; symbol: string; bought_at: string; paid_sol: number | null; paid_usd: number | null;
  list: string; rank: number; appeared_at: string; appeared_before: boolean; lists: number;
  change_24h: number | null; gone: boolean | null;
};
export type ListedBuys = {
  trades: number; buys: number; tokens: number; other_buys: number; with_change: number; mean_24h?: number;
  gone: number; gone_of: number; max_trades: number; lists_from?: string; read_at: string; listed: ListedBuy[];
  others: OtherBuy[];
};
/** Thrown with the core's own sentence (a bad address, a used allowance). */
export class Refused extends Error { constructor(public status: number, msg: string, public resetsAt: string | null = null) { super(msg); } }
export async function listedBuys(w: string): Promise<ListedBuys> {
  const r = await fetch(`/api/wallet/${encodeURIComponent(w)}/listed-buys`, { headers: { accept: 'application/json' } });
  if (r.ok) return r.json();
  const b = await r.json().catch(() => null);
  if ((r.status === 400 || r.status === 409 || r.status === 429) && b?.error) throw new Refused(r.status, b.error, b.resets_at ?? null);
  throw new Error(`listed-buys: ${r.status}`);
}

/** A token bought while on no list, every buy of it summed. */
export type OtherBuy = { mint: string; name: string; symbol: string; coin?: string; launchpad?: { id: string; name: string }; buys: number; paid_usd: number | null; last_bought_at: string };

/** One token a pasted wallet holds: a coin in a named narrative, a listed coin in none, or an unlisted token. */
export type Holding = {
  mint?: string; symbol: string; name: string; value_usd: number | null; group: 'named' | 'listed' | 'unlisted'; coin?: string; native?: boolean;
  calls?: number[]; categories?: string[]; launchpad?: { id: string; name: string }; pool_usd?: number; checked_at?: string; trading?: boolean;
};

/** The named narratives a pasted wallet's coins are in; the page takes each one's numbers from named(). */
export type WalletNarratives = {
  tokens: number; coins: number; coins_in: number; coins_out: number; not_coins: number; read_at: string;
  total: number; worth_usd: number; dust_usd: number; line_usd: number; holdings: Holding[]; launches_from?: string;
  held: { call_id: number; worth_usd: number | null; coins: { coin: string; symbol: string; value_usd: number | null }[] }[];
};
export async function walletNarratives(w: string): Promise<WalletNarratives> {
  const r = await fetch(`/api/wallet/${encodeURIComponent(w)}/narratives`, { headers: { accept: 'application/json' } });
  if (r.ok) return r.json();
  const b = await r.json().catch(() => null);
  if ((r.status === 400 || r.status === 409 || r.status === 429) && b?.error) throw new Refused(r.status, b.error, b.resets_at ?? null);
  throw new Error(`wallet narratives: ${r.status}`);
}

// One launchpad in depth, and every launchpad on one line each.
export type PadShare = Share & { age?: string; not_yet?: number; first_on?: string; reason?: string; weighted?: boolean };
export type PadAfter = { n: number; mean: number; too_few: boolean };
export type PadLatest = { name: string; symbol: string; launched_at: string; pool_usd: number | null; state: string; url: string };
export type PadPage = {
  id: string; name: string; what?: string; site?: string; parent?: { id: string; name: string }; moves_to: string[]; since: string; launches: number; min: number; as_of: string; first_pool_usd?: number | null;
  every_launch_from?: string; first_count_on?: string; days: { day: string; n: number | null }[];
  trading: Record<string, PadShare[]>; trading_all: Record<string, PadShare[]>;
  moved?: { share: Share; minutes_hist: number[]; timed: number };
  trending?: { k: number; total: number; after: { horizon: string; mine: PadAfter; all: PadAfter }[] };
  facts?: { id: string; share: Share; all?: Share }[];
  creators?: { launches: number; wallets: number; repeat: number; busiest: number; split: number[]; from: string };
  latest: PadLatest[];
  big?: PadBig; week?: { first_on?: string; up?: PadBigToken[]; down?: PadBigToken[] };
  best?: { n: number; middle?: number | null; top_tenth?: number | null; days: { day: string; n: number; middle: number | null; top_tenth: number | null }[] };
};
export type PadBigToken = { name: string; symbol: string; worth: number; highest: number; highest_on: string; born?: string; url: string; mint?: string; change?: number };
export type PadBig = {
  day: string; over_14m: number; over_140m: number; tokens: PadBigToken[]; ever: number[]; lines: number[];
  new_big?: number; launched?: number; counted_from?: string; ratio_on?: string;
};
export type PadRow = {
  id: string; name: string; parent?: string; launches: number; launches_yesterday: number | null; first_count_on?: string; quiet: boolean; first_pool_usd?: number | null;
  moved?: Share; trading_1d: PadShare; trading_7d: PadShare; trending_k: number; trending_total: number; creator_over_10?: Share; kept_power?: Share; curve: PadShare[];
};
export type PadList = { as_of: string; min: number; every_launch_from?: string; launchpads: PadRow[] };
export const padPage = (id: string) => get<PadPage>(`/api/launchpads/${encodeURIComponent(id)}`);
export const padList = () => get<PadList>('/api/launchpads');
