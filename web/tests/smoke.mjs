// A quick look at every built route at a phone width and a desk width. It checks console errors, sideways scroll,
// the text a reader sees, and text contrast (WCAG AA) in both themes. It also checks that moving between screens
// never reloads the page.
// Usage: BASE=http://127.0.0.1:18802 node tests/smoke.mjs [shots dir]
import { chromium } from '@playwright/test';
const BASE = process.env.BASE ?? 'http://127.0.0.1:18802';
const SHOTS = process.argv[2];
const routes = ['/', '/list/trending_pools', '/narratives', '/launchpads', '/launchpad/pump-fun', '/editions', '/editions/4', '/method', '/guide', '/nope'];
const b = await chromium.launch();
let bad = 0;

// Every element with its own visible text: its colour against the first opaque background behind it. Colours go
// through a canvas, so oklch() and color-mix() come out as sRGB. Large text (24 px, or 18.66 px bold) needs 3.
function lowContrast() {
  const cv = document.createElement('canvas'); cv.width = cv.height = 1;
  const cx = cv.getContext('2d', { willReadFrequently: true });
  const rgba = (c) => { cx.clearRect(0, 0, 1, 1); cx.fillStyle = '#000'; cx.fillStyle = c; cx.fillRect(0, 0, 1, 1); const d = cx.getImageData(0, 0, 1, 1).data; return [d[0], d[1], d[2], d[3] / 255]; };
  const lum = ([r, g, b]) => { const f = (v) => { v /= 255; return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }; return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b); };
  const over = (top, under) => top.slice(0, 3).map((v, i) => v * top[3] + under[i] * (1 - top[3]));
  const bgOf = (el) => {
    const layers = [];
    for (let e = el; e; e = e.parentElement) { const c = rgba(getComputedStyle(e).backgroundColor); if (c[3] > 0) { layers.push(c); if (c[3] >= 1) break; } }
    let base = rgba(getComputedStyle(document.body).backgroundColor); if (base[3] < 1) base = [255, 255, 255, 1];
    return layers.reverse().reduce((u, c) => over(c, u), base.slice(0, 3));
  };
  const out = [];
  for (const el of document.querySelectorAll('body *')) {
    if (!/\S/.test([...el.childNodes].filter((n) => n.nodeType === 3).map((n) => n.textContent).join(''))) continue;
    if (el.closest('svg, .sr-only, [aria-hidden="true"], option, select')) continue;
    const st = getComputedStyle(el), r = el.getBoundingClientRect();
    if (st.visibility !== 'visible' || r.width < 2 || r.height < 2 || el.closest('[hidden]')) continue;
    let op = 1; for (let e = el; e; e = e.parentElement) op *= +getComputedStyle(e).opacity;
    if (op < 0.1) continue;
    const bg = bgOf(el), fg = over([...rgba(st.color).slice(0, 3), rgba(st.color)[3] * op], bg);
    const [a, c] = [lum(fg), lum(bg)], ratio = (Math.max(a, c) + 0.05) / (Math.min(a, c) + 0.05);
    const size = parseFloat(st.fontSize), large = size >= 24 || (size >= 18.66 && +st.fontWeight >= 700);
    if (ratio < (large ? 3 : 4.5)) out.push(`${ratio.toFixed(2)} ${el.tagName.toLowerCase()}.${[...el.classList].join('.')} "${el.textContent.trim().slice(0, 40)}"`);
  }
  return [...new Set(out)];
}

for (const theme of ['paper', 'night'])
for (const [w, h] of [[1440, 900], [390, 844]]) {
  const p = await b.newPage({ viewport: { width: w, height: h } });
  await p.addInitScript((t) => localStorage.setItem('halflife.theme', t), theme);
  const errs = [];
  p.on('pageerror', (e) => errs.push(String(e)));
  p.on('console', (m) => m.type() === 'error' && !/status of 404/.test(m.text()) && errs.push(m.text())); // a 404 is the not-found page's own answer
  for (const r of routes) {
    await p.goto(BASE + r, { waitUntil: 'networkidle' });
    await p.waitForTimeout(300);
    const over = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth);
    const text = (await p.locator('main').innerText()).replace(/\n+/g, ' | ').slice(0, w > 500 ? 900 : 300);
    const low = await p.evaluate(lowContrast);
    if (low.length) { bad++; console.log(`\n[${theme} ${w}] ${r} LOW CONTRAST\n  ${low.join('\n  ')}`); }
    if (theme === 'night') continue;
    console.log(`\n[${w}] ${r} -> ${new URL(p.url()).pathname}${over > 0 ? `  OVERFLOW ${over}px` : ''}\n${text}`);
    if (over > 0) bad++;
    if (SHOTS) await p.screenshot({ path: `${SHOTS}/${r.replace(/\W+/g, '_') || 'root'}-${w}-${theme}.png`, fullPage: true });
  }
  // navigation keeps the page: a marker on window survives clicks through the nav and a table row
  if (w > 500 && theme === 'paper') {
    await p.goto(BASE + '/', { waitUntil: 'networkidle' });
    await p.evaluate(() => (window.__kept = 1));
    for (const name of ['Editions', 'Launchpads']) { await p.getByRole('navigation', { name: 'Pages' }).getByRole('link', { name }).click(); await p.waitForTimeout(400); }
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
