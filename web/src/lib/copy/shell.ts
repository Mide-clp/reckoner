// The shell's words: top bar, badge, footer, not-found. PRODUCT-VOICE and product review 1, rows 59 to 63 and 78.
import { APP } from './app';

export const shell = {
  figuresFrom: (d: string) => `Figures from ${d}, not updating`,
  figuresFromHelp: (d: string) => `These figures were saved on ${d} and are not updating.`,
  example: 'Example figures',
  live: 'Live',
  paused: 'Paused',
  pausedLine: 'Collecting is paused.',
  pausedAt: (t: string) => `It was paused at ${t}. The figures below are as last read.`,
  dark: 'Dark theme',
  light: 'Light theme',
  menu: 'Menu',
  close: 'Close',
  asRead: (t: string) => `As read ${t}.`,
  latestEdition: (d: string) => `Latest edition, week of ${d}`,
  notFound: 'There is no page at this address.',
  backHome: 'Go to Launchpads',
  errorLine: `${APP} could not load the numbers just now. Nothing is lost. Try again in a moment.`,
  tryAgain: 'Try again',
  loading: 'Loading the latest numbers',
};
