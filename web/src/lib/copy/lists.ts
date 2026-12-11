// Words for Lists, the first screen.
import { APP } from './app';
import { n, usd, chgSay } from '#lib/format';

export const lists = {
  tagline: 'What happened next, on Solana.',
  title: `${APP}: what happened to trending tokens on Solana`,
  /** The headline, chosen by the numbers: down, up, or about level when the range crosses zero. pct: "7%" */
  headline: {
    down: (pct: string) => `If you bought a token when it hit Solana's trending list, you were down ${pct} a day later, on average.`,
    up: (pct: string) => `If you bought a token when it hit Solana's trending list, you were up ${pct} a day later, on average.`,
    level: "If you bought a token when it hit Solana's trending list, you were about level a day later. Some days up, some days down.",
    /** a range too wide to read: the headline says the middle token, as the table does */
    middle: (dir: 'down' | 'up', pct: string) => `If you bought a token when it hit Solana's trending list, the middle token was ${dir} ${pct} a day later.`,
    /** how the average is made: the vanished markets counted as total losses, and the middle token of the rest */
    made: (gone: string, mid: number) =>
      `That counts the ${gone} whose market vanished as total losses. Of those still trading, the typical token was ${Math.abs(mid) < 0.01 ? 'about flat' : chgSay(mid)}.`,
  },
  /** "That is the average of 412 tokens that made the list from 4 to 13 December 2026. The true average is probably between 11% down and 3% down." */
  under: (k: number, period: string, lo: string, hi: string) =>
    `That is the average of the ${n(k)} tokens from ${period} with a price a day later. The true average is probably between ${lo} and ${hi}.`,
  /** under a headline that says the middle token */
  underMiddle: (k: number, period: string) =>
    `That is the middle of the ${n(k)} tokens from ${period} with a price a day later. A few tokens' jumps make the average too wide to read.`,
  /** One cell with too few tokens at that age: how many so far, or not yet. */
  cellFew: (k: number) => (k === 0 ? 'Not yet' : `Too few to say (${n(k)} so far)`),
  /** a finished day that never had enough tokens */
  cellFewDone: (k: number) => `Too few to say (${n(k)} ${k === 1 ? 'token' : 'tokens'})`,
  goneNone: 'Not counted for this list',
  noChange: 'no change',
  middle: 'the middle token',
  /** in place of a middle token at a total loss: "50% vanished" */
  halfLost: (share: string) => `${share} vanished`,
  halfLostOf: 'of those with a price a day later',
  halfLostNote: 'When half the tokens with a price a day later had vanished, the middle token is a total loss. The row then says the share that vanished.',
  middleNote: (names: string[]) => `† ${names.join(' and ')} ${names.length === 1 ? 'shows' : 'show'} the middle token's change, not the average: a few tokens' jumps make the average and its range too wide to read. The line runs off the scale.`,
  record: (since: string) => `${APP} has saved these lists every 15 minutes since ${since}.`,
  proof: "Each day's lists are written to Solana that night, so nobody can change them later.",
  /** Until the first daily record is on Solana: say what happens, not what has not happened yet. */
  proofNot: "Each day's lists get a fingerprint that night, to be written to Solana. None is on Solana yet.",
  proofLink: "See yesterday's record",
  tableH: 'What happened to the tokens on each list',
  cols: { list: 'List', n: 'Tokens that appeared', h1: 'Price 1 hour later', h6: 'Price 6 hours later', d1: 'Price a day later (likely between)', typical: 'Typical move', updown: 'Went up / went down', gone: 'Gone within a day' },
  upDown: (up: string, down: string) => `${up} / ${down}`,
  poolsH: 'Solana token lists',
  poolsHow: 'Each token here trades in one pool, and that market can vanish. A token whose pool emptied counts as a total loss, so the average mostly shows how many vanished.',
  coinsH: 'CoinGecko coin lists',
  coinsHow: 'These coins trade in many places, so none vanishes in a day. The average is the plain price change. Ups and downs cancel, so read the typical move too.',
  staleNote: (k: number) => `${n(k)} ${k === 1 ? "token's price" : "tokens' prices"} had not moved a day later because nobody traded. ${k === 1 ? 'It is' : 'They are'} left out, not counted as no change.`,
  emptyNote: (k: number) => `${n(k)} ${k === 1 ? "token's pool was" : "tokens' pools were"} already empty when ${k === 1 ? 'it' : 'they'} appeared, so nobody could buy at the price shown. ${k === 1 ? 'It is' : 'They are'} left out of every number.`,
  /** the random tokens are read against the listed tokens that got one, not the whole list */
  comparedNote: (name: string, k: number, of: number, v: string | null) =>
    `Only ${n(k)} of the ${n(of)} ${name} tokens were old enough to have a similar token to pick.` + (v ? ` Those ${n(k)} were ${v} a day later, on average. That is the number to set beside the random tokens.` : ''),
  /** "−7% (−11% to −3%)" */
  dayCell: (v: string, lo: string, hi: string) => `${v} (${lo} to ${hi})`,
  rows: { trending_pools: 'Trending on Solana', trending_search_pools: 'Most searched', search_trending: 'Trending on CoinGecko', gainers: 'Biggest gainers', losers: 'Biggest losers', new_pools: 'Newly launched', random: 'Random tokens, for comparison' },
  tooFew: (k: number, need: number) => (k === 0 ? 'Too early to say. None of its tokens is a day old yet.' : `Too few to say. Only ${n(k)} tokens so far, and ${APP} needs ${n(need)}.`),
  help: {
    n: 'A token counts once per list per day, the first time it shows up.',
    change: 'The average price change from the moment a token first appeared on the list. Minus means buyers at that moment were losing.',
    range: `The true average is probably inside these two numbers. A wide gap means ${APP} has not seen enough tokens yet.`,
    gone: "Gone means the token's pool fell under $1,000, or lost 90% of its money, within 24 hours. You could no longer sell for much. Only tokens at least a day old are counted, and only those whose pool held $1,000 or more when they appeared. It is not counted for a list of coins with no single pool to check.",
    random: `For each listed token that had one, ${APP} picked a similar token that was not on the list, in the same hour. Most listed tokens are too new to have one. This row shows what happened to the picks.`,
  },
  rowLink: 'See every token on this list, day by day',
  // the strip says "1 in N", as the Launchpads page does
  launchpads: (oneIn: number, best: string, bestPct: string, worst: string, worstPct: string) =>
    `Only 1 in ${n(oneIn)} tokens launched a week ago is still trading. Best: ${best}, ${bestPct}. Worst: ${worst}, ${worstPct}.`,
  /** the strip's second sentence; the first is the Launchpads page's own (front.verdict.later) */
  launchpadsBest: (best: string, bestPct: string, worst: string, worstPct: string) => `Best: ${best}, ${bestPct}. Worst: ${worst}, ${worstPct}.`,
  launchpadsH: 'Launchpads.',
  launchpadsLink: 'Compare launchpads',
  narratives: (named: number, since: string, beating: number, warned: number) =>
    `${APP} has named ${n(named)} since ${since}. ${n(beating)} are beating Bitcoin. ${n(warned)} have hit a warning sign set on day one.`,
  narrativesH: 'Narratives.',
  narrativesLink: 'See every narrative',
  wallet: {
    h: 'Did you buy tokens while they were trending?',
    placeholder: 'Paste your Solana wallet address',
    button: 'Check this wallet',
    note: `${APP} reads public trades only. You sign nothing.`,
    loading: "Reading this wallet's last 100 trades. This takes a few seconds.",
    some: (k: number, pct: string, dir: 'down' | 'up') => `You bought ${n(k)} tokens while they were on a trending list. A day later you were ${dir} ${pct} on them, on average.`,
    none: (since: string) => `None of this wallet's last 100 trades was a token on a list that day. ${APP}'s lists start on ${since}.`,
    noTrades: `This wallet has no trades that ${APP} can find.`,
    bad: 'That does not look like a Solana address. An address is 32 to 44 letters and numbers. Check it was copied whole.',
    failed: `${APP} could not read this wallet just now. Try again in a minute.`,
    empty: 'Paste a Solana wallet address first.',
    lead: `${APP} looks at your last 100 trades and shows which tokens were on a list when you bought them.`,
    label: 'Your Solana wallet address',
    narrH: 'Which narratives are your coins in?',
    narrNote: `${APP} reads public balances only. You sign nothing.`,
    narrLead: `${APP} looks at the coins in your wallet and shows which of these narratives they belong to.`,
  },
  /** The wallet result. A pasted address is the reader's own, so it says "you". */
  w: {
    title: `Your buys of trending tokens · ${APP}`,
    titleNarr: `What this wallet holds · ${APP}`,
    crumb: 'Wallet',
    crumbHome: 'Lists',
    crumbNarr: 'Narratives',
    tryAgain: 'Try again',
    tabs: { lists: 'Buys while trending', narratives: (own: boolean) => (own ? 'What you hold' : 'What it holds'), aria: 'What to show for this wallet' },
    narr: {
      loading: "Reading this wallet's coins. This takes a few seconds.",
      head: (k: number) => `Your coins are in ${n(k)} ${k === 1 ? 'narrative' : 'narratives'}.`,
      fading: (names: string[]) => (names.length === 0 ? 'None is fading.' : names.length === 1 ? `One is fading: ${names[0]}.` : `${n(names.length)} are fading: ${names.join(', ')}.`),
      none: `None of your coins is in a narrative ${APP} follows.`,
      noneH: `No coin in this wallet is in a narrative ${APP} follows.`,
      follows: (k: number) => `${APP} has named ${n(k)} ${k === 1 ? 'narrative' : 'narratives'} so far.`,
      noneLink: 'See every narrative',
      tableH: `Coins in a narrative ${APP} named`,
      meta: (day: string, out: number) => `worth at ${day} prices · ${n(out)} other ${out === 1 ? 'coin is' : 'coins are'} in no narrative`,
      cols: { name: 'Narrative', stage: 'Stage', coins: 'Coins held', worth: 'Worth', since: 'Its coins against Bitcoin since it was named', signs: 'Warning signs hit' },
      of: (k: number, m: number) => `${n(k)} of ${n(m)}`,
      note: "A coin counts when it was one of the narrative's coins on the day it was named. The numbers are the narrative's, not yours.",
      linkLists: 'See your buys of tokens while they were trending',
      linkAll: 'Every narrative',
      // the whole holding: every token, in three groups
      whole: (own: boolean, k: number, worth: number) => `${own ? 'You hold' : 'This wallet holds'} ${n(k)} ${k === 1 ? 'token' : 'tokens'}, worth ${usd(worth)} in all.`,
      split: (a: number, b: number, c: number) =>
        `${a ? n(a) : 'None'} ${a === 1 ? 'is a coin' : 'are coins'} in a narrative ${APP} named, ${b ? n(b) : 'none'} ${b === 1 ? 'is a listed coin' : 'are listed coins'} in none, and ${c ? n(c) : 'none'} ${c === 1 ? 'is a token' : 'are tokens'} not listed on CoinGecko.`,
      partial: (own: boolean, read: number, all: number) => `${APP} read ${n(read)} of the ${n(all)} tokens ${own ? 'you hold' : 'it holds'}: the largest. The rest are left out of every number here.`,
      namedNone: `No coin in this wallet is in a narrative ${APP} named.`,
      listedH: `Listed coins in no narrative ${APP} named`,
      listedMeta: 'largest first',
      unlistedH: 'Tokens not listed on CoinGecko',
      unlistedMeta: 'largest first',
      cols2: { coin: 'Coin', token: 'Token', worth: 'Worth', groups: 'CoinGecko groups', pad: 'Launchpad', pool: 'Money in its pool', state: 'Still trading?' },
      noGroup: `None that ${APP} reads`,
      notChecked: 'Not checked',
      noneChecked: (from: string) => `None of these is a launch ${APP} checked: they launched before ${from}, or on a launchpad it does not follow.`,
      noneCheckedNoDate: `None of these is a launch ${APP} checked.`,
      more: (k: number) => `Show the other ${n(k)} worth $1 or more`,
      bar: { aria: 'Where its worth sits', named: `In a narrative ${APP} named`, listed: 'Listed coins in no narrative', unlisted: 'Not listed on CoinGecko' },
      trading: 'Still trading',
      below: (line: string) => `No, under ${line}`,
      notKnown: 'Not known',
      on: (day: string) => `at the last check, ${day}`,
      now: 'now',
      dust: (k: number) => `Show ${n(k)} more, each worth under $1 or not known`,
      dustHide: 'Show fewer',
      listedNote: `The groups are the CoinGecko categories ${APP} reads each day. A coin in none of them may still belong to others.`,
      unlistedNote: (line: string, any: boolean, own: boolean) => `A token is still trading when its pool holds ${line} or more${any ? `. For a launch ${APP} checked, that is at its last check; for the rest, now` : ', now'}. Worth is what ${own ? 'you hold' : 'it holds'} at today's price, not what was paid.`,
    },
    head: (k: number) => `You bought ${n(k)} ${k === 1 ? 'token' : 'tokens'} while ${k === 1 ? 'it was' : 'they were'} on a trending list.`,
    sub: (dir: 'down' | 'up', pct: string) => `A day later you were ${dir} ${pct} on them, on average.`,
    subOne: (dir: 'down' | 'up', pct: string) => `A day later you were ${dir} ${pct} on it.`,
    subNotYet: 'Their prices a day later are not in yet.',
    // the other buys are counted, not priced: a day-later price for each would cost a CoinGecko call
    others: (m: number) => `${n(m)} other ${m === 1 ? 'buy was' : 'buys were'} on no list that day.`,
    othersNote: (m: number) => `Its ${n(m)} other ${m === 1 ? 'buy is' : 'buys are'} counted, but ${APP} does not check ${m === 1 ? 'its price' : 'their prices'} a day later.`,
    noneH: 'No buy was on a list that day.',
    noTradesH: 'No trades found.',
    noTrades: `${APP} looks at token trades on Solana. This wallet has made none yet.`,
    // the heading above already says when the lists start
    none: (_since: string) => `${APP} looked at this wallet's last 100 trades.`,
    noneLink: 'See what happened to the tokens on each list',
    checked: (at: string) => `checked ${at}`,
    fig: {
      avg: (k: number) => `a day later, on the ${n(k)} ${k === 1 ? 'token' : 'tokens'} bought while trending`,
      gone: (k: number) => `${k === 1 ? 'token' : 'tokens'} bought while trending ${k === 1 ? 'was' : 'were'} gone within a day`,
      others: 'other buys, on no list that day',
    },
    othersH: "This wallet's other buys, on no list that day",
    othersMeta: 'one row a token · newest first',
    oCols: { token: 'Token', pad: 'Launchpad', buys: 'Buys', paid: 'Paid', last: 'Last bought' },
    listedCoin: 'Listed on CoinGecko',
    unknownToken: `Not a launch or coin ${APP} knows`,
    tableH: 'Your buys of tokens that were on a list',
    tableMeta: 'newest first · times are UTC',
    cols: { token: 'Token', bought: 'Bought', paid: 'Paid', list: 'On which list', appeared: 'Appeared on the list', later: 'Price a day after it appeared', outcome: 'Outcome' },
    rank: (r: number) => `number ${r} on the list`,
    alsoOn: (k: number) => `and ${k} more ${k === 1 ? 'list' : 'lists'} that day`,
    before: 'before this buy',
    after: 'after this buy',
    gone: 'Gone',
    kept: 'Not gone',
    notYet: 'Not in yet',
    coin: 'A coin: no pool',
    note: `This is the token's price change in the day after it appeared on the list. It is not what you made: ${APP} does not see what you sold for. Only the last 100 trades are read.`,
    linkLists: 'See what happened on each list',
    linkNarr: (own: boolean) => (own ? 'See what you hold' : 'See what it holds'),
    help: {
      list: 'The list the token was on when it was bought, and its place on that list.',
      appeared: 'When the token first appeared on that list that day, and whether that was before or after the buy.',
    },
  },
  /** One list: the day table and the token table. The headline keeps the home page's shape
   *  with the list's own name ("hit" is kept for every list). */
  one: {
    hit: { trending_pools: "Solana's trending list", trending_search_pools: 'the most searched list', search_trending: "CoinGecko's trending list", gainers: 'the biggest gainers list', losers: 'the biggest losers list', new_pools: 'the newly launched list' } as Record<string, string>,
    headlineMiddle: (where: string, dir: 'down' | 'up', size: string) => `If you bought a token when it hit ${where}, the middle token was ${dir} ${size} a day later.`,
    /** a check the list's numbers leave out, in place of a price change */
    how: { empty_start: 'Pool already empty', stale: 'No trades', wrong: 'Reading left out' } as Record<string, string>,
    howNote: "A price change is shown as the list counts it. −100% means the pool had emptied. 'Pool already empty' means it held under $1,000 when the token appeared, so the token is left out. 'No trades' means the price had not moved because nobody traded.",
    headline: (where: string, dir: 'down' | 'up' | 'level', size: string) =>
      dir === 'level' ? `If you bought a token when it hit ${where}, you were about level a day later. Some days up, some days down.`
        : `If you bought a token when it hit ${where}, you were ${dir} ${size} a day later, on average.`,
    tooFew: (where: string, seen: number, need: number) => `Too few to say yet what happened after a token hit ${where}. ${APP} has seen ${n(seen)} so far, and needs ${n(need)}.`,
    firstDay: (where: string, firstLater: string) => `${APP} is saving ${where} every 15 minutes. The first day-later numbers arrive ${firstLater}.`,
    // Newly launched has no random tokens row
    noComparison: 'No comparison: Not needed',
    daysH: 'Day by day',
    gap: (from: string, to: string) => `† No lists saved from ${from} to ${to} UTC`,
    gapNote: `† On that day ${APP} saved no lists for part of the day. A token on the list only then is not counted. A token already on it may show a later first time.`,
    dayCols: { day: 'Day', n: 'Tokens that appeared', d1: 'Price a day later (likely between)', gone: 'Gone within a day', written: 'Written to Solana' },
    writtenYes: 'Yes',
    writtenWait: 'Waiting to be sent',
    writtenToday: 'Tonight at 00:20 UTC, once the day is over',
    // a reading not taken yet is never a blank cell
    due: (hhmm: string, tomorrow: boolean) => (tomorrow ? `Due tomorrow, ${hhmm}` : `Due ${hhmm}`),
    notRead: 'Not known',
    notYetKnown: 'Not yet known',
    today: (d: string) => `Today, ${d}`,
    soFar: (k: number) => `${n(k)} so far`,
    showAll: (k: number) => `Show all ${n(k)} tokens`,
    gecko: 'On GeckoTerminal',
    geckoCoin: 'On CoinGecko',
    open: 'Open',
    /** the link's name for screen readers: 'Open BB84 / SOL on GeckoTerminal' */
    openOn: (token: string, pool: boolean) => `Open ${token} on ${pool ? 'GeckoTerminal' : 'CoinGecko'}`,
    tokensH: (day: string) => `Every token on this list on ${day}`,
    tokensNone: 'No token first appeared on this list that day.',
    back: 'All lists',
    written: 'Written to Solana',
    cols: { token: 'Token', h1: 'Price 1 hour later', h6: 'Price 6 hours later', d1: 'Price a day later', moneyThen: 'Pool money then', moneyDay: 'Pool money a day later' },
  },
  // the Lists screen
  tooFewHead: (seen: number, need: number) => `Too few to say yet what happened after a token hit Solana's trending list. ${APP} has seen ${n(seen)} so far, and needs ${n(need)}.`,
  // the box names the same moment as the headline
  fillsH: (from: string, now = new Date()) => {
    const t = new Date(new Date(from).getTime() + 864e5), hm = t.toISOString().slice(11, 16);
    const today = now.toISOString().slice(0, 10) === t.toISOString().slice(0, 10);
    const M = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
    return today ? `The table fills in today at ${hm} UTC.` : `The table fills in at ${hm} UTC on ${t.getUTCDate()} ${M[t.getUTCMonth()]} ${t.getUTCFullYear()}.`;
  },
  fills: `That is when the first tokens ${APP} saw are a day old. Until then it cannot say what happened to them a day later.`,
  ownRandom: `Picked at random by ${APP}, so it has no comparison`,
  defs: (gone: string) => `Each price is the average change from the moment a token first appeared on the list that day. Gone means ${gone}. The grey band behind each row is where the random tokens' average probably lies. Random tokens are compared with every list except Newly launched, which is already a random pick.`,
  worstFirst: 'worst first',
  /** The day of the first day-later numbers: 'on 5 December 2026', or 'today at 10:08 UTC' on that day. */
  whenLater: (from: string, now = new Date()) => {
    const t = new Date(new Date(from).getTime() + 864e5), today = now.toISOString().slice(0, 10) === t.toISOString().slice(0, 10);
    return today ? `today at ${t.toISOString().slice(11, 16)} UTC` : `on ${t.getUTCDate()} ${['January','February','March','April','May','June','July','August','September','October','November','December'][t.getUTCMonth()]} ${t.getUTCFullYear()}`;
  },
  firstDay: (started: string, firstDayLater: string) => `${APP} started saving trending lists on ${started}. The first day-later numbers arrive ${firstDayLater}.`,
  loading: 'Loading the latest numbers.',
  error: `${APP} could not load the numbers just now. Nothing is lost. Try again in a moment.`,
  tryAgain: 'Try again',
  nav: ['Lists', 'Launchpads', 'Narratives', 'Editions', 'How it works'],
};
