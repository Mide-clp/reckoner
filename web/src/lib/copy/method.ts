// How it works (PLAN-v3 redraw 12; HANDOFF 5 Dec 00:21, 02:11 and 02:42; coordinator, 5 Dec: the coin rule).
// Every sentence matches what the app does today (core/internal/collect, detector, reportcard).
import { APP } from './app';

export const method = {
  title: 'How it works',
  head: `Every ${APP} number answers one question: something was listed, launched or named on a date, so what happened next?`,
  sub: 'Each number says how many tokens or coins it comes from, and where the true value probably lies.',
  lists: {
    h: 'Lists',
    q: 'A token hits a list. What was its price a day later?',
    rows: (gone: string) => [
      ['Which lists', `Six lists, checked every 15 minutes: trending on Solana, most searched and newly launched on GeckoTerminal; trending, biggest gainers and biggest losers on CoinGecko, Solana tokens only.`],
      ['The number', `A token counts once per list per day, the first time it shows up. ${APP} checks its price then, and 1 hour, 6 hours and a day later. The main number is the average change after a day.`],
      ['Newly launched', `${APP} checks about 1 in 4 newly launched tokens, picked from each pool's address by a rule anyone can repeat. It knows nothing of the token, so this row is already a random pick.`],
      ['Gone within a day', `${gone[0].toUpperCase()}${gone.slice(1)}.`],
      ['Empty pools', `Once a check finds a token's pool under $1,000, its price counts as a 100% loss from then on. The price an almost empty pool shows is not one anyone could sell at.`],
      ['Wrong readings', `A pool's price can only rise so far for the money that came into it. A check whose price rose more than ten times that limit is left out, as if it were missing.`],
      ['Compared with', `For each listed token, ${APP} picks a similar token that was not on any list that day, within the hour. It has half to twice the listed token's money and age, and is checked the same way.`],
      ['How sure', 'The true average is inside the likely range 19 times in 20. A list with fewer than 30 tokens shows "Too few to say".'],
      ['Written to Solana', `Each night at 00:05 UTC, the day's lists are written to Solana, before anyone knows how their tokens did. Nobody can change them later.`],
    ],
    go: 'See what happened on each list',
  },
  pads: {
    h: 'Launchpads',
    q: 'A token is launched. Is it still trading a week later?',
    rows: [
      ['Which tokens', `Up to 100 new tokens an hour on each launchpad, picked by the hour they launched, so no token is picked for how it looks.`],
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
      ['When one is named', `Once a day, by fixed rules and no AI. A group of coins on CoinGecko is named when it shows at least one sign of beating Bitcoin: its top coin is far ahead on heavy trading, most of its coins are ahead, or its share of the market grows. One sign is emerging; two or three, building. It keeps CoinGecko's name for the group.`],
      ['Left out', `Some groups are never named, because their coins follow something else or they are not a theme: stablecoins and interest-paying dollar tokens (they follow the dollar); tokenized stocks, gold, credit and other real-world assets (they follow a price outside crypto); wrapped or bridged coins (they follow the coin they stand for); groups that are one investor's holdings or a listing label; and any group where half or more of its coins moved less than 5% in 30 days, whatever its name.`],
      ['Its coins', `The coins in the group on the day it was named, each counted equally. Coins added later never count, so they cannot make the record look better.`],
      ['Coins that never count', `Stablecoins and wrapped, bridged and staked coins are left out of every narrative's coins, so its coins measure the story, not cash parked in it. A coin is left out when it is among the largest in CoinGecko's stablecoin groups. So is a wrapped, bridged or staked copy of another coin, such as WETH or staked ETH. Each day's record names every coin left out and why.`],
      ['Warning signs', `3 to 5 signs, set by rule on the day it is named, that would say the move is over. ${APP} checks them every day. On a day two are hit, a building narrative is fading, and an emerging or fading one has ended. An ended narrative stays ended.`],
      ['The record', 'Every named narrative is judged against Bitcoin 7 and 30 days after it was named, the ones that did badly too. Each day\'s narratives are written to Solana that night.'],
    ],
    go: 'See every narrative',
  },
  before: {
    h: `What is rebuilt from CoinGecko's history, and what is ${APP}'s own`,
    lead: `Everything ${APP} shows comes from its own checks since early December 2026, with one exception. A few numbers need a past to compare with, and those are rebuilt from CoinGecko's own price history.`,
    own: [`${APP}'s own:`, 'every list saved since 4 December 2026, every new token checked since 3 December 2026 and every narrative named since 5 December 2026. Every price checked after that is its own too.'],
    rebuilt: ['Rebuilt from CoinGecko\'s history:', `each coin's moves against Bitcoin over the 7, 30 and 90 days before a check, which tell ${APP} when a group starts beating it. So is the dotted "looking back" line on a narrative's page. That line uses the coins it had on the day it was named, so it flatters the past, and it is never counted.`],
  },
  src: {
    h: 'Where the data comes from',
    lead: `Data by CoinGecko API. Solana holds the nightly lists and each edition's seal. These are the CoinGecko addresses each part of ${APP} asks:`,
    parts: [
      ['Lists', ['/onchain/networks/solana/trending_pools', '/onchain/pools/trending_search', '/search/trending', '/coins/top_gainers_losers', '/onchain/networks/solana/new_pools', '/onchain/networks/solana/pools/multi', '/coins/list']],
      ['Launchpads', ['/onchain/networks/solana/dexes', '/onchain/pools/megafilter', '/onchain/networks/solana/pools/multi', '/onchain/networks/solana/pools/{pool}/liquidity_events', '/onchain/networks/solana/tokens/{token}/info', '/coins/solana/market_chart']],
      ['Your wallet', ['/onchain/networks/solana/wallets/{wallet}/trades', '/onchain/wallets/{wallet}/balances']],
      ['Narratives', ['/coins/categories', '/global', '/global/market_cap_chart', '/coins/markets?category=', '/coins/{id}/market_chart', '/onchain/categories', '/onchain/categories/{id}/pools']],
      ['Every part', ['/global/fear_and_greed_chart', '/key']],
    ] as [string, string[]][],
  },
  /** The call meter (redraw 12), from GET /api/meter. Each part's calls are shown against the day's whole allowance. */
  meter: {
    h: (day: string) => `CoinGecko calls on ${day}`,
    lead: (cap: string, at: string, used: string) => `${APP} may ask CoinGecko ${cap} times a day. By ${at} UTC it had asked ${used} times.`,
    reserve: (k: string) => `The last ${k} calls of the day are kept for the lists, the narratives and pasted wallets, so the launchpad checks cannot use them up.`,
    cols: { what: 'What the calls are for', calls: 'Calls so far', share: "Share of the day's allowance" },
    parts: {
      lists: 'Lists: checking the six lists',
      later: 'Lists: prices 1 hour, 6 hours and a day later, and the random tokens',
      launchpads: 'Launchpads: new tokens and their checks',
      narratives: 'Narratives: coin groups and their coins',
      wallets: 'Wallets pasted by visitors',
      other: 'Other: checks of the connection',
    } as Record<string, string>,
    total: `All of ${APP}`,
    foot: `${APP} counts each call before it makes it.`,
    help: {
      calls: 'Calls made since 00:00 UTC today, counted before each one was sent.',
      share: `Each part's calls against everything ${APP} may ask in a day. The count starts again at 00:00 UTC.`,
    },
  },
};
