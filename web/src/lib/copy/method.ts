// How it works.
// Every sentence matches what the app does (core/internal/collect, detector, reportcard).
import { APP } from './app';
import { n, FLOOR_N } from '../format';

export const method = {
  title: 'How it works',
  tour: `Take the tour of ${APP}`,
  tourLine: 'One drawing, built part by part. Click any part to see where you meet it.',
  head: `Every ${APP} number answers one question: something was listed, launched or named on a date, so what happened next?`,
  sub: 'Each number says how many tokens or coins it comes from, and where the true value probably lies.',
  lists: {
    h: 'Lists',
    q: 'A token hits a list. What was its price a day later?',
    rows: (gone: string) => [
      ['Which lists', `Six lists, checked every 15 minutes: trending on Solana, most searched and newly launched on GeckoTerminal; trending, biggest gainers and biggest losers on CoinGecko, Solana tokens only.`],
      ['The number', `A token counts once per list per day, the first time it shows up. ${APP} checks its price then, and 1 hour, 6 hours and a day later. The main number is the average change after a day.`],
      ['Newly launched', `${APP} checks about 1 in 4 newly launched tokens, picked from each pool's address by a rule anyone can repeat. It knows nothing of the token, so this row is already a random pick.`],
      ['Gone within a day', `${gone[0].toUpperCase()}${gone.slice(1)}. The share is counted over tokens at least a day old, so early losses are not counted ahead of the rest.`],
      ['Empty pools', `Once a check finds a token's pool under $1,000, its price counts as a 100% loss from then on. The price an almost empty pool shows is not one anyone could sell at. A token whose pool was already under $1,000 when it appeared is left out: nobody could buy at that price.`],
      ['Wrong readings', `A pool's price can only rise so far for the money that came into it. A check whose price rose more than ten times that limit is left out, as if it were missing.`],
      ['Compared with', `For each listed token, ${APP} looks for a similar token that was not on any list that day, within the hour. It has half to twice the listed token's money and age, and is checked the same way. Most listed tokens are too new to have one, so the random tokens are set beside the listed tokens that got one.`],
      ['How sure', 'The true average is inside the likely range 19 times in 20. A list with fewer than 30 tokens shows "Too few to say".'],
      ['Written to Solana', `Each night at 00:20 UTC, the day's lists are written to Solana, before anyone knows how their tokens did. Nobody can change them later. Records before 7 December 2026 start with half-life, ${APP}'s earlier name.`],
    ],
    go: 'See what happened on each list',
  },
  pads: {
    h: 'Launchpads',
    q: 'A token is launched. Is it still trading a week later?',
    rows: [
      ['Which tokens', `Every new token on every Solana launchpad ${APP} finds. None is left out, so no token is chosen for how it looks.`],
      ['The number', `${APP} checks each token 1 hour, 6 hours, 1 day, 3 days and 7 days after launch. The main number is how many were still trading a week after launch.`],
      ['Still trading', `The token's pool holds $5,000 or more, enough to buy or sell. Below that it counts as gone from then on.`],
      ['How sure', 'Only tokens old enough for a check count in it. Under 30 tokens, the page says "Too few to say".'],
    ],
    go: 'Compare launchpads',
  },
  narr: {
    h: 'Narratives',
    q: 'A narrative is named. Do its coins beat Bitcoin?',
    rows: [
      ['When one is named', `Once a day, by the same rules every time. A group of coins on CoinGecko is named when it shows at least one sign of beating Bitcoin: its top coin is far ahead on heavy trading, most of its coins are ahead, or its share of the market grows. One sign is emerging; two or three, building. It keeps CoinGecko's name for the group.`],
      ['Left out', `Some groups are never named, because their coins follow something else or they are not a theme: stablecoins and interest-paying dollar tokens (they follow the dollar); tokenized stocks, gold, credit and other real-world assets (they follow a price outside crypto); wrapped or bridged coins (they follow the coin they stand for); groups that are one investor's holdings or a listing label; and any group where half or more of its coins moved less than 5% in 30 days, whatever its name.`],
      ['Its coins', `The coins in the group on the day it was named, each counted equally. Coins added later never count, so they cannot make the record look better.`],
      ['A coin in two narratives', 'It counts in each. CoinGecko puts many coins in more than one group, so two narratives can share coins and move together.'],
      ['Coins that never count', `Stablecoins, fund-like coins (index tokens and tokenized funds, treasuries, stocks and gold) and wrapped, bridged and staked coins are left out of every narrative's coins. So its coins measure the story, not money parked in it. A coin is left out when it is among the largest in CoinGecko's stablecoin groups. So is a wrapped, bridged or staked copy of another coin, such as WETH or staked ETH. Each day's record names every coin left out and why.`],
      ['Warning signs', `3 to 5 signs, set by rule on the day it is named, that would say the move is over. ${APP} checks them every day. On a day two are hit, a building narrative is fading, and an emerging or fading one has ended. An ended narrative stays ended.`],
      ['The record', 'Every named narrative is compared with Bitcoin 7 and 30 days after it was named, the ones that did badly too. Each day\'s narratives are written to Solana that night.'],
    ],
    go: 'See every narrative',
  },
  before: {
    h: `What is rebuilt from CoinGecko's history, and what is ${APP}'s own`,
    lead: `Everything ${APP} shows comes from its own checks since early December 2026, with one exception. A few numbers need a past to compare with, and those are rebuilt from CoinGecko's own price history.`,
    own: [`${APP}'s own:`, 'every list saved since 4 December 2026 and every narrative named since 5 December 2026. New tokens are checked since 2 December 2026, and every launch since 6 December 2026 at 12:00 UTC. Every price checked after that is its own too.'],
    rebuilt: ['Rebuilt from CoinGecko\'s history:', `each coin's moves against Bitcoin over the 7, 30 and 90 days before a check, which tell ${APP} when a group starts beating it. So is the dotted "looking back" line on a narrative's page. That line uses the coins it had on the day it was named, so it flatters the past, and it is never counted.`],
  },
  src: {
    h: 'Where the data comes from',
    lead: "Prices, coins and coin groups come from CoinGecko. Pools, trades and holders come from GeckoTerminal. Solana holds each day's seal.",
    parts: [
      ['Lists', "The six lists from CoinGecko and GeckoTerminal. Then each token's price 1 hour, 6 hours and a day after it appeared, and the same for random new tokens."],
      ['Launchpads', 'New Solana tokens on every launchpad found, and whether each still trades as it ages.'],
      ['Narratives', "CoinGecko's coin groups, each coin's price, market value and volume, and Bitcoin's price."],
      ['A wallet you paste', 'Its last 100 trades and what it holds, read when you ask and kept for 10 minutes, then forgotten.'],
    ] as [string, string][],
  },
  /** What the app holds about a reader. No limits or counts are shown. */
  privacy: {
    h: `What ${APP} holds about a reader`,
    meta: 'reading and verifying need no account',
    cols: { who: 'Who', what: 'What is held', long: 'For how long' },
    rows: [
      ['A reader with no account', 'Nothing. The theme you chose stays in your own browser.', ''],
      ['A wallet you paste', "A random visitor number kept in this browser from your first check, so each browser's daily checks are counted apart. It holds no name or address.", '1 year'],
      ['A wallet you paste', 'Its last 100 trades and what it holds, read when you ask, kept so a second look is quick', '10 minutes'],
      ['A wallet you paste', 'A count of today\'s look-ups, with no address', 'Until the end of the day (UTC)'],
      ['A signed-in wallet', 'That you are signed in', '30 days from signing in'],
      ['A signed-in wallet', 'The launchpads, narratives and wallets you follow, and when you last visited', 'Until you stop following, or delete your data'],
      ['A signed-in wallet', 'The notes you put on share pictures, so the link can show them', 'Until you delete your data'],
      ['A wallet you follow', 'What it bought (token, time, cost), read every 6 hours, never its balances. Only readers who follow it see this.', '45 days, or until nobody follows it'],
    ] as [string, string, string][],
    delOut: 'appears here once you sign in.',
    foot: `${APP} never stores a pasted wallet's trades or balances. No page shows a wallet address except to the person who pasted or followed it.`,
  },
  /** Every launchpad followed: found on CoinGecko's venue list or told apart on Solana. */
  found: {
    h: 'Launchpads found',
    lead: `${APP} reads CoinGecko's list of Solana venues every day and adds each new launchpad by itself. Some launchpads share one venue. ${APP} tells them apart by the account each new pool names on Solana.`,
    meta: (d: string) => `list read ${d}`,
    cols: { pad: 'Launchpad', how: 'How it was found', since: 'Since', tokens: 'Tokens so far' },
    how: (origin: string, venue: string) =>
      origin === 'venue list' ? "CoinGecko's venue list" : origin === 'on chain' ? `On Solana, built on ${venue}` : 'Followed from the start',
    // own: other rows are built on this one, and their tokens are not in its count
    tokens: (k: number, active: boolean, own = false) =>
      !active && k === 0 ? 'None yet. It had no new tokens in the last day.' : k < FLOOR_N ? `${n(k)}, too few to say yet` : own ? `${n(k)} on its own` : n(k),
    none: 'The list appears after the first daily read.',
    foldShow: (k: number) => `${n(k)} more ${k === 1 ? 'launchpad' : 'launchpads'} had no new tokens in the last day. Show ${k === 1 ? 'it' : 'them'}`,
    foldHide: (k: number) => `Hide the ${n(k)} ${k === 1 ? 'launchpad' : 'launchpads'} with no new tokens in the last day`,
  },
};
