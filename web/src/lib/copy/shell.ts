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
  latestEdition: (d: string) => `Latest edition, week of ${d}`,
  notFound: 'There is no page at this address.',
  backHome: 'Go to Lists', // the deck's 'Go to Launchpads', with the home page now Lists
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
