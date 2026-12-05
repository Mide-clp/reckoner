// Every word of the Guide (A tour of {APP}), from the designer's guide-content.js (HANDOFF 5 Dec 05:18). The app's name is
// written {APP} here and put in by guideCopy(), so the rename on Fri 11 December changes one line (#lib/copy/app).
// A value in {braces} is a live figure read by the page; one that is not available yet leaves its sentence out.
/* eslint-disable */
// @ts-nocheck
import { APP } from './app';

function make() {

  const G: any = {};

  G.thing = { name: 'Something on a date, and what happened next', line: '{APP} writes down what was listed, launched or named on Solana, and on which day. Then it counts what happened next: to a token on a list, to a launchpad\'s new tokens, and to a narrative\'s coins.' };
  G.boundary = { name: '{APP}' };

  // The kinds of part. Each kind always has the same form on the drawing.
  G.kinds = { source: 'Where data comes from', working: '{APP} at work', kept: 'Where records are kept', get: 'What you get', seal: 'A seal anyone can check', bring: 'What you bring' };

  // The three ways to see the finished model.
  G.views = [
    { key: 'assembled', name: 'Assembled', phone: 'In order', line: 'Everything in place, in three rows: Lists at the back, Narratives in the middle, Launchpads at the front. Click any part. On a phone, the parts in order, top to bottom.' },
    { key: 'exploded', name: 'Exploded', line: 'Pulled apart: where data comes from, {APP} at work, what is kept, and what you get.' },
    { key: 'plan', name: 'Plan', line: 'From above, like a map, with every path named.' },
  ];
  G.layers = { source: 'Where data comes from', working: '{APP} at work', kept: 'What is kept', get: 'What you get', bring: 'What you bring' };

  // The parts, in the order the build places them, which is the order of the journey. Each: what it means for you, where you meet it, and a live example.
  G.parts = [
    { n: 1, id: 'coingecko', kind: 'source', layer: 'source', name: 'CoinGecko', line: 'Lists, prices and coin groups',
      means: 'Where {APP} reads everything: six token lists, every token\'s price and pool, and CoinGecko\'s groups of coins. Every page carries its name.',
      where: { page: 'How it works', href: '/method', action: 'See what {APP} reads' }, example: 'Data by CoinGecko API. {mode_line}' },
    { n: 2, id: 'saver', kind: 'working', layer: 'working', name: 'Saves the lists', line: 'Every 15 minutes',
      means: 'Every 15 minutes {APP} saves six lists, such as Solana\'s trending list. A token counts once per list per day, the first time it shows up.',
      where: { page: 'One list', href: '/list/trending_pools', action: 'See every token on a list' }, example: '{lists_n} lists, saved since 4 December 2026.' },
    { n: 3, id: 'record', kind: 'kept', layer: 'kept', name: 'The day\'s record', line: 'One layer per day',
      means: 'Each day\'s lists, and each narrative named that day with its coins and warning signs, kept as they were. Nothing is overwritten.',
      where: { page: 'One list', href: '/list/trending_pools', action: 'Open a day' }, example: '{days_n} days kept so far.' },
    { n: 4, id: 'solana', kind: 'seal', layer: 'source', name: 'Solana', line: 'Written there each night',
      means: 'At 00:05 UTC each night the day\'s record is written to Solana, before anyone knows how its tokens did. Nobody can change it later, and anyone can check it.',
      where: { page: 'One list', href: '/list/trending_pools', action: 'See yesterday\'s record' }, example: 'Written each night at 00:05 UTC.' },
    { n: 5, id: 'checker', kind: 'working', layer: 'working', name: 'Checks prices', line: '1 hour, 6 hours and a day later',
      means: 'For each token on a list, {APP} checks its price 1 hour, 6 hours and a day after it first appeared. It checks a random token from the same hour the same way, for comparison.',
      where: { page: 'Lists', href: '/', action: 'Read a row' }, example: 'Random tokens, a day later: {rand_avg} on average.' },
    { n: 6, id: 'card', kind: 'get', layer: 'get', name: 'The report card', line: 'Every list, worst first',
      means: 'One table of each list\'s tokens: their price 1 hour, 6 hours and a day later, with a likely range. It shows how many were gone within a day, and the random tokens beside them.',
      where: { page: 'Lists', href: '/', action: 'Read the table' }, example: '{trend_say}' },
    { n: 7, id: 'launchpads', kind: 'source', layer: 'source', name: 'Launchpads', line: 'Where new tokens appear',
      means: 'Sites where anyone can launch a token with one button. {APP} watches five of them.',
      where: { page: 'Launchpads', href: '/launchpads', action: 'Compare launchpads' }, example: 'Watched now: {pad_names}.' },
    { n: 8, id: 'checks', kind: 'working', layer: 'working', name: 'Checks new tokens', line: 'From 1 hour to 7 days',
      means: '{APP} checks about 1 in 5 new tokens, picked by the hour they launched, at 1 hour, 6 hours, 1 day, 3 days and 7 days. Is its pool still $5,000 or more? Then it is still trading. If not, it is gone.',
      where: { page: 'How it works', href: '/method', action: 'See how tokens are picked' }, example: '{sampled_24h} new tokens checked from the last day.' },
    { n: 9, id: 'tables', kind: 'kept', layer: 'kept', name: 'Survival tables', line: 'One layer per age',
      means: 'Every check is kept, age by age, for each launchpad.',
      where: { page: 'One launchpad', href: '/launchpads', action: 'Open a launchpad' }, example: '{launches_followed} tokens checked so far.' },
    { n: 10, id: 'curve', kind: 'get', layer: 'get', name: 'The launchpad chart', line: 'How many still trade',
      means: 'This week\'s share of new tokens still trading, from launch to 7 days, for each launchpad, with one plain sentence under it.',
      where: { page: 'Launchpads', href: '/launchpads', action: 'Read the chart' }, example: '{sentence}' },
    { n: 11, id: 'namer', kind: 'working', layer: 'working', name: 'Names narratives', line: 'Once a day',
      means: 'Once a day {APP} names a group of coins that starts beating Bitcoin together. It freezes its coins, and sets the 3 to 5 warning signs that would say the move is over. Then it checks them every day.',
      where: { page: 'How it works', href: '/method#narratives', action: 'See how narratives are named' }, example: '{narr_n} narratives named since 5 December 2026.' },
    { n: 12, id: 'narr', kind: 'get', layer: 'get', name: 'The Narratives page', line: 'Each one against Bitcoin',
      means: 'Every narrative {APP} has named: its coins against Bitcoin since that day, its stage, its warning signs hit, and its result 7 days later.',
      where: { page: 'Narratives', href: '/narratives', action: 'Open a narrative' }, example: '{narr_say}' },
    { n: 13, id: 'wallet', kind: 'bring', layer: 'bring', name: 'Your wallet', line: 'Optional. Paste it, sign nothing',
      means: 'Paste a Solana wallet address to see which of its buys were on a list that day, and which narratives its coins are in. {APP} reads public trades only.',
      where: { page: 'Lists', href: '/#wp-h', action: 'Paste your wallet' }, example: '{APP} reads the last 100 trades of the address you paste.' },
  ];
  // Old part ids still open the nearest part
  G.alias = { postgres: 'record', api: 'card', sampler: 'checks', spots: 'checks', reader: 'checks', counts: 'tables', screen: 'card', sites: 'card', edition: 'solana', chain: 'solana', key: 'wallet', meter: 'coingecko' };
  // Paths, [from, to, what moves] (the plan view names them)
  G.joins = [[1, 2, 'the lists, every 15 minutes'], [2, 3, 'each day\'s lists'], [3, 4, 'written each night'], [1, 5, 'prices'], [2, 5, 'each token, as it appears'], [5, 6, '1, 6 and 24 hours later'],
    [7, 8, 'new tokens'], [8, 9, 'each check'], [9, 10, 'the week\'s curve'], [1, 11, 'coin groups, each day'], [11, 3, 'its coins and warning signs'], [11, 12, 'against Bitcoin, each day'], [13, 6, 'your buys, if you paste a wallet']];

  G.sheet = {
    title: '{APP}',
    // The opening view: the report card, drawn with nothing in it yet. The build fills it.
    chart: { title: 'What happened to the tokens on each list', sub: 'Price a day after a token first appeared, on average', empty: 'Nothing drawn yet', go: 'Build {APP}' },
    alt: '{APP} drawn as a model in three rows. At the back, a board of data from CoinGecko. Row one, Lists: a machine saves the lists every 15 minutes, and a second machine checks each token\'s price 1, 6 and 24 hours later. A screen shows the report card. Behind it, a stack holds each day\'s record, and an arm writes it to Solana, a chain of blocks with a seal, each night. Row two, Narratives: a machine names groups of coins once a day and sends their coins and warning signs to the day\'s record. A screen shows each against Bitcoin. Row three, Launchpads: five launchpads outside on the left send new tokens to a machine that checks each at five ages. A stack keeps one layer per age, and a screen shows this week\'s chart. In front, your wallet, joined to the report card by a dashed line, only if you paste it.',
    altEmpty: 'The report card, empty: one row for each of six lists and the random tokens, and a price axis from 40% down to 40% up. Nothing is drawn yet.',
    done: '{APP} is built. Next, follow a token on a list, a launchpad\'s new token, and a narrative through it.',
  };
  G.start = ['{APP}, built part by part.', 'A token on a list, stop by stop. Then a new token, then a narrative.', 'Where to find each part in the app.'];

  // The three journeys. seg: which journey. part: where it is. band: which layer of a record it sits in. hour: the checker's clock.
  // mark: down, gone, alive or hit; chip: token, coin (a narrative's group) or sheet.
  G.segs = [['list', 'A token on a list', 'Listed'], ['launch', 'A new token', 'Launched'], ['narr', 'A narrative', 'Named']];
  G.stations = [
    { n: 1, seg: 'list', state: 'On a list', part: 1, chip: 'token', short: 'On Solana\'s trending list', means: 'At 14:15 UTC a token appears on Solana\'s trending list on CoinGecko.' },
    { n: 2, seg: 'list', state: 'Saved', part: 2, chip: 'token', short: 'Saved at 14:15', means: '{APP} saves the list, as it does every 15 minutes. The token counts once today, from 14:15.' },
    { n: 3, seg: 'list', state: 'In the day\'s record', part: 3, band: 2, chip: 'token', short: 'In today\'s record', means: 'The day\'s lists are kept as they were, with the token on today\'s layer.' },
    { n: 4, seg: 'list', state: 'Written to Solana', part: 4, chip: 'sheet', short: 'Written to Solana at 00:05', means: 'At 00:05 UTC the day\'s record is written to Solana, before anyone knows how its tokens did. Nobody can change it later.' },
    { n: 5, seg: 'list', state: '1 hour later', part: 5, hour: 1, chip: 'token', mark: 'down', twin: true, short: '1 hour later: down 9%', means: 'At 15:15 its price is down 9%. A random token from the same hour, checked the same way, is down 1%.' },
    { n: 6, seg: 'list', state: '6 hours later', part: 5, hour: 6, chip: 'token', mark: 'down', twin: true, short: '6 hours later: down 14%', means: 'At 20:15 it is down 14%. The random token is down 2%.' },
    { n: 7, seg: 'list', state: 'A day later', part: 5, hour: 12, chip: 'token', mark: 'down', twin: true, short: 'A day later: down 21%', means: 'At 14:15 the next day it is down 21%. The random token is down 3%.' },
    { n: 8, seg: 'list', state: 'In the report card', part: 6, chip: 'token', mark: 'down', short: 'One of {trend_n} on the trending row', short0: 'On the trending row', means0: 'It is one of the tokens averaged on the trending row.', means: 'It is one of {trend_n} tokens averaged on the trending row. {trend_say}' },
    { n: 9, seg: 'launch', state: 'Launched', part: 7, chip: 'token', short: 'Launched on pump.fun', means: 'Someone presses launch on a launchpad, and a new token appears.' },
    { n: 10, seg: 'launch', state: 'Checked at 1 hour', part: 8, band: 0, chip: 'token', mark: 'alive', short: 'Still trading at 1 hour', means: 'Picked for the hour it launched, then checked: its pool still holds $5,000 or more. So did {s1h} of this week\'s tokens.' },
    { n: 11, seg: 'launch', state: 'Checked at 1 day', part: 8, band: 2, chip: 'token', mark: 'gone', short: 'Gone at 1 day', means: 'Its pool fell under $5,000. {gone24h} of this week\'s tokens were gone by now.' },
    { n: 12, seg: 'launch', state: 'Counted', part: 9, band: 4, chip: 'token', mark: 'gone', short: 'Counted as gone', means: 'It is counted in its launchpad\'s survival table at each age. Only {s7d} of this week\'s tokens were still trading after 7 days.' },
    { n: 13, seg: 'launch', state: 'On the chart', part: 10, chip: 'token', mark: 'gone', short: 'One step down on the chart', means: 'You see it as part of the drop at 1 day on this week\'s chart.' },
    { n: 14, seg: 'narr', state: 'Named', part: 11, chip: 'coin', short: 'AI Agents, named on 5 Dec', means: 'On 5 December 2026 the coins in CoinGecko\'s AI Agents group start beating Bitcoin together, and {APP} names the narrative.' },
    { n: 15, seg: 'narr', state: 'Frozen and written down', part: 3, band: 1, chip: 'coin', short: 'Its coins and 4 warning signs, frozen', means: 'Its coins that day, and 4 warning signs that would say the move is over, go into the day\'s record. They are written to Solana that night. Coins added later never count.' },
    { n: 16, seg: 'narr', state: 'Checked every day', part: 11, chip: 'coin', mark: 'alive', short: 'Warning signs checked: none hit', means: 'Every day {APP} reads each warning sign again.' },
    { n: 17, seg: 'narr', state: 'A warning sign is hit', part: 11, chip: 'coin', mark: 'hit', short: 'A warning sign is hit', means: 'On 9 December fewer than 40% of its coins beat Bitcoin over 7 days: one warning sign is hit. On a day two are hit, it fades or ends.' },
    { n: 18, seg: 'narr', state: 'On the Narratives page', part: 12, chip: 'coin', short: 'Its result: 7 days later', means: 'You see its coins against Bitcoin since it was named, and its warning signs. On 12 December you see its 7-day result, counted in the record whatever it is.' },
  ];

  // How to use it: each screen, its one action, and the part you meet there
  G.use = [
    { page: 'Lists', href: '/', action: 'Read the table', part: 6, line: 'See what happened to the tokens on each list.' },
    { page: 'One list', href: '/list/trending_pools', action: 'See every token on a list', part: 2, line: 'Every token on one list, one day, and what each did.' },
    { page: 'One list', href: '/list/trending_pools', action: 'See yesterday\'s record', part: 4, line: 'The day\'s list, written to Solana.' },
    { page: 'Launchpads', href: '/launchpads', action: 'Compare launchpads', part: 10, line: 'How long new tokens last on each launchpad.' },
    { page: 'Narratives', href: '/narratives', action: 'Open a narrative', part: 12, line: 'Its coins against Bitcoin, and its warning signs.' },
    { page: 'Lists', href: '/#wp-h', action: 'Paste your wallet', part: 13, line: 'Which of your buys were on a list that day. Optional.' },
  ];

  // What {APP} never does without you: one line under the model, and a mark on Your wallet
  G.neverLine = 'Nothing here needs your approval or an account, and {APP} never moves money.';

  // All terms, in the one word list (docs/design/WORDS.md) and the term list of product review 1. The glossary is called All terms everywhere (PRODUCT-VOICE).
  G.words = [
    ['Lists', [
      ['List', 'One of six token lists on CoinGecko that {APP} saves every 15 minutes, such as Solana\'s trending list.'],
      ['First appeared', 'The first time a token shows up on a list on a day. It counts once per list per day, from then.'],
      ['Random tokens, for comparison', 'Tokens from the same hour that were not on the list, checked the same way, so you can tell a list\'s effect from the market\'s.'],
      ['Report card', 'The table of every list: price 1 hour, 6 hours and a day later, likely range, and gone within a day.'],
      ['Written to Solana', 'Each night at 00:05 UTC the day\'s record is written to Solana, so nobody can change it later.'],
    ]],
    ['Narratives', [
      ['Narrative', 'A group of coins on CoinGecko, such as AI agents, that start beating Bitcoin together, named by {APP} on a date.'],
      ['Warning sign', 'One of 3 to 5 signs set on the day a narrative is named that would say the move is over. Checked every day.'],
      ['Its coins', 'The coins in the group on the day it was named, each counted equally. Coins added later never count.'],
      ['Beating Bitcoin', 'Its coins did better than Bitcoin over the same days. When Bitcoin falls, that can still mean losing money.'],
    ]],
    ['Tokens and pools', [
      ['Token', 'One new coin on Solana and its first pool. If it moves to a new pool, it is still the same token.'],
      ['Pool', 'The place on a trading venue where a token can be swapped for another, usually SOL.'],
      ['Launchpad', 'A site where anyone can create a token and a pool with one button.'],
      ['Venue', 'A trading program on Solana that holds pools. A launchpad uses one or more.'],
      ['Bonding curve', 'A launchpad\'s starter pricing: the price rises by a fixed rule as people buy, before there is an open pool.'],
      ['Moved to an open pool', 'The token left its bonding curve and got an open pool that anyone can trade in.'],
      ['Token address', 'A token\'s address on Solana.'],
      ['SOL', 'Solana\'s own coin. Most new pools trade against it.'],
      ['Listed on CoinGecko', 'CoinGecko has given the token its own coin page.'],
    ]],
    ['Still trading and gone', [
      ['Still trading', 'The token\'s pool still holds $5,000 or more to trade against at that check. This is the headline everywhere.'],
      ['Gone', 'Under the $5,000 line at a check, and from then on.'],
      ['The $5,000 line', 'The least a pool must hold for its token to count as still trading. The full chart can move it to $1,000 or $25,000.'],
      ['Traded that day', 'At least one trade in the day before the check. The full chart can count this instead; then every sentence says traded that day.'],
      ['Liquidity', 'The money sitting in a pool that lets people trade.'],
      ['Reserve', 'The value a pool holds at a check, in US dollars.'],
      ['Too early', 'The token has not reached this age yet, so it is left out of this age\'s figure. It is never counted as still trading.'],
      ['Reached this age', 'The tokens that have lived to this age, so this check counts for them. At 7 days: tokens a week old.'],
      ['Not read', 'The check could not be read, so it is left out.'],
      ['Cause', 'Why a token fell under the $5,000 line.'],
      ['Liquidity removed', 'One removal took half the pool or more.'],
      ['Faded away', 'The pool drained without one large removal.'],
      ['Not covered', 'The venue does not report liquidity events, so the cause is not known.'],
      ['Runner', 'A token whose price stood at ten times its first check or more at two checks in a row, in a pool holding at least $3,000.'],
    ]],
    ['Counting', [
      ['Age', 'Time since the pool was created.'],
      ['Check', 'One look at a token\'s pool at a fixed age. Five checks: 1 hour, 6 hours, 1 day, 3 days and 7 days.'],
      ['Tokens launched that week', 'The new tokens launched in the same week, counted together. Each token belongs to its week.'],
      ['Survival', 'The share of tokens launched that week still trading at an age.'],
      ['Survival table', 'A table that says, for each age, how many tokens reached it, how many were gone, and the share still trading.'],
      ['Half gone by', 'The first check by which half of a group\'s tokens were gone, written as a span: "within 1 hour", "1 to 6 hours".'],
      ['Followed', 'The tokens {APP} follows: about 1 in 5 new tokens on these five launchpads, chosen by the hour they were launched.'],
      ['Share checked', 'The part of all new tokens on these launchpads that {APP} follows.'],
      ['Based on', 'How many tokens a number is based on, as in "based on 841 tokens".'],
      ['Likely range', 'The span the true share probably lies in, 9 times in 10. Fewer tokens give a wider range.'],
      ['Too few tokens', 'Fewer than 30. {APP} prints no share from so few.'],
      ['Figure', 'One published number, or one numbered chart ("Figure 1").'],
      ['Source', 'The CoinGecko answers a number was made from.'],
      ['Fingerprint', 'A short code made from a file. If one character of the file changes, the code changes.'],
    ]],
    ['Safety checks', [
      ['Safety check', 'One fact read about a token when {APP} starts following it, that bears on whether holders can be harmed.'],
      ['Creator cannot make more of it', 'Yes means no one can create more of the token, so holders are not diluted.'],
      ['Creator cannot freeze holders', 'Yes means no one can stop holders from moving the token.'],
      ['Ten largest holders own under 30%', 'Yes means the ten largest holders, leaving out the pool itself, own under 30% of the token.'],
      ['Not read (safety check)', 'The safety check had no answer. It is not a yes.'],
    ]],
    ['Themes and mood', [
      ['Theme', 'A group of tokens the market treats together: memes, AI agents, DePIN.'],
      ['Theme share', 'A theme\'s part of the value of the six Solana themes {APP} tracks.'],
      ['Point', 'A percentage point: from 15% to 17% is 2 points.'],
      ['Market mood', 'Three context readings: fear and greed, the SOL price, and new pools per day.'],
      ['Fear and greed', 'CoinGecko\'s 0 to 100 reading of market sentiment. Low is fear.'],
    ]],
    ['Editions and proof', [
      ['Edition', 'One week\'s tables, fixed as they stood, with a number.'],
      ['Numbers fixed', 'The edition\'s numbers were fixed on a date and never change.'],
      ['Sealed', 'The edition\'s fingerprint was written to Solana, so anyone can verify it.'],
      ['Memo', 'A short public note on Solana. {APP} writes each edition\'s fingerprint in one.'],
            ['Verify', 'Your browser computes the edition\'s fingerprint and compares it with the one on Solana.'],
    ]],
    ['You and other readers', [
      ['Reader', 'Anyone reading {APP}. No account is needed.'],
      ['Sign in', 'You sign a message, not a transaction. No key, no fee. Your balances are read once and never stored.'],
      ['Not checked', 'A token you hold that {APP} did not follow from launch. It has no place on the curve.'],
      ['Early buy', 'A buy in a token\'s first hour.'],
      ['Group', 'Wallets counted together (the top tenth, the middle, the bottom tenth), so nobody is named.'],
      ['Listed', 'A wallet whose owner chose to print its address and row in public.'],
      ['Fair use', 'A limit on how often one visitor may ask, so the app stays quick for everyone.'],
    ]],
    ['The app itself', [
      ['Live', 'The numbers come from CoinGecko now.'],
      ['Numbers from a date', 'The badge when the numbers were saved on that date and are not updating. Every page shows it.'],
      ['Paused', 'Collecting has stopped for now. Figures are as of the pause, and every page says so.'],
      ['Erratum', 'A note, marked with a dagger, that a source failed, how old the numbers are, and what still works.'],
      ['Share card', 'The image a link to {APP} shows on social sites.'],
    ]],
  ];
  // Old words keep their links: /guide#term-<old slug> opens Words at the new word. Every slug help-copy.js or a page used still lands.
  G.wordAlias = {
    alive: 'still-trading', liquid: 'still-trading', 'still-liquid': 'still-trading', trading: 'still-trading',
    swap: 'traded-that-day', traded: 'traded-that-day',
    floor: 'the-5-000-line', 'not-yet-old-enough': 'too-young', 'not-yet': 'too-young', 'old-enough': 'reached-this-age', unread: 'not-read',
    reading: 'check', cohort: 'tokens-born-that-week', 'life-table': 'survival-table', sample: 'followed', sampled: 'followed', 'sampled-share': 'share-followed',
    n: 'based-on', range: 'likely-range', '90-range': 'likely-range', 'too-few-launches': 'too-few-tokens', launch: 'token', launches: 'token',
    sector: 'theme', 'sector-share': 'theme-share', 'not-in-the-sample': 'not-followed',
    // product review 1: one name per thing
    'half-life': 'half-gone-by', graduation: 'moved-to-an-open-pool', mint: 'token-address', 'proof-on-solana': 'sealed',
    band: 'group', recorded: 'numbers-from-a-date', 'creator-can-still-mint': 'creator-cannot-make-more-of-it', 'creator-can-freeze': 'creator-cannot-freeze-holders',
    'ten-largest-holders': 'ten-largest-holders-own-under-30-', 'could-not-run': 'not-read-safety-check-',
  };
  // Where the data comes from: one attribution line
  G.sourcesLine = 'Each day\'s record is written to Solana.';
  G.attribution = 'Data by CoinGecko API';
  G.wordsName = 'All terms';

  // Keys: shown in each control's tooltip, never printed as a list
  G.keys = [['Left, Right', 'Previous step, next step'], ['Space', 'Play or pause'], ['x', 'Pull the model apart, or put it back'], ['Enter', 'Open the part in focus'], ['Esc', 'Close the card']];

  G.sections = [['The build', '{APP}, put together part by part, on an empty report card'], ['The journey', 'A token on a list, a new token and a narrative, stop by stop'], ['How to use it', 'Each screen and the one thing you do there'], ['The whole', 'Assembled, exploded and plan, with a parts list'], ['The rest', 'One line each: never without you, where the data comes from, all terms']];

  // Words dotted in place on the cards (word as written, Words entry). The full list sits behind the Words link.
  G.dotted = [['warning sign', 'warning-sign'], ['random token', 'random-tokens-for-comparison'], ['report card', 'report-card'], ['written to Solana', 'written-to-solana'], ['launchpad', 'launchpad'], ['pool', 'pool'], ['still trading', 'still-trading'], ['gone', 'gone'], ['$5,000 line', 'the-5-000-line'], ['survival table', 'survival-table'], ['survival', 'survival'], ['followed', 'followed'], ['likely range', 'likely-range'], ['edition', 'edition'], ['fingerprint', 'fingerprint'], ['memo', 'memo'], ['verify', 'verify']];


  return G;
}

const named = (v: any): any => typeof v === 'string' ? v.replaceAll('{APP}', APP) : Array.isArray(v) ? v.map(named) : v && typeof v === 'object' ? Object.fromEntries(Object.entries(v).map(([k, x]) => [k, named(x)])) : v;

export const slug = (w: string) => w.toLowerCase().replace(/[^a-z0-9]+/g, '-');

export const guide: any = named(make());

// the help marks on the parts list and the headings (designer's help-copy.js, "guide-use", "guide-whole", "part", "for-you", "where")
export const guideHelp = {
  'guide-use': { text: 'Each card opens the screen where you do that thing.' },
  'guide-whole': { text: 'The finished model in three views; pick one to load it above.' },
  'guide-part': { text: `One piece of ${APP}, numbered as on the model.` },
  'guide-for-you': { text: 'What the part does for you, in a few words.' },
  'guide-where': { text: 'The screen where you meet this part.' },
};
