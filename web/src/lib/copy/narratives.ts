// Narratives. Fixed text filled from the numbers.
// "Named", never "called"; "warning signs", never "conditions"; "its coins", never "the basket".
import { APP } from './app';
import { chg, n } from '#lib/format';

const pctSay = (v: number) => { const a = Math.abs(v) * 100; return a >= 10 ? `${Math.round(a)}%` : `${a.toFixed(1)}%`; };
const num = (x: number) => (Number.isInteger(x) ? String(x) : x.toFixed(1));

export const STAGE: Record<string, string> = { emerging: 'Emerging', building: 'Building', fading: 'Fading', ended: 'Ended' };
export const STAGE_ORDER: Record<string, number> = { building: 0, emerging: 1, fading: 2, ended: 3 };

/** a warning sign, written as what sets it off (the detector's keys, core/internal/detector) */
export function signText(key: string, op: string, th: number): string {
  const up = op === '<='; // a fading narrative's signs fire on a rise
  switch (key) {
    case 'breadth_share':
      return up ? `More than ${num(th)}% of its coins are over 10% ahead of Bitcoin over 30 days` : `Fewer than ${num(th)}% of its coins are over 10% ahead of Bitcoin over 30 days`;
    case 'median_vol_ratio':
      if (th === 1) return up ? 'Trading in its coins rises above its usual amount' : 'Trading in its coins drops below its usual amount';
      return up ? `Trading in its coins rises above ${num(th)} times its usual amount` : `Trading in its coins drops below ${num(th)} times its usual amount`;
    case 'basket_rel_btc_7d':
      return up ? `Its coins beat Bitcoin by more than ${num(th)}% over 7 days` : `Its coins fall more than ${num(Math.abs(th))}% behind Bitcoin over 7 days`;
    case 'leader_fall_from_high':
      return `Its top coin falls more than ${num(th)}% from its 90-day high`;
    case 'share':
      return `Its coins' share of the whole crypto market drops below ${(th * 100).toFixed(2)}%`;
  }
  return key;
}
/** a reading of a warning sign, in the sign's own unit */
export function signValue(key: string, v: number): string {
  switch (key) {
    case 'median_vol_ratio': return `${v.toFixed(2)} times`;
    case 'share': return `${(v * 100).toFixed(2)}%`;
    case 'basket_rel_btc_7d': return chg(v / 100);
    default: return `${Math.round(v)}%`;
  }
}

