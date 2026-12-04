// Words for Weekly editions and One edition. From the prototype (editions.js, edition.js) with product review 1's
// wording table applied: one verb for proof, verify (rows 31 to 36); frozen and sealed defined where they first meet
// (finding 8); the base under the headline (row 7); one form per table cell (rows 9 and 10).
import { n } from '#lib/format';
import { APP } from './app';

const WORD = ['None', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine', 'Ten', 'Eleven', 'Twelve'];
const word = (k: number) => WORD[k] ?? String(k);
const lower = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);

export const editions = {
  promise: 'Weekly editions',
  /** "In the week of 30 Nov 2026, only 1 in 40 new tokens was still trading a week after launch." week: "Week of …" */
  verdict: (week: string, o: string | null, pct: string) =>
    o ? `In the ${lower(week)}, only ${o} new tokens was still trading a week after launch.` : `In the ${lower(week)}, ${pct} of new tokens were still trading a week after launch.`,
  verdictFew: (week: string) => `In the ${lower(week)}, too few tokens reached a week old to give a number.`,
  def: `An edition is one week's final numbers. ${APP} fixes them once every token from that week is a week old. After that they never change. Each edition is also <b>sealed</b>: recorded on Solana, so you can prove nobody edited it later.`,
  sealedCount: (sealed: number, all: number) => (sealed === all ? (all === 1 ? 'It is sealed.' : `All ${word(all).toLowerCase()} are sealed.`) : sealed === 0 ? (all === 1 ? 'It is not sealed yet.' : `None of the ${word(all).toLowerCase()} is sealed yet.`) : `${word(sealed)} of the ${word(all).toLowerCase()} are sealed.`),
  open: 'Open the latest edition',
  latest: 'the latest edition',
  sealed: 'Sealed',
  notSealed: 'Not sealed',
  born: 'Tokens launched',
  frozen: 'Numbers fixed on',
  still: 'Still trading a week after launch',
  cfootSealed: (d: string) => `This pattern is unique to this edition's file. Its code was recorded on Solana on ${d}.`,
  cfootNot: "This pattern is unique to this edition's file. The edition was not recorded on Solana.",
  verifyIt: 'Verify it yourself',
  seeIt: 'See its files',
  listH: 'Every weekly edition',
  cols: { no: 'No.', born: 'Tokens launched', still: 'Still trading a week after launch', frozen: 'Numbers fixed on', sealed: 'Sealed on Solana' },
  none: 'none',
  empty: (when: string) => `There is no weekly edition yet. The first one comes out on ${when}, at 00:30 UTC.`,
  emptyMore: "Until then, Launchpads has this week's numbers so far.",
  seeWeek: 'See this week so far',
  basedOn: (k: number) => `from ${n(k)} tokens at least a week old`,
  tooFew: 'Too few to say',
};

export const edition = {
  promise: (id: number) => `Weekly edition No. ${id}`,
  based: (old: number, all: number) => `Based on the ${n(old)} of its ${n(all)} tokens that were a week old when it was frozen.`,
  defSealed: (d: string) => `<b>Frozen</b>: the figures were fixed on ${d} and never change. <b>Sealed</b>: their fingerprint was written to Solana, so anyone can verify that.`,
  defNot: (d: string) => `<b>Frozen</b>: the figures were fixed on ${d} and never change. This week was not sealed on Solana, so there is nothing to verify it against.`,
  state: { none: 'Not sealed', wait: 'Not verified yet', run: 'Verifying', ok: 'Verified', bad: 'Does not match', sent: 'Being sealed' },
  why: {
    none: 'No record of this week was written to Solana. Its files are still here to download.',
    sent: 'Its fingerprint was sent to Solana and is waiting to be confirmed. Come back in a minute to verify it.',
    wait: (d: string) => `Sealed on Solana on ${d}. Your browser can verify it in a few seconds, with no account.`,
    run: 'Your browser is working out the file\'s fingerprint and reading the record on Solana.',
    ok: (d: string) => `The fingerprint of the file and the one on Solana are the same. Sealed on ${d}. Verified in this browser; nothing was sent anywhere.`,
    badFile: 'The file read here is not the one that was frozen. Download the file again and verify it, or tell the person who runs this copy of Half-Life.',
    badMemo: (d: string) => `The record on Solana does not hold this file's fingerprint (sealed ${d}). Download the file again and verify it, or tell the person who runs this copy of Half-Life.`,
    rpc: 'The file matches its fingerprint, but Solana could not be reached just now to read the record. Try again in a minute.',
  },
  verify: 'Verify this edition',
  again: 'Verify again',
  seeFiles: 'See the files',
  briefH: 'That week in brief',
  briefFoot: (t: string) => `Frozen ${t}. The figures above are as they stood then, and will not change.`,
  citeH: 'Cite it, or verify it without Half-Life',
  cite: (id: number, label: string, frozen: string, sha: string, sig: string | null) =>
    `Half-Life, edition No. ${id}, ${label.replace(/^Week/, 'the week')}. Frozen ${frozen}. Fingerprint (SHA-256) ${sha}.` + (sig ? ` Memo on Solana: ${sig}.` : ' Not sealed on Solana.') + ' Data by CoinGecko API.',
  copy: 'Copy citation',
  hold: 'Verify a file you hold',
  holdOk: 'Verified.',
  holdOkWhy: (name: string) => `The fingerprint of ${name}, worked out in this browser, is this edition's. Nothing was sent anywhere.`,
  holdBad: 'Does not match.',
  holdBadWhy: (name: string) => `${name} is not this edition's file. Download the file again and verify it.`,
  copied: 'Copied',
  howSealed: 'To verify it with no help from this site, download the file, work out its SHA-256 and read the memo of the transaction in any Solana explorer.',
  howNot: 'This edition is not sealed. You can still download the file and work out its SHA-256; it should equal the fingerprint printed here.',
  explorer: 'The transaction in an explorer',
  filesH: (id: number) => `The files of edition No. ${id}`,
  filesMeta: (k: number) => `${k} files · downloading needs no account`,
  cols: { file: 'File', rows: 'Rows', bytes: 'Bytes', fp: 'Fingerprint' },
  download: 'Download',
  filesFoot: (name: string, sealed: boolean) => `${name} is the file whose fingerprint is ${sealed ? 'in the memo' : 'printed above'}. The manifest lists the fingerprints of the others. A blank row count means the file is not a table.`,
  all: 'All editions',
  title: (id: number) => `Weekly edition No. ${id} · Half-Life`,
};
