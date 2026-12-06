// The shell's words: top bar, badge, footer, not-found.
import { APP } from './app';

export const shell = {
  updated: (t: string) => `Updated ${t}`,
  lateH: (hm: string) => `Not updated since ${hm} UTC.`,
  lateLine: `The numbers below are from then. ${APP} tries again every few minutes.`,
  paused: 'Paused',
  pausedLine: 'Updates are paused for now.',
  pausedAt: (t: string) => `The numbers below are from ${t}.`,
  dark: 'Dark theme',
  light: 'Light theme',
  menu: 'Menu',
  close: 'Close',
  asRead: (t: string) => `Last updated ${t}.`,
  latestEdition: (d: string) => `Latest edition, ${d}`,
  // no page here: an unknown address, or a list, narrative, launchpad, edition or wallet that was not found
  nf: {
    label: 'Not found',
    title: 'No page here',
    head: 'No page here.',
    sub: 'The address may be mistyped, or the page may have moved.',
    features: [
      ['/', 'Lists', 'What happened to tokens after they hit a trending list'],
      ['/launchpads', 'Launchpads', 'How long new tokens last on each launchpad'],
      ['/narratives', 'Narratives', 'Which kinds of coins are beating Bitcoin, and when it stops'],
    ],
    what: {
      list: [`${APP} has no list at this address.`, 'It follows six lists.', '/', 'See the six lists'],
      narrative: [`${APP} has not named a narrative at this address.`, 'A narrative gets a page on the day it is named.', '/narratives', 'See every named narrative'],
      launchpad: [`${APP} follows no launchpad at this address.`, `A launchpad gets a page once ${APP} finds it on Solana.`, '/launchpads', 'See every launchpad'],
      edition: ['There is no edition for this day.', 'An edition comes out each night at 00:20 UTC.', '/editions', 'See every edition'],
      wallet: ['This is not a Solana wallet address.', 'An address is 32 to 44 letters and digits. Check that all of it was pasted.', '/#wp-h', 'Paste it again'],
    } as Record<string, [string, string, string, string]>,
  },
  errorLine: `${APP} could not load the numbers just now. Nothing is lost. Try again in a moment.`,
  tryAgain: 'Try again',
  loading: 'Loading the latest numbers',
  // share cards
  shareH: 'Share this number',
  shareCopy: 'Copy the share link',
  shareCopied: 'Link copied',
  shareDownload: 'Download the picture',

};

/** Sign-in: the top-bar button, its slip, and the signed-in lines on the wallet page. */
export const signin = {
  button: 'Sign in',
  yours: 'Your wallet',
  admin: 'Admin',
  yoursTitle: (short: string) => `Your wallet. Signed in as ${short}`,
  kicker: 'Sign in',
  close: 'Close',
  steps: ['Choose a wallet', 'Read the message', 'Sign it'],
  title: 'Sign in with a Solana wallet',
  adds: [
    ['Your wallet without pasting it:', 'which of your buys were on a list that day, and which narratives your coins are in.'],
    ['Nothing else changes.', 'Every page reads the same with or without signing in.'],
  ],
  found: 'found in this browser',
  choose: 'Choose ›',
  never: 'You sign a message, not a transaction. No key, no fee. Reading and verifying never need a sign-in.',
  notNow: 'Not now',
  noneH: 'No wallet was found in this browser',
  none: [`Reading needs no wallet. Everything on ${APP} is open without one.`, 'To sign in, open this page in a browser that has a Solana wallet.'],
  keepReading: 'Keep reading',
  connecting: 'Waiting for your wallet to connect.',
  messageH: 'This is the message your wallet will sign',
  expiredH: 'That message expired. Here is a fresh one.',
  single: 'Single use.',
  expiresIn: 'Expires in',
  signIt: 'Sign in the wallet',
  signing: 'Sign the message in your wallet.',
  cancel: 'Cancel',
  refusedH: 'Nothing was signed',
  refused: 'The wallet refused the message.',
  refusedLine: 'Nothing changed and nothing was stored.',
  failedH: 'The sign-in did not work',
  limitH: 'Please wait a moment',
  limit: `Not just now. Try signing in again in a minute. Everything on ${APP} can be read without signing in.`,
  tryAgain: 'Try again',
  // the wallet page, for the signed-in wallet only
  signedAs: 'You are signed in with this wallet.',
  signOut: 'Sign out',
  del: 'Delete my data',
  delH: 'Delete my data',
  delBody: `This cannot be undone. You will be signed out everywhere. Your results stay on the pages, because ${APP} never stored them.`,
  delDo: 'Delete my data',
  delDone: 'Your data is deleted and you are signed out.',
};

/** The admin page: shown only to a signed-in admin wallet. */
export const admin = {
  title: 'Admin',
  lead: 'Only admin wallets see this page.',
  running: 'Updates are running.',
  paused: (t: string) => `Updates are paused${t ? ` since ${t}` : ''}.`,
  pause: 'Pause updates',
  resume: 'Resume updates',
  calls: (k: string, of: string) => `${k} of ${of} CoinGecko calls used today (UTC).`,
  publisher: (sol: string) => `The publisher holds ${sol} SOL for memos.`,
  noPublisher: 'The publisher key is not loaded.',
  keys: { h: 'Keys', coingecko: 'CoinGecko key', rpc: 'Own Solana RPC', publisher: 'Publisher key', yes: 'In place', no: 'Missing' },
  loopsH: 'What runs by itself',
  cols: { job: 'Part', when: 'When', state: 'State', last: 'Last finished', calls: 'Calls today', error: 'Last error' },
  failed: 'The change was not saved. Try again.',
  loading: 'Loading',
};
