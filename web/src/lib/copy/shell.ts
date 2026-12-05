// The shell's words: top bar, badge, footer, not-found. PRODUCT-VOICE and product review 1, rows 59 to 63 and 78.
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
  // share cards (HANDOFF redraw 11)
  shareH: 'Share this number',
  shareCopy: 'Copy the share link',
  shareCopied: 'Link copied',
  shareDownload: 'Download the picture',
};
