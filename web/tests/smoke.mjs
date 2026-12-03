// A quick look at every built route at a phone and a desk width: console errors, sideways scroll, the text a reader
// sees, and that moving between screens never reloads the page. BASE=http://127.0.0.1:18802 node tests/smoke.mjs [shots dir]
import { chromium } from '@playwright/test';
const BASE = process.env.BASE ?? 'http://127.0.0.1:18802';
const SHOTS = process.argv[2];
const routes = ['/', '/launchpads', '/launchpad/pump-fun', '/editions', '/editions/4', '/method', '/nope'];
const b = await chromium.launch();
let bad = 0;
for (const [w, h] of [[1440, 900], [390, 844]]) {
  const p = await b.newPage({ viewport: { width: w, height: h } });
  const errs = [];
  p.on('pageerror', (e) => errs.push(String(e)));
  p.on('console', (m) => m.type() === 'error' && !/status of 404/.test(m.text()) && errs.push(m.text())); // a 404 is the not-found page's own answer
  for (const r of routes) {
    await p.goto(BASE + r, { waitUntil: 'networkidle' });
    await p.waitForTimeout(300);
    const over = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    const text = (await p.locator('main').innerText()).replace(/\n+/g, ' | ').slice(0, w > 500 ? 900 : 300);
    console.log(`\n[${w}] ${r} -> ${new URL(p.url()).pathname}${over > 0 ? `  OVERFLOW ${over}px` : ''}\n${text}`);
    if (over > 0) bad++;
    if (SHOTS) await p.screenshot({ path: `${SHOTS}/${r.replace(/\W+/g, '_') || 'root'}-${w}.png`, fullPage: true });
  }
  // navigation keeps the page: a marker on window survives clicks through the nav and a table row
  if (w > 500) {
    await p.goto(BASE + '/', { waitUntil: 'networkidle' });
    await p.evaluate(() => (window.__kept = 1));
    for (const name of ['Launchpads', 'Weekly editions', 'This week']) { await p.getByRole('navigation', { name: 'Pages' }).getByRole('link', { name }).click(); await p.waitForTimeout(400); }
    await p.locator('.pt tbody tr').first().click(); await p.waitForTimeout(400);
    const kept = await p.evaluate(() => window.__kept === 1);
    console.log(`\nno reload across nav and a row click: ${kept} (now ${new URL(p.url()).pathname})`);
    if (!kept) bad++;
  }
  if (errs.length) { console.log('ERRORS', errs); bad++; }
  await p.close();
}
await b.close();
process.exit(bad ? 1 : 0);