export const narratives = {
  title: 'Narratives',
  promise: 'Which kinds of coins are beating Bitcoin, and when does it stop?',
  since: `${APP} has been watching CoinGecko's coin groups every day since 5 December 2026.`,
  // counts only narratives that have a number; `fresh` were named too recently to have one
  headline: (beating: number, known: number, fresh: number) =>
    beating === known
      ? `${known === 1 ? 'The one narrative' : `All ${n(known)} narratives`} with a number ${known === 1 ? 'is' : 'are'} beating Bitcoin since ${known === 1 ? 'it was' : 'they were'} named.`
      : `${n(beating)} of ${fresh ? 'the ' : ''}${n(known)} narratives${fresh ? ' with a number' : ''} are beating Bitcoin since they were named.`,
  freshSub: (fresh: number, day: string) => `${n(fresh)} more ${fresh === 1 ? 'was' : 'were'} named today; ${fresh === 1 ? 'its' : 'their'} first number comes on ${day}.`,
  headlineFirst: (all: number, day: string) => `${APP} named ${n(all)} ${all === 1 ? 'narrative' : 'narratives'} on ${day}.`,
  firstSub: 'How they do against Bitcoin shows from tomorrow.',
  fadingSub: (k: number, names: string) => (k === 0 ? 'None is fading yet.' : `${n(k)} ${k === 1 ? 'is' : 'are'} fading: ${names}.`),
  noneHead: `${APP} has not named a narrative yet.`,
  noneSub: 'It names one when a group of coins starts beating Bitcoin together, and it checks once a day.',
  def: `A narrative is a group of coins on CoinGecko, such as AI agents, that start beating Bitcoin together. When one is named, ${APP} also sets 3 to 5 warning signs. On a day two are hit, the narrative fades or ends.`,
  btc: (down: boolean, p: number, from: number, to: number) =>
    `Bitcoin itself is ${down ? 'down' : 'up'} ${pctSay(p)} over the last 30 days, from $${Math.round(from).toLocaleString('en-US')} to $${Math.round(to).toLocaleString('en-US')}.${down ? ' When Bitcoin falls, beating it can still mean losing money.' : ''}`,
  tableH: (d: string) => `Every narrative, as of ${d}`,
  tableMeta: 'building first, then emerging, fading and ended',
  cols: { name: 'Narrative', stage: 'Stage', named: 'Named on', since: 'Its coins against Bitcoin since it was named', top: 'Top coin this week', ahead: 'Coins beating Bitcoin this week', signs: 'Warning signs hit' },
  daysAgo: (k: number) => (k === 0 ? 'today' : k === 1 ? 'yesterday' : `${n(k)} days ago`),
  thisWeek: (v: string) => `${v} this week`,
  of: (k: number, m: number) => `${n(k)} of ${n(m)}`,
  notYet: 'Not yet',
  /** A number not ready yet names its day. d: '6 Dec 2026' */
  firstOn: (d: string) => `First number on ${d}`,
  legend: { emerging: 'a first sign', building: 'more coins joining', fading: 'two signs hit, after building', ended: 'two signs hit, after emerging or fading', notHit: 'not hit', hit: 'hit' },
  legendCoins: 'Its coins are the ones in the group on the day it was named, each counted equally. A coin in two narratives counts in each. Above 0% means they did better than Bitcoin.',
  runsH: "Each day's check",
  runsMeta: 'newest first',
  runSay: (c: number, p: number, k: number) =>
    `${APP} looked at ${n(c)} coin groups. ${n(p)} showed at least a first sign of beating Bitcoin, and ${k === 0 ? 'none was new enough to name' : k === 1 ? '1 was named' : `${n(k)} were named`}.`,
  today: (d: string) => `Today, ${d}:`,
  nextCheck: 'The next check is tomorrow.',
  showRuns: (k: number) => `Show every day's check (${n(k)})`,
  runCols: { day: 'Day', looked: 'Coin groups looked at', placed: 'Showing a sign', named: 'Named', note: 'Note' },
  // a day's note is already a sentence; notes kept from the first days are put into one
  late: (note: string | null) => { if (!note) return ''; const m = note.match(/^run at (\d\d:\d\d) UTC with (\d+) of (\d+)/); return m ? `Checked late, at ${m[1]} UTC, with ${m[2]} of ${m[3]} groups in.` : note; },
  loading: 'Reading the narratives…',
  error: 'The narratives could not be read just now.',
  tryAgain: 'Try again',
  // the two views
  views: { label: 'Which coins', all: 'All coins', allLong: ", from CoinGecko's groups", sol: 'Solana tokens', solLong: ", from GeckoTerminal's groups" },
  sol: {
    since: `${APP} has read GeckoTerminal's busiest token groups, Solana pools only, every day since 5 December 2026.`,
    headEarly: (k: number, all: number) => `On Solana, ${n(k)} of the ${n(all)} busiest token groups are beating Bitcoin since 5 December.`,
    headWeek: (k: number, all: number) => `On Solana, ${n(k)} of the ${n(all)} busiest token groups are beating Bitcoin this week.`,
    subEarly: (d: string) => `Stages start on ${d}, once ${APP} has a week of its own readings.`,
    headFirst: `${APP} read the busiest Solana token groups for the first time today.`,
    subFirst: 'The first numbers come tomorrow, from a second day of readings.',
    def: (most: number, least: number) => `A token group is GeckoTerminal's grouping of tokens, such as Meme or AI Agents. ${APP} reads up to ${n(most)} of each group's busiest Solana pools once a day; a group with fewer than ${n(least)} gets no number. Its pools are counted equally. CoinGecko keeps no past of which pools were in a group, so these numbers use only ${APP}'s own readings. Nothing here is looked back on.`,
    tableH: (d: string) => `The busiest Solana token groups, as of ${d}`,
    tableMeta: (k: number, all: number) => `the ${n(k)} busiest of ${n(all)} · best against Bitcoin first`,
    cols: (early: boolean) => ({
      group: 'Token group', stage: 'Stage',
      vs: early ? 'Its pools against Bitcoin since 5 Dec' : 'Its pools against Bitcoin this week',
      vol: early ? 'Trading against 5 Dec' : 'Trading against last week',
      top: early ? 'Top pool since 5 Dec' : 'Top pool this week',
      pools: 'Pools counted',
    }),
    tooEarly: 'Too early',
    stageFrom: (d: string) => `From ${d}`,
    noStage: 'No stage',
    times: (x: number) => `${x.toFixed(1)} times`,
    topWhen: (v: string, early: boolean) => `${v} ${early ? 'since 5 Dec' : 'this week'}`,
    tooFew: (k: number, need: number) => `Too few to say. Only ${n(k)} of its pools ${k === 1 ? 'is' : 'are'} on Solana, and ${APP} needs ${n(need)}.`,
    legendEarly: (d: string) => `A stage needs 7 days of ${APP}'s own readings, so every group says Too early until ${d}. ${APP} does not name narratives here or keep a record of them; this view only shows where Solana tokens stand.`,
    showAll: (k: number) => `Show all ${n(k)} token groups`,
    error: 'The Solana token groups could not be read just now.',
  },
  // the strip on the Lists home page
  strip: {
    h: 'Narratives.',
    line: (k: number) => `${APP} has named ${n(k)} ${k === 1 ? 'narrative' : 'narratives'} since 5 December 2026.`,
    sub: (beat: number, hit: number) => `${n(beat)} ${beat === 1 ? 'is' : 'are'} beating Bitcoin since ${beat === 1 ? 'it was' : 'they were'} named. ${n(hit)} ${hit === 1 ? 'has' : 'have'} hit a warning sign set on day one.`,
    link: 'See every narrative',
  },
  one: {
    headline: (name: string, day: string, say: string) => `Since ${name} was named on ${day}, its coins are ${say} against Bitcoin.`,
    headlineToday: (name: string) => `${name} was named today.`,
    sub: (hit: number, all: number, stage: string) =>
      `${n(hit)} of its ${n(all)} warning signs ${hit === 1 ? 'has' : 'have'} been hit. ${{ emerging: 'It is emerging.', building: 'It is building.', fading: 'It is fading.', ended: 'It has ended.' }[stage] ?? ''}`,
    namedBy: `Named by ${APP}`,
    chartH: 'Its coins against Bitcoin since it was named',
    chartMeta: (from: string, to: string, k: number) => `${from} to ${to} · the ${n(k)} coins it had that day, counted equally`,
    chartMetaToday: (k: number) => `Named today · the ${n(k)} coins it had that day, counted equally`,
    chartWait: 'The line starts tomorrow, after the first daily price.',
    namedToday: 'Named today',
    firstPrice: 'The first daily price is tomorrow',
    src: 'The line at 0% is Bitcoin: above it, these coins did better.',
    zero: 'Bitcoin',
    signHit: 'a warning sign was hit',
    chartAria: (now: string | null, back: boolean) => `Its coins against Bitcoin.${now ? ` Since it was named: ${now} now.` : ''}${back ? ' Before that, a dotted looking-back line with the same coins, which flatters the past.' : ''}`,
    back90: 'Looking back, 90 days',
    backShort: 'Looking back',
    backNote: "Looking back with the coins it had on the day it was named. Coins that left or died before then are missing, so this flatters the past. It does not count toward any result.",
    signHitShort: 'sign hit',
    namedMark: (d: string) => `Named ${d}`,
    span30: '30 days after',
    dot: (v: string, days: number) => `${v} after ${days === 1 ? '1 day' : `${n(days)} days`}. The line starts on day 3.`,
    dotShort: (v: string, days: number) => `${v} after ${days === 1 ? '1 day' : `${n(days)} days`}`,
    d7: (say: string) => `Seven days after it was named, its coins were ${say} against Bitcoin.`,
    d7Due: (k: number, d: string) => `It was named ${k === 0 ? 'today' : k === 1 ? '1 day ago' : `${n(k)} days ago`}. Its 7-day result is due on ${d}.`,
    fig7: '7 days after it was named, against Bitcoin',
    figNow: (k: number) => `now, ${k === 1 ? '1 day' : `${n(k)} days`} after it was named, against Bitcoin`,
    figSigns: 'warning signs hit',
    due: (d: string) => `Due ${d}`,
    signsH: (hit: number, all: number) => `Its warning signs: ${n(hit)} of ${n(all)} hit`,
    signsMeta: 'set by rule on the day it was named · checked daily',
    signCols: { sign: 'Warning sign', atNaming: 'On the day it was named', latest: 'Latest reading', hit: 'Hit?', hitOn: 'Hit on' },
    hit: 'Hit',
    notHit: 'Not hit',
    notRead: 'Due at the next daily check',
    signsNote: 'Each sign is checked every day, and can be hit one day and not the next. On a day two are hit, a building narrative is fading, and an emerging or fading one has ended. An ended narrative stays ended.',
    coinsH: (k: number) => `Its ${n(k)} coins on the day it was named`,
    coinsMeta: 'only these coins count, so coins added later cannot flatter it',
    coinCols: { coin: 'Coin', cap: 'Value on the day it was named', price: 'Price that day' },
    topChip: 'Top coin this week',
    back: 'Back to Narratives',
  },
  help: {
    tgVs: "The average change of the group's Solana pools against Bitcoin, each pool counted equally. Above 0% means they did better.",
    tgVol: "How much the group's pools traded on the latest day, against the day compared with. Only pools read on both days count.",
    tgPools: "How many of the group's busiest Solana pools were read that day, up to 20.",
    tgTop: 'The pool in the group that did best against Bitcoin over the same days.',
    stage: 'Emerging is a first sign. Building means more coins are joining. On a day two warning signs are hit, a building narrative is fading, and an emerging or fading one has ended.',
    named: `The day ${APP} named it. Only the coins it had that day count.`,
    since: 'Its coins from the day it was named, each counted equally. Above 0% means they did better than holding Bitcoin.',
    top: 'The coin in this narrative that rose most in the last 7 days.',
    ahead: 'How many of its coins did better than Bitcoin over the last 7 days. More coins beating Bitcoin means the move is spreading.',
    signs: 'Signs set on the day it was named that say the move is over. Each is checked every day, and can be hit one day and not the next.',
    atNaming: 'The value on the day the narrative was named, when the warning sign was set.',
    latest: 'The value at the most recent daily check, and its date.',
    runs: `Once a day ${APP} reads every coin group it watches. A group showing a sign is beating Bitcoin in at least one way. It is named then, unless it already has an open narrative.`,
    coins: 'Coins that join the group later never count, so they cannot make the record look better.',
  },
};
