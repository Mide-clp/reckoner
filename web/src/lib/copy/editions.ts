// Words for Daily editions and One edition: one verb for proof, verify; sealed defined where it is first met; every
// number with what it counts; a gap in the day said in plain words.
import { n, chgSay, longDate, pct } from '#lib/format';
import { APP } from './app';

const WORD = ['None', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine', 'Ten', 'Eleven', 'Twelve'];
const word = (k: number) => WORD[k] ?? n(k);
// a day-later range wider than this (5 is 500 points) is too spread for its average
const WIDE = 5;
const AGE: Record<string, string> = { '1h': 'an hour', '6h': '6 hours', '24h': 'a day', '3d': '3 days', '7d': '7 days', '30d': '30 days' };

export const editions = {
  promise: 'Daily editions',
  /** The day's results first: "Tokens on the trending list were down 50% a day later. 2.1% of new tokens still traded a day after launch." */
  results: (trending: number | null, trading: number | null, none: boolean) =>
    [trending != null ? `Tokens on the trending list were ${chgSay(trending)} a day later.` : '',
     trading != null ? (none ? 'No new token still traded a day after launch.' : `${pct(trading)} of new tokens still traded a day after launch.`) : ''].filter(Boolean).join(' '),
  listedCard: 'Tokens listed',
  namedCard: 'Narratives named',
  /** "The edition for 5 December 2026: 4,443 tokens launched, 1,419 tokens listed, 9 narratives named." */
  verdict: (day: string, launches: number | null, listed: number | null, named: number | null) =>
    launches == null ? `The edition for ${longDate(day)}.`
      : `The edition for ${longDate(day)}: ${n(launches)} tokens launched, ${n(listed ?? 0)} listed, ${named ? n(named) : 'no'} ${named === 1 ? 'narrative' : 'narratives'} named.`,
  def: `An edition is one day's record. Each night at 00:20 UTC ${APP} writes down the day that just ended, and it never changes after that. Each edition is also <b>sealed</b>: a code made from its file is recorded on Solana, so you can prove nobody edited it later.`,
  sealedCount: (sealed: number, all: number) => (sealed === all ? (all === 1 ? 'It is sealed.' : `All ${word(all).toLowerCase()} are sealed.`) : sealed === 0 ? (all === 1 ? 'It is not sealed yet.' : `None of the ${word(all).toLowerCase()} is sealed yet.`) : `${word(sealed)} of the ${word(all).toLowerCase()} are sealed.`),
  open: 'Open the latest edition',
  latest: 'the latest edition',
  sealed: 'Sealed',
  notSealed: 'Not sealed',
  day: 'The day',
  written: 'Written at',
  launched: 'Tokens launched',
  cfootSealed: (d: string) => `This pattern is unique to this edition's file. Its code was recorded on Solana on ${d}.`,
  cfootNot: "This pattern is unique to this edition's file. The edition is not recorded on Solana yet.",
  verifyIt: 'Verify it yourself',
  seeIt: 'See its files',
  listH: 'Every daily edition',
  cols: { day: 'Day', trending: 'Trending list, a day later', trading: 'New tokens still trading after a day', launched: 'Tokens launched', named: 'Narratives named', also: 'Also in it', sealed: 'Seal' },
  seven: '7-day numbers',
  sealedGap: 'Sealed, with a gap stated',
  notYet: 'Not on Solana yet',
  firstResults: 'First results in the next edition',
  tooFew: 'Too few to say',
  foot: 'An edition holds the numbers that came due on its day, and the day\'s own launches and listings so far. A day-later number is of tokens from the day before.',
  noGaps: 'Nothing missing',
  gaps: (k: number) => (k === 1 ? 'Part of the day' : `${word(k)} parts of the day`),
  empty: 'First edition tonight, at 00:20 UTC.',
  emptyMore: 'Until then, Lists, Launchpads and Narratives have the numbers so far.',
  seeLists: 'See the lists so far',
};

export const edition = {
  promise: (day: string) => `Daily edition, ${longDate(day)}`,
  verdict: (launches: number, whole: boolean) => (whole ? `${n(launches)} tokens launched on Solana launchpads that day.` : `${n(launches)} tokens launched that day were checked.`),
  defSealed: (d: string, madeOn = '') => (madeOn ? `This is the day as ${APP} recorded it from what was saved that day, put together on ${madeOn}.` : `This is the day as ${APP} recorded it by 00:20 UTC the next morning.`) + ` It will never change. The edition is <b>sealed</b>: a code made from its file was recorded on Solana on ${d}, so you can prove that.`,
  defNot: `This is the day as ${APP} recorded it by 00:20 UTC the next morning. It will never change. This edition is not recorded on Solana yet, so that cannot be proved here.`,
  gapsH: 'Not recorded that day',
  gapsFoot: 'A gap is never filled in afterwards. What was not recorded is left out.',
  state: { none: 'Not sealed', wait: 'You have not verified this yet', run: 'Verifying', ok: 'Verified', bad: 'Does not match', sent: 'Being sealed', down: 'Could not check just now' },
  why: {
    none: 'This edition is not recorded on Solana yet. You can still download its files below.',
    sent: `${APP} is recording this edition on Solana right now. Come back in a minute to verify it.`,
    wait: (d: string) => `This edition was recorded on Solana on ${d}. Press the button to prove the file has not changed since. It takes a few seconds and needs no account.`,
    run: 'Your browser is comparing the file with the record on Solana.',
    okDirect: `Checked. Your browser read this day's record on Solana itself, and nothing was sent to ${APP}.`,
    okThrough: `Checked. Solana's public servers didn't answer, so ${APP} read the record for your browser. To check without ${APP}, try again in a minute.`,
    // beside a mismatch found on the record the app read
    through: `Solana's public servers didn't answer, so ${APP} read the record for your browser.`,
    badFile: `This file is not the one ${APP} wrote, so do not rely on it. Download it again and verify once more.`,
    badMemo: (d: string) => `This file does not match the record made on Solana on ${d}, so do not rely on it. Download it again and verify once more.`,
    rpc: "Solana couldn't be reached just now. Nothing is wrong with this day's record; try again.",
  },
  verify: 'Verify this edition',
  again: 'Verify again',
  tryAgain: 'Try again',
  seeFiles: 'See the files',
  three: {
    lists: 'Lists',
    pads: 'Launchpads',
    narr: 'Narratives',
    listed: (k: number) => (k === 0 ? 'No token was listed that day.' : `${n(k)} tokens were listed for the first time that day.`),
    /** "Trending on Solana: down 29% an hour later, down 40% after 6 hours (701 tokens)" */
    row: (name: string, h1: number | null, h6: number | null, k: number) =>
      `${name}: ` + (h1 == null ? 'too few to say' : `${chgSay(h1)} an hour later` + (h6 == null ? '' : `, ${chgSay(h6)} after 6 hours`)) + ` (${n(k)} ${k === 1 ? 'token' : 'tokens'})`,
    beforeH: (day: string) => `Listed the day before, ${longDate(day)}`,
    before: (name: string, v: number | null, lo: number | null, hi: number | null, gone: number, of: number, middle: number | null = null, wide = false) =>
      `${name}: ` + (v == null ? 'too few to say'
        // a range over 500 points wide: the middle token says it, as on Lists
        : middle != null && (wide || (lo != null && hi != null && hi - lo > WIDE)) ? `the middle token ${chgSay(middle)} a day later (a few tokens' jumps swamp the average)`
        : lo != null && hi != null && hi - lo > WIDE ? `too spread to read a day later (a few tokens' jumps swamp the average)`
        : `${chgSay(v)} a day later` + (lo != null && hi != null ? ` (likely between ${chgSay(lo)} and ${chgSay(hi)})` : '')) + (of > 0 ? `; ${n(gone)} of ${n(of)} gone within a day` : ''),
    /** how the day-later figure is made, for editions that record it: the typical move and how many went up */
    moves: (typical: number, up: number, trading: number, stale: number, vanish: boolean) =>
      ` Of ${vanish ? 'those still trading' : 'these'}, the typical move was ${pct(typical)}, up or down, and ${pct(up / trading)} went up.` +
      (stale > 0 ? ` ${n(stale)} did not trade and ${stale === 1 ? 'is' : 'are'} left out.` : ''),
    listsGo: 'See every list',
    /** "Launched 4 December: 141 of 4,823 still trading after a day." */
    trading: (launched: string, age: string, alive: number, of: number, same: boolean) =>
      `${same ? 'Launched that day' : `Launched ${longDate(launched)}`}: ` + (of === 0 ? `not checked yet at ${AGE[age] ?? age}.` : `${alive === 0 ? 'none' : n(alive)} of ${n(of)} still trading after ${AGE[age] ?? age}.`),
    padsEvery: 'Every launch of the day was checked.',
    padsPart: 'Not every launch of the day was checked. The counts are of the launches that were.',
    padRow: (name: string, k: number) => `${name}: ${n(k)}`,
    others: 'Others',
    padsGo: 'Compare launchpads',
    named: (names: string[]) => (names.length === 0 ? `${APP} named no narrative that day.` : names.length === 1 ? `${APP} named one narrative that day: ${names[0]}.` : `${APP} named ${n(names.length)} narratives that day.`),
    notChecked: 'The narratives were not checked that day.',
    call: (name: string, stage: string, signs: number) => `${name}: ${stage}` + (signs === 0 ? '' : signs === 1 ? ', one warning sign hit' : `, ${n(signs)} warning signs hit`),
    quiet: (k: number) => (k === 0 ? '' : k === 1 ? 'One named narrative, with no warning sign hit.' : `${n(k)} named narratives had no warning sign hit.`),
    narrGo: 'See every named narrative',
    seal: 'One file holds all three parts, and one code made from it is the seal. If any number in any part changed, the code would stop matching.',
  },
  shareH: 'Share this edition',
  citeH: 'Quote this edition, or verify it yourself',
  cite: (day: string, written: string, sha: string, sig: string | null) =>
    `${APP}, daily edition for ${longDate(day)}. Written at ${written}. Fingerprint (SHA-256) ${sha}.` + (sig ? ` Memo on Solana: ${sig}.` : ' Not sealed on Solana.') + ' Data provided by CoinGecko. On-chain data provided by GeckoTerminal.',
  copy: 'Copy this text',
  hold: 'Verify a file from your computer',
  holdOk: 'Verified.',
  holdOkWhy: (name: string) => `${name} is exactly this edition's file. Your browser checked it and sent nothing anywhere.`,
  holdBad: 'Does not match.',
  holdBadWhy: (name: string) => `${name} is not this edition's file. Download the file again and verify it.`,
  copied: 'Copied',
  howSealed: 'To check without this site, download the file and run the command below. Then open the record on Solana. The two codes should be the same.',
  howNot: 'This edition is not on Solana yet. You can still download the file and run the command below. The result should equal the fingerprint shown on this page.',
  explorer: 'See the record on Solana Explorer',
  filesH: (day: string) => `The files of ${longDate(day)}`,
  filesMeta: (k: number) => `${k} ${k === 1 ? 'file' : 'files'}. No account needed to download.`,
  cols: { file: 'File', what: 'What it holds', bytes: 'Size in bytes', fp: 'Fingerprint' },
  what: { edition: 'The edition: the day in numbers', lists: 'Every list as saved, each time it was read', narratives: "The day's narrative check" } as Record<string, string>,
  download: 'Download',
  filesFoot: (name: string, sealed: boolean) =>
    (sealed ? `${name} is the file recorded on Solana.` : `${name} is the file the fingerprint above belongs to.`) + ' It holds the fingerprints of the others.',
  all: 'All editions',
  allLink: 'See all editions',
  older: 'The day before',
  newer: 'The day after',
  missing: "This edition's file is not available right now. Try again later.",
  loadError: `${APP} could not load this edition just now. Nothing is lost. Try again in a moment.`,
  title: (day: string) => `Edition for ${longDate(day)} · ${APP}`,
};
