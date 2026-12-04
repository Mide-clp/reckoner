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
  based: (old: number, all: number) => `This counts ${n(old)} of the week's ${n(all)} tokens. The rest were not yet a week old when the numbers were fixed.`,
  defSealed: (d: string) => `These numbers were fixed on ${d} and will never change. The edition is <b>sealed</b>: a code made from its file is recorded on Solana, so you can prove that.`,
  defNot: (d: string) => `These numbers were fixed on ${d} and will never change. This edition was not recorded on Solana, so that cannot be proved here.`,
  state: { none: 'Not sealed', wait: 'You have not verified this yet', run: 'Verifying', ok: 'Verified', bad: 'Does not match', sent: 'Being sealed' },
  why: {
    none: 'This edition was not recorded on Solana. You can still download its files below.',
    sent: `${APP} is recording this edition on Solana right now. Come back in a minute to verify it.`,
    wait: (d: string) => `This edition was recorded on Solana on ${d}. Press the button to prove the file has not changed since. It takes a few seconds and needs no account.`,
    run: 'Your browser is comparing the file with the record on Solana.',
    ok: (d: string) => `This file is exactly the one recorded on Solana on ${d}. Nobody has changed it. Your browser did the check and sent nothing to ${APP}.`,
    badFile: `This file is not the one ${APP} fixed, so do not rely on it. Download it again and verify once more. If it still fails, tell whoever runs this site.`,
    badMemo: (d: string) => `This file does not match the record made on Solana on ${d}, so do not rely on it. Download it again and verify once more. If it still fails, tell whoever runs this site.`,
    rpc: 'The file looks right, but your browser could not reach Solana to finish the check. Try again in a minute.',
  },
  verify: 'Verify this edition',
  again: 'Verify again',
  seeFiles: 'See the files',
  briefH: 'That week in brief',
  briefFoot: (t: string) => `These numbers were fixed on ${t} and will not change.`,
  citeH: 'Quote this edition, or verify it yourself',
  cite: (id: number, label: string, frozen: string, sha: string, sig: string | null) =>
    `${APP}, edition No. ${id}, ${label.replace(/^Week/, 'the week')}. Numbers fixed on ${frozen}. Fingerprint (SHA-256) ${sha}.` + (sig ? ` Memo on Solana: ${sig}.` : ' Not sealed on Solana.') + ' Data by CoinGecko API.',
  copy: 'Copy this text',
  hold: 'Verify a file from your computer',
  holdOk: 'Verified.',
  holdOkWhy: (name: string) => `${name} is exactly this edition's file. Your browser checked it and sent nothing anywhere.`,
  holdBad: 'Does not match.',
  holdBadWhy: (name: string) => `${name} is not this edition's file. Download the file again and verify it.`,
  copied: 'Copied',
  howSealed: 'To check without this site, download the file and run the command below. Then open the record on Solana. The two codes should be the same.',
  howNot: 'This edition is not on Solana. You can still download the file and run the command below. The result should equal the fingerprint shown on this page.',
  explorer: 'See the record on Solana Explorer',
  filesH: (id: number) => `The files of edition No. ${id}`,
  filesMeta: (k: number) => `${k} files. No account needed to download.`,
  cols: { file: 'File', rows: 'Rows', bytes: 'Size in bytes', fp: 'Fingerprint' },
  download: 'Download',
  filesFoot: (name: string, sealed: boolean) =>
    (sealed ? `${name} is the file recorded on Solana.` : `${name} is the file the fingerprint above belongs to.`) +
    ' The manifest file lists the fingerprints of the others. A blank under Rows means the file is not a table.',
  all: 'All editions',
  missing: 'There is no edition with this number.',
  allLink: 'See all editions',
  loadError: `${APP} could not load this edition just now. Nothing is lost. Try again in a moment.`,
  title: (id: number) => `Weekly edition No. ${id} · ${APP}`,
};
