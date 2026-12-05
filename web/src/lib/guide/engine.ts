// @ts-nocheck
/* The Guide's drawing engine (A tour of the app): the designer's guide.js (HANDOFF 5 Dec 05:18) ported to a module. The model is
   drawn as isometric SVG, built part by part, then three journeys travel through it. Words come from #lib/copy/guide; the live
   figures and the report card's rows are handed in by the page. mountGuide() returns a function that takes everything down again.
   Params: ?step=0..31  ?view=assembled|exploded|plan  ?detail=<part>  ?zoom=0|1|2  ?layers=1 */
import { slug } from '#lib/copy/guide';

const GLYPH = {
  layers: '<svg viewBox="0 0 16 16"><path d="M8 2 2 5l6 3 6-3zM2 8l6 3 6-3M2 11l6 3 6-3"/></svg>',
  plus: '<svg viewBox="0 0 16 16"><path d="M8 3v10M3 8h10"/></svg>', minus: '<svg viewBox="0 0 16 16"><path d="M3 8h10"/></svg>',
  fit: '<svg viewBox="0 0 16 16"><rect x="2.5" y="2.5" width="11" height="11"/><rect x="5.5" y="5.5" width="5" height="5"/></svg>',
  play: '<svg viewBox="0 0 16 16"><path d="M5 3v10l8-5z"/></svg>', pause: '<svg viewBox="0 0 16 16"><path d="M5 3v10M11 3v10"/></svg>',
};
const HOURS = [1, 6, 24, 72, 168];
const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const reduced = () => matchMedia('(prefers-reduced-motion: reduce)').matches;
const desk = () => matchMedia('(min-width: 1024px)').matches;

export function mountGuide(root, data) {
  const { G, APP } = data, LIVE = data.live, ROWS = data.rows || [], Q = new URLSearchParams(location.search);
  const $ = (s, r = root) => r.querySelector(s), $$ = (s, r = root) => [...r.querySelectorAll(s)];
  const offs = [];
  const on = (t, e, f, o) => { t.addEventListener(e, f, o); offs.push(() => t.removeEventListener(e, f, o)); };
  const pctW = (v) => { const a = Math.abs(v * 100); return (a >= 10 ? Math.round(a) : a.toFixed(1)) + '%'; };
  const sayChg = (v) => (v < 0 ? 'down ' : 'up ') + pctW(v);
  // a sentence with a figure that is not available yet is left out, never filled with a made-up one
  const fill = (t) => String(t).split(/(?<=[.!?])\s+/).map((x) => { let miss = false; const y = x.replace(/\{(\w+)\}/g, (_, k) => { if (LIVE[k] == null || LIVE[k] === '') { miss = true; return ''; } return LIVE[k]; }); return miss ? '' : y; }).filter(Boolean).join(' ');
  const sh = (t) => fill(t.short) || t.short0 || '';
  const PARTS = G.parts, NP = PARTS.length;
  const LL = { lists: data.lists, random: data.random }, TRL = data.lists.find((l) => l.id === 'trending_pools');

  // ---------- the 3D kit ----------
  let GID = 0;
  const Z0 = [0, 0, 0], dot = (a, b) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2], nrm = v => { const l = Math.hypot(v[0], v[1], v[2]) || 1; return [v[0] / l, v[1] / l, v[2] / l]; };
  const LIGHT = nrm([0.25, 0.55, 0.8]); // one light, from the top left of the isometric view
  const F3 = (p, n, o, g, extra) => Object.assign({ t: 'f', p, n, m: o.m || 'clay', main: !!o.main, ex: o.ex, k: o.k || 0, g, dec: null, band: o.band }, extra);
  // box: x, y, z the low corner; w along x, d along y, h up. o.dec: decals per face {top, s, e, n, w}
  function box(x, y, z, w, d, h, o = {}) {
    const X = x + w, Y = y + d, Zt = z + h, g = ++GID, dc = o.dec || {};
    return [['top', [[x, y, Zt], [X, y, Zt], [X, Y, Zt], [x, Y, Zt]], [0, 0, 1]], ['bot', [[x, y, z], [x, Y, z], [X, Y, z], [X, y, z]], [0, 0, -1]],
      ['n', [[x, y, z], [X, y, z], [X, y, Zt], [x, y, Zt]], [0, -1, 0]], ['s', [[x, Y, z], [X, Y, z], [X, Y, Zt], [x, Y, Zt]], [0, 1, 0]],
      ['w', [[x, y, z], [x, Y, z], [x, Y, Zt], [x, y, Zt]], [-1, 0, 0]], ['e', [[X, y, z], [X, Y, z], [X, Y, Zt], [X, y, Zt]], [1, 0, 0]]]
      .map(([k, p, n]) => F3(p, n, o, g, { dec: dc[k] || null }));
  }
  // cylinder or frustum: c the centre of its start cap, along axis x, y or z
  function cyl(c, r1, r2, len, axis = 'z', o = {}) {
    const n = o.seg || 18, g = ++GID, rot = o.rot || 0, dc = o.dec || {};
    const map = (u, v, t) => axis === 'z' ? [c[0] + u, c[1] + v, c[2] + t] : axis === 'x' ? [c[0] + t, c[1] + u, c[2] + v] : [c[0] + u, c[1] + t, c[2] + v];
    const ax = axis === 'z' ? [0, 0, 1] : axis === 'x' ? [1, 0, 0] : [0, 1, 0];
    const ring = (r, t) => Array.from({ length: n }, (_, i) => { const a = (i + .5) / n * 2 * Math.PI + rot; return map(Math.cos(a) * r, Math.sin(a) * r, t); });
    const A = ring(r1, 0), B = ring(Math.max(r2, 0.01), len), out = [], sl = (r1 - r2) / len;
    for (let i = 0; i < n; i++) {
      const j = (i + 1) % n, a = (i + 1) / n * 2 * Math.PI + rot, rd = map(Math.cos(a), Math.sin(a), 0).map((v, k) => v - c[k]);
      out.push(F3([A[i], A[j], B[j], B[i]], nrm([rd[0] + ax[0] * sl, rd[1] + ax[1] * sl, rd[2] + ax[2] * sl]), o, g, n > 6 ? { smooth: g, si: i, sn: n } : {}));
    }
    if (r2 > 0.5) out.push(F3(B.slice().reverse(), ax, o, g, { dec: dc.end || null, cap: 1 }));
    out.push(F3(A, ax.map(v => -v), o, g, { dec: dc.start || null, cap: 1 }));
    return out;
  }
  const tx = (p, s, cls, o = {}) => ({ t: 'x', p, s, cls, alt: o.alt, anchor: o.anchor || 'start', dx: o.dx || 0, dy: o.dy || 0, desk: o.desk !== false, iso: o.iso });
  // decal shapes in a plane
  const cXZ = (cx, y, cz, r, n = 28) => Array.from({ length: n }, (_, i) => { const a = i / n * 2 * Math.PI; return [cx + r * Math.sin(a), y, cz + r * Math.cos(a)]; });
  const cYZ = (x, cy, cz, r, n = 28) => Array.from({ length: n }, (_, i) => { const a = i / n * 2 * Math.PI; return [x, cy - r * Math.sin(a), cz + r * Math.cos(a)]; });
  const cXY = (cx, cy, z, r, n = 24) => Array.from({ length: n }, (_, i) => { const a = i / n * 2 * Math.PI; return [cx + r * Math.cos(a), cy + r * Math.sin(a), z]; });
  const rXZ = (x0, x1, y, z0, z1) => [[x0, y, z0], [x1, y, z0], [x1, y, z1], [x0, y, z1]];
  const rXY = (x0, x1, y0, y1, z) => [[x0, y0, z], [x1, y0, z], [x1, y1, z], [x0, y1, z]];
  const rYZ = (x, y0, y1, z0, z1) => [[x, y0, z0], [x, y1, z0], [x, y1, z1], [x, y0, z1]];

  // ---------- the parts, each kind with one form ----------
  // the app working: a machine with a clock face on its side and a cycle arrow on its lid. The checker's hour hand follows the token's age.
  const clock = (X, cy, cz, r, mm, hh) => { const P2 = (a, rr) => [X + .4, cy - rr * Math.sin(a), cz + rr * Math.cos(a)], d = [{ p: cYZ(X + .3, cy, cz, r, 28), c: 1, f: 'paper', w: .9 }];
    for (let i = 0; i < 12; i++) { const a = i / 12 * 2 * Math.PI; d.push({ p: [P2(a, r * .74), P2(a, r * (i % 3 ? .86 : .92))], w: i % 3 ? .5 : 1 }); }
    return fr => { const h = typeof hh === 'function' ? hh(fr) : hh; return d.concat([{ p: [P2(0, 0), P2(mm / 60 * 2 * Math.PI, r * .78)], w: 1.1 }, { p: [P2(0, 0), P2(h / 12 * 2 * Math.PI, r * .5)], w: 1.9 }, { p: cYZ(X + .5, cy, cz, 1.5, 8), c: 1, f: 'dark' }]); }; };
  const cycle = (cx, cy, z, r) => { const a0 = .7, a1 = 2 * Math.PI - .2, p = []; for (let i = 0; i <= 22; i++) { const a = a0 + (a1 - a0) * i / 22; p.push([cx + r * Math.cos(a), cy + r * Math.sin(a), z]); }
    const e = p[p.length - 1], t = [-Math.sin(a1), Math.cos(a1)], nn = [Math.cos(a1), Math.sin(a1)];
    return [{ p, w: 1.4 }, { p: [[e[0] - t[0] * 5.5 + nn[0] * 3.6, e[1] - t[1] * 5.5 + nn[1] * 3.6, z], e, [e[0] - t[0] * 5.5 - nn[0] * 3.6, e[1] - t[1] * 5.5 - nn[1] * 3.6, z]], w: 1.4 }]; };
  const JW = 64, JD = 56, JH = 40;
  function machine(x, y, mm, hh) { const X = x + JW, cy = y + JD / 2, vents = [0, 1, 2].map(k => ({ p: [[x + 10, y + JD + .3, 10 + k * 6], [x + 30, y + JD + .3, 10 + k * 6]], w: .7 }));
    return [...box(x, y, 0, JW, JD, JH, { m: 'job', main: true, dec: { e: [clock(X, cy, 21, 14, mm, hh)], s: vents } }),
      ...box(x + 6, y + 6, JH, JW - 12, JD - 12, 5, { m: 'job2', dec: { top: cycle(x + JW / 2, cy, JH + 5.3, 12) } })]; }
  // an outside source: a block on its own tile, beyond the line of the app, with racks on its face
  function source(x, y, w, d, h, face, tile = true) { const it = tile ? [...box(x - 12, y - 12, -12, w + 24, d + 24, 12, { m: 'tile' })] : [], bays = [], nb = h > 40 ? 3 : 1;
    for (let k = 0; k < nb; k++) { const z0 = (h > 40 ? 12 : 9) + k * 16, z1 = z0 + 10; if (face === 'e') bays.push({ p: rYZ(x + w + .3, y + 10, y + d - 10, z0, z1), c: 1, f: 'bay', w: .6 }, { p: cYZ(x + w + .4, y + 16, z0 + 5, 1.8, 8), c: 1, f: 'dark' });
      else bays.push({ p: rXZ(x + 10, x + w - 10, y + d + .3, z0, z1), c: 1, f: 'bay', w: .6 }, { p: cXZ(x + w - 16, y + d + .4, z0 + 5, 1.8, 8), c: 1, f: 'dark' }); }
    it.push(...box(x, y, 0, w, d, h, { m: 'out', main: true, dec: { [face]: bays } }), ...box(x + 4, y + 4, h, w - 8, d - 8, 4, { m: 'out2' }));
    return it; }
  // what you see: a screen on a stand, facing you, with this week's survival curve on it
  function screen(x, y, z, d, h, small, kind = 'curve') { if (kind !== 'curve') return screen2(x, y, z, d, h, kind); const X = x + 10.3, y0 = y + 6, y1 = y + d - 6, z0 = z + 6, z1 = z + h - 6, bar = z1 - (small ? 9 : 12), it = [];
    const cx = t => y1 - 10 - (y1 - y0 - 20) * t, cz = v => z0 + 10 + (bar - z0 - 22) * v, tl = i => .06 + .94 * Math.log(HOURS[i]) / Math.log(168);
    const curve = [[X + .2, cx(0), cz(1)]]; ROWS.forEach((r, i) => { if (r.survival == null) return; const prev = curve[curve.length - 1]; curve.push([X + .2, cx(tl(i)), prev[2]], [X + .2, cx(tl(i)), cz(r.survival)]); }); curve.push([X + .2, cx(1), curve[curve.length - 1][2]]);
    const scr = [{ p: rYZ(X, y0, y1, z0, z1), c: 1, f: 'screen', w: .8 }, { p: rYZ(X + .1, y0, y1, bar, z1), c: 1, f: 'bar', w: .6 }];
    for (let k = 0; k < 3; k++) scr.push({ p: cYZ(X + .2, y1 - 6 - k * 6, (bar + z1) / 2, 1.6, 8), c: 1, f: 'dark' });
    scr.push({ p: [[X + .2, cx(0), cz(0)], [X + .2, cx(1), cz(0)]], w: .5 }, { p: [[X + .2, cx(0), cz(0)], [X + .2, cx(0), cz(1)]], w: .5 }, { p: curve, w: small ? 1.3 : 1.8, k: 'curve' });
    if (!small) scr.push({ p: [[X + .2, y1 - 10, bar - 7], [X + .2, y1 - 70, bar - 7]], w: 2.2 }, { p: [[X + .2, y1 - 10, z0 + 4], [X + .2, y1 - 90, z0 + 4]], w: .8 });
    else scr.push({ p: [[X + .2, y0 + 6, bar - 6], [X + .2, y0 + 26, bar - 6]], w: 1.4 });
    it.push(...box(x, y, z, 10, d, h, { m: 'api', main: true, dec: { e: scr } }));
    const sx = x + 1, sy = y + d / 2; it.push(...box(sx, sy - 8, 0, 7, 16, z, { m: 'metal' }), ...box(sx - 12, sy - 26, 0, 30, 52, 3, { m: 'metal' }));
    return it; }
  // the report card (rows, each a dot and its range on a grey band) and the Narratives page (a line against the dashed Bitcoin line)
  function screen2(x, y, z, d, h, kind) { const X = x + 10.3, y0 = y + 6, y1 = y + d - 6, z0 = z + 6, z1 = z + h - 6, bar = z1 - 10, it = [];
    const scr = [{ p: rYZ(X, y0, y1, z0, z1), c: 1, f: 'screen', w: .8 }, { p: rYZ(X + .1, y0, y1, bar, z1), c: 1, f: 'bar', w: .6 }];
    for (let k = 0; k < 3; k++) scr.push({ p: cYZ(X + .2, y1 - 6 - k * 6, (bar + z1) / 2, 1.4, 8), c: 1, f: 'dark' });
    if (kind === 'table') { const rows = 6, top = bar - 8, rh = (top - z0 - 6) / rows, mid = y0 + (y1 - y0) * .42;
      scr.push({ p: rYZ(X + .15, mid - 9, mid + 3, z0 + 3, top + 2), c: 1, f: 'bay', w: .2 }, { p: [[X + .2, mid, z0 + 3], [X + .2, mid, top + 2]], w: .5 });
      for (let k = 0; k < rows; k++) { const zz = top - (k + .5) * rh, v = [.62, .45, .38, .3, .2, .1][k];
        scr.push({ p: rYZ(X + .2, y1 - 22, y1 - 4, zz - 1.2, zz + 1.2), c: 1, f: 'paper', w: .2 }, { p: [[X + .25, mid + v * 30 + 7, zz], [X + .25, mid + v * 30 - 7, zz]], w: 1.2 }, { p: cYZ(X + .3, mid + v * 30, zz, 1.9, 8), c: 1, f: 'item' }); } }
    else { const mid = z0 + (bar - z0) * .42, line = [[0, 0], [.15, .1], [.3, .3], [.45, .55], [.6, .5], [.75, .25], [.9, .05], [1, -.1]];
      scr.push({ p: [[X + .2, y1 - 6, mid], [X + .2, y0 + 6, mid]], w: .7, sc: 'paper' }, { p: line.map(([u, v]) => [X + .25, y1 - 6 - u * (y1 - y0 - 12), mid + v * (bar - z0) * .55]), w: 1.6, k: 'curve' }); }
    it.push(...box(x, y, z, 10, d, h, { m: 'api', main: true, dec: { e: scr } }));
    const sx = x + 1, sy = y + d / 2; it.push(...box(sx, sy - 8, 0, 7, 16, z, { m: 'metal' }), ...box(sx - 12, sy - 22, 0, 30, 44, 3, { m: 'metal' }));
    return it; }
  // where records are kept: a stack with one layer per day, or per age. bp: which part, so only its layer is tinted
  function store(cx, cy, r, labels, bp) { const it = [...cyl([cx, cy, 0], r + 5, r + 5, 4, 'z', { m: 'dark', seg: 36 })], n = labels.length;
    labels.forEach((a, i) => { const z = 4 + i * (BAND_H + BAND_G), top = i === n - 1;
      it.push(...cyl([cx, cy, z], r, r, BAND_H, 'z', { m: 'store', seg: 36, band: i, bp, main: true, dec: top ? { end: [{ p: cXY(cx, cy, z + BAND_H + .3, r * .72, 30), c: 1, w: .7 }, { p: cXY(cx, cy, z + BAND_H + .3, r * .4, 24), c: 1, w: .7 }] } : {} }));
      if (!top) it.push(...cyl([cx, cy, z + BAND_H], r - 4, r - 4, BAND_G, 'z', { m: 'dark', seg: 36 }));
      it.push(tx([cx + r * .71, cy - r * .71, z + BAND_H / 2 - 4], a, 't-band', { dx: 7, iso: 1 })); });
    return { it, top: 4 + n * (BAND_H + BAND_G) }; }
  const BAND_H = 19, BAND_G = 4, TB = [310, 190], TR = 55, AGES = ['1 h', '6 h', '1 d', '3 d', '7 d'];
  const PADS = data.pads, LPY = i => 200 + i * 60;
  // a launchpad: a small site window standing on the sources' tile, with a coin on it and a launch button under the coin
  function padSite(y0) { const X = -187.7, yA = y0 + 2, yB = y0 + 56, it = [];
    const d = [{ p: rYZ(X, yA + 1.5, yB - 1.5, 39, 47), c: 1, f: 'bar', w: .5 }];
    [0, 1, 2].forEach(k => d.push({ p: cYZ(X + .1, yB - 6 - k * 4.5, 43, 1.3, 8), c: 1, f: 'dark' }));
    d.push({ p: rYZ(X + .1, yA + 6, yB - 18, 42, 44), c: 1, f: 'paper', w: .4 });
    d.push({ p: cYZ(X + .1, y0 + 29, 28, 7, 22), c: 1, f: 'brass', w: .7 }, { p: cYZ(X + .2, y0 + 29, 28, 3.6, 16), c: 1, w: .6 });
    d.push({ p: rYZ(X + .1, y0 + 13, y0 + 45, 7, 16), c: 1, f: 'btn', w: .6 }, { p: [[X + .2, y0 + 33, 9.8], [X + .2, y0 + 29, 13.4], [X + .2, y0 + 25, 9.8]], w: 1.3, sc: 'paper' });
    it.push(...box(-196, yA, 0, 8, yB - yA, 48, { m: 'api', main: true, dec: { e: d } }), ...box(-204, yA + 8, 0, 8, yB - yA - 16, 3, { m: 'metal' }));
    return it; }
  // market prices from CoinGecko: a board of prices on two posts, rows of names, up and down marks and numbers, a price line on top
  function priceBoard(x, y) { const W = 112, Y = y + 10.3, z0 = 12, z1 = 86, rows = [], it = [...box(x - 14, y - 26, -12, W + 28, 62, 12, { m: 'tile', k: -1e4 })];
    rows.push({ p: rXZ(x + 5, x + W - 5, Y, z0 + 4, z1 - 4), c: 1, f: 'hole', w: .5 });
    const ln = [[0, .5], [.12, .62], [.24, .44], [.38, .7], [.5, .58], [.64, .86], [.78, .66], [.9, .9], [1, .8]];
    rows.push({ p: ln.map(([u, v]) => [x + 12 + u * (W - 24), Y + .1, z1 - 22 + v * 12]), w: 1.4, sc: 'brass' }, { p: [[x + 10, Y + .1, z1 - 26], [x + W - 10, Y + .1, z1 - 26]], w: .5, sc: 'paper' });
    [0, 1, 2, 3].forEach(k => { const z = z1 - 38 - k * 11, up = k % 3 !== 1;
      rows.push({ p: rXZ(x + 12, x + 36, Y + .1, z, z + 3.2), c: 1, f: 'paper', w: .2 });
      rows.push({ p: up ? [[x + 46, Y + .1, z], [x + 52, Y + .1, z], [x + 49, Y + .1, z + 4.4]] : [[x + 46, Y + .1, z + 4.4], [x + 52, Y + .1, z + 4.4], [x + 49, Y + .1, z]], c: 1, f: up ? 'brass' : 'paper', w: .2 });
      [0, 1, 2, 3].forEach(j => rows.push({ p: rXZ(x + 62 + j * 9.5, x + 69 + j * 9.5, Y + .1, z, z + 4.4), c: 1, f: j === 1 && k % 2 ? 'brass' : 'paper', w: .2 })); });
    it.push(...box(x + 12, y + 2, 0, 5, 5, z0, { m: 'metal' }), ...box(x + W - 17, y + 2, 0, 5, 5, z0, { m: 'metal' }));
    it.push(...box(x, y, z0, W, 10, z1 - z0, { m: 'out', main: true, dec: { s: rows } }), ...box(x - 3, y - 2, z1, W + 6, 14, 4, { m: 'out2' }));
    return it; }
  // your wallet: a folded leather wallet, cards showing at the back, a flap over the front with a brass clasp that carries your mark
  function wallet() { const x = 394, y = 466, W = 92, Dd = 58, cx = x + W / 2, it = [];
    it.push(...box(x, y, 0, W, Dd, 12, { m: 'leather', main: true, dec: { s: [{ p: [[x + 5, y + Dd + .3, 3], [x + W - 5, y + Dd + .3, 3]], w: .6, sc: 'paper' }] } }));
    it.push(...box(x + 8, y + 4, 12, W - 24, 3, 15, { m: 'paper' }), ...box(x + 20, y + 9, 12, W - 34, 3, 10, { m: 'glass' }));
    it.push(...box(x, y + 16, 12, W, Dd - 16, 3.5, { m: 'leather2', dec: { top: [{ p: [[x + 4, y + 20, 15.8], [x + W - 4, y + 20, 15.8]], w: .5, sc: 'paper' }] } }));
    it.push(...box(cx - 15, y + Dd, 2, 30, 2.5, 13.5, { m: 'leather2' }), ...cyl([cx, y + Dd + 2.5, 8], 4, 4, 1.6, 'y', { m: 'brass', seg: 16 }));
    const cy = y + 36;
    it.push(...cyl([cx, cy, 15.5], 11, 11, 2.5, 'z', { m: 'brass', seg: 24, dec: { end: [{ p: [[cx - 5, cy], [cx - 1, cy + 4], [cx + 6, cy - 4.5]].map(q => [q[0], q[1], 18.3]), w: 1.8 }] } }));
    return it; }
  // Three rows on the plate: Lists at the back (y 12 to 68), Narratives in the middle (162 to 218), Launchpads at the front (302 to 358).
  const REC = [330, 110], TAB = [220, 330], DAYS = ['4 Dec', '5 Dec', '6 Dec'];
  const BUILD = {
    1: () => ({ it: priceBoard(60, -170), ex: [0, -150, 0], lab: [116, -165, 80] }),
    2: () => ({ it: machine(40, 12, 15, 2), ex: [-60, -60, 90], lab: [72, 40, 52] }),
    3: () => { const st = store(REC[0], REC[1], 28, DAYS, 3); return { it: st.it, ex: [40, -20, 60], lab: [REC[0], REC[1], st.top] }; },
    4: () => { const it = [...box(406, -166, -12, 194, 62, 12, { m: 'tile', k: -1e4 })];
      for (let i = 0; i < 4; i++) { const x = 418 + i * 45;
        it.push(...box(x, -150, 0, 30, 30, 30, { m: 'block', main: i === 1 }));
        if (i < 3) it.push(...box(x + 30, -138, 11, 15, 6, 6, { m: 'metal' })); }
      const sx = 478, sy = -135; it.push(...cyl([sx, sy, 30], 11, 10, 4, 'z', { m: 'wax', seg: 24, dec: { end: [fr => [{ p: cXY(sx, sy, 34.3, 6.5, 18), c: 1, w: .8 }, { p: [[sx - 3, sy, 34.4], [sx + 3, sy, 34.4]], w: .9 }]] } }));
      return { it, ex: [0, -150, 0], lab: [478, -135, 36] }; },
    5: () => ({ it: machine(200, 12, 0, fr => fr.hour != null && fr.bp === 5 ? fr.hour : 3), ex: [-60, -60, 90], lab: [232, 40, 52] }),
    6: () => ({ it: screen(600, -15, 14, 110, 70, false, 'table'), ex: [150, 60, 0], lab: [605, 40, 84] }),
    7: (n = 5) => { const it = [...box(-226, LPY(0) - 6, -12, 102, (n - 1) * 60 + 66, 12, { m: 'tile', k: -1e4 })];
      PADS.slice(0, n).forEach((nm, i) => { const y = LPY(i); it.push(...padSite(y), tx([-192, y + 29, 52], nm, 't-pad', { anchor: 'middle', alt: [-176, y + 31, 0] })); });
      return { it, ex: [-150, 0, 0], lab: n === 5 ? [-222, LPY(4) + 60, 0] : [-192, LPY(0) + 29, 50] }; },
    8: () => ({ it: machine(40, 302, 0, fr => fr.age != null && fr.bp === 8 ? [1, 6, 0, 3, 7][fr.age] : 1), ex: [-60, -60, 90], lab: [72, 330, 52] }),
    9: () => { const st = store(TAB[0], TAB[1], 34, AGES, 9); return { it: st.it, ex: [0, 0, 0], lab: [TAB[0], TAB[1], st.top] }; },
    10: () => ({ it: screen(600, 275, 14, 110, 70, false), ex: [150, 60, 0], lab: [605, 330, 84] }),
    11: () => ({ it: machine(40, 162, 0, 12), ex: [-60, -60, 90], lab: [72, 190, 52] }),
    12: () => ({ it: screen(600, 135, 14, 110, 70, false, 'line'), ex: [150, 60, 0], lab: [605, 190, 84] }),
    13: () => ({ it: wallet(), ex: [60, 110, 0], lab: [440, 495, 18] }),
  };
  const withBB = (r, n) => { r.n = n; r.layer = PARTS[n - 1].layer;
    const xs = [], ys = [], zs = []; r.it.forEach(q => (q.t === 'f' ? q.p : [q.p]).forEach(v => { xs.push(v[0]); ys.push(v[1]); zs.push(v[2]); }));
    r.bb = [Math.min(...xs), Math.min(...ys), Math.min(...zs), Math.max(...xs), Math.max(...ys), Math.max(...zs)]; return r; };
  const PT = PARTS.map(p => withBB(BUILD[p.n](), p.n));
  // on a phone each part is drawn on its own row; the launchpads row shows two of the five sites, large enough to read
  const PT_SEQ = PARTS.map(p => p.id === 'launchpads' ? withBB(BUILD[p.n](2), p.n) : PT[p.n - 1]);
  const PLATE = { it: box(0, 0, -12, 480, 400, 12, { m: 'plinth' }), ex: Z0, n: 0, bb: [0, 0, -12, 480, 400, 0] };
  // the paths: points in the world, and which part each point belongs to, so a path stretches when the model is pulled apart
  const PZ = 8;
  const PIPES = [
    { pts: [[80, -150], [80, 12]], own: [1, 2], what: 'the lists, every 15 minutes', arrow: 1, from: 1, to: 2 },
    { pts: [[72, 68], [72, 110], [302, 110]], own: [2, 2, 3], what: 'each day\'s lists', arrow: 1, from: 2, to: 3 },
    { pts: [[REC[0], REC[1], 76], [REC[0], -30, 76], [478, -30, 76], [478, -135, 40]], own: [3, 3, 4, 4], what: 'written each night', arrow: 1, from: 3, to: 4 },
    { pts: [[150, -150], [150, -20], [232, -20], [232, 12]], own: [1, 5, 5, 5], what: 'prices', arrow: 1, from: 1, to: 5 },
    { pts: [[104, 40], [200, 40]], own: [2, 5], what: 'each token, as it appears', arrow: 1, from: 2, to: 5 },
    { pts: [[264, 40], [600, 40]], own: [5, 6], what: '1, 6 and 24 hours later', arrow: 1, from: 5, to: 6 },
    ...[0, 1, 2, 3, 4].map(i => ({ pts: [[-186, LPY(i) + 29], [-112, LPY(i) + 29]], own: 7, arrow: 1, from: 7, to: 8 })),
    { pts: [[-112, LPY(0) + 29], [-112, LPY(4) + 29]], own: 7, bus: 1, from: 7, to: 8 },
    { pts: [[-112, 330], [40, 330]], own: [7, 8], what: 'new tokens', arrow: 1, from: 7, to: 8 },
    { pts: [[104, 330], [186, 330]], own: [8, 9], what: 'each check', arrow: 1, from: 8, to: 9 },
    { pts: [[254, 330], [600, 330]], own: [9, 10], what: 'the week\'s curve', arrow: 1, from: 9, to: 10 },
    { pts: [[66, -150], [66, -130], [16, -130], [16, 190], [40, 190]], own: [1, 1, 11, 11, 11], what: 'coin groups, each day', arrow: 1, from: 1, to: 11, lside: 1 },
    { pts: [[104, 176], [REC[0], 176], [REC[0], 138]], own: [11, 3, 3], what: 'its coins and warning signs', arrow: 1, from: 11, to: 3 },
    { pts: [[104, 204], [600, 204]], own: [11, 12], what: 'against Bitcoin, each day', arrow: 1, from: 11, to: 12 },
  ];
  // your wallet reaches the report card only if you paste it: a dashed line through the air
  const AIR = { a: [460, 490, 18], b: [604, 60, 50], from: 13, to: 6 };
  // where the travelling item stands at each stop (G.stations)
  const TOK = [[116, -150, 60], [72, 40, 62], [REC[0] + 30, REC[1], 60], [478, -135, 48], [232, 40, 62], [232, 40, 62], [232, 40, 62], [612, 40, 66],
    [-176, LPY(0) + 28, 46], [72, 330, 62], [72, 330, 62], [TAB[0], TAB[1], 125], [612, 330, 66],
    [72, 190, 62], [REC[0] + 30, REC[1], 38], [72, 190, 62], [72, 190, 62], [612, 190, 66]];

  // ---------- steps: the empty sheet, eleven parts placed one at a time, then ten stops of one token ----------
  const NS = G.stations.length, STEPS = [{ build: 0, name: 'An empty sheet' }].concat(PARTS.map(p => ({ build: p.n, part: p.n, name: p.name })), G.stations.map((t, i) => ({ build: NP, station: i, name: sh(t) })));
  const MAX = STEPS.length - 1, BUILT = NP, LIFE0 = NP + 1;
  const SEGN = Object.fromEntries(G.segs.map(q => [q[0], q[1]])), segStops = k => G.stations.filter(t => t.seg === k);
  const SEGS = [{ a: 0, b: 0, name: 'Sheet' }, { a: 1, b: NP, name: 'The build' }].concat(G.segs.map(([k, nm, sh]) => { const st = segStops(k); return { a: LIFE0 + G.stations.indexOf(st[0]), b: LIFE0 + G.stations.indexOf(st[st.length - 1]), name: nm, short: sh }; }));
  const stopOf = i => { const t = G.stations[i], st = segStops(t.seg); return { seg: SEGN[t.seg], k: st.indexOf(t) + 1, of: st.length }; };
  const clampN = (v, a, b) => Math.max(a, Math.min(b, v));
  const partBy = v => { if (v == null) return null; v = G.alias[v] || v; const p = PARTS.find(q => String(q.n) === String(v) || q.id === v); return p ? p.n : null; };

  // ---------- state ----------
  const VIEWS = G.views.map(v => [v.key, v.name]);
  const LAYERS = [['plate', 'The sheet'], ['parts', 'Parts'], ['pipes', 'Paths'], ['outside', 'Sources outside'], ['life', 'The journeys'], ['labels', 'Names']];
  const qv = { iso: 'assembled', top: 'plan', front: 'assembled' }[Q.get('view')] || Q.get('view');
  const v0 = Q.get('explode') === '1' ? 'exploded' : VIEWS.some(v => v[0] === qv) ? qv : 'assembled';
  const s = {
    step: Q.has('step') ? clampN(+Q.get('step') || 0, 0, MAX) : ['view', 'detail', 'explode', 'zoom', 'layers'].some(k => Q.has(k)) ? BUILT : 0, sel: partBy(Q.get('detail')), view: v0, e: v0 === 'exploded' ? 1 : 0,
    zoom: clampN(+(Q.get('zoom') || 0), 0, 2), pan: [0, 0], layersOpen: Q.get('layers') === '1', layers: Object.fromEntries(LAYERS.map(l => [l[0], true])), playing: false, sheetOpen: !!Q.get('detail'),
  };
  let prevStep = s.step, prevTok = null, timer = null, anim = null;

  // ---------- projection ----------
  const CS = 0.8660254, SN = 0.5;
  const PROJ = { iso: { p: (x, y, z) => [(x - y) * CS, (x + y) * SN - z], d: (x, y, z) => x + y + z, v: [1, 1, 1] }, top: { p: (x, y) => [x, y], d: (x, y, z) => z, v: [0, 0, 1] } };
  const shown = (p, L) => L.outside !== false || p.kind !== 'source' && p.kind !== 'seal';
  function fitFor(view, w, h, e, mg, L) {
    const pr = PROJ[view], xs = [], ys = [];
    const add = (b, ex) => { for (const x of [b[0], b[3]]) for (const y of [b[1], b[4]]) for (const z of [b[2], b[5]]) { const q = pr.p(x + ex[0] * e, y + ex[1] * e, z + ex[2] * e); xs.push(q[0]); ys.push(q[1]); } };
    PT.forEach(p => { if (shown(PARTS[p.n - 1], L)) add(p.bb, p.ex); }); add(PLATE.bb, Z0);
    const x0 = Math.min(...xs), x1 = Math.max(...xs), y0 = Math.min(...ys), y1 = Math.max(...ys);
    const k = Math.min((w - mg[1] - mg[3]) / (x1 - x0), (h - mg[0] - mg[2]) / (y1 - y0)), ox = mg[3] + ((w - mg[1] - mg[3]) - (x1 - x0) * k) / 2 - x0 * k, oy = mg[0] + ((h - mg[0] - mg[2]) - (y1 - y0) * k) / 2 - y0 * k;
    return { k, ox, oy };
  }
  function projector(view, w, h, e, mg, L) {
    const a = fitFor(view, w, h, 0, mg, L), b = fitFor(view, w, h, 1, mg, L), f = { k: a.k + (b.k - a.k) * e, ox: a.ox + (b.ox - a.ox) * e, oy: a.oy + (b.oy - a.oy) * e }, pr = PROJ[view];
    return { s: (x, y, z) => { const q = pr.p(x, y, z); return [f.ox + q[0] * f.k, f.oy + q[1] * f.k]; }, d: pr.d, v: pr.v, k: f.k, view };
  }

  // ---------- drawing helpers ----------
  const f1 = v => v.toFixed(1), pts = a => a.map(q => f1(q[0]) + ',' + f1(q[1])).join(' ');
  const poly = (a, cls, extra = '') => `<polygon points="${pts(a)}" class="${cls}"${extra}/>`, pl = (a, cls, extra = '') => `<polyline points="${pts(a)}" class="${cls}"${extra}/>`;
  const tone = n => Math.max(0, dot(n, LIGHT));
  const mfill = (mat, t) => `color-mix(in oklch, var(--m-${mat}), black ${Math.round((1 - t) * 34)}%)`;
  const DFILL = { paper: 'var(--m-paper)', dark: 'var(--m-dark)', hole: 'var(--m-hole)', screen: 'var(--m-screen)', bar: 'var(--m-bar)', bay: 'var(--m-bay)', item: 'var(--g-gone)', brass: 'var(--m-brass)', btn: 'var(--m-wax)' };
  function project(part, P, e) {
    const recs = [], groups = {};
    for (const it of part.it) {
      const o = [part.ex[0] * e, part.ex[1] * e, part.ex[2] * e];
      if (it.t === 'x') { const pp = P.view !== 'iso' && it.alt ? it.alt : it.p, q = P.s(pp[0] + o[0], pp[1] + o[1], pp[2] + o[2]); recs.push({ it, sp: [q], v: true, dep: 1e6, o }); continue; }
      const sp = it.p.map(q => P.s(q[0] + o[0], q[1] + o[1], q[2] + o[2])), c = it.p.reduce((a, q) => [a[0] + q[0], a[1] + q[1], a[2] + q[2]], [0, 0, 0]).map(v => v / it.p.length);
      const r = { it, sp, v: dot(it.n, P.v) > 1e-6, dep: P.d(c[0] + o[0], c[1] + o[1], c[2] + o[2]) + it.k, o };
      (groups[it.g] = groups[it.g] || []).push(r); recs.push(r);
    }
    return { recs, groups };
  }
  const decs = (it, fr) => (it.dec || []).flatMap(d => typeof d === 'function' ? d(fr) : [d]);
  function edgesOf(r, groups) {
    const it = r.it, sp = r.sp;
    if (!it.smooth) return sp.map((q, i) => [q, sp[(i + 1) % sp.length]]);
    const gl = groups[it.g], vis = i => { const f = gl.find(x => x.it.si === (i + it.sn) % it.sn); return f && f.v; }, out = [[sp[0], sp[1]], [sp[3], sp[2]]];
    if (!vis(it.si - 1)) out.push([sp[0], sp[3]]); if (!vis(it.si + 1)) out.push([sp[1], sp[2]]);
    return out;
  }
  // one part: tone fills under one light, fine ink edges, decals; texts only where there is room
  function partSVG(part, P, fr) {
    const { recs, groups } = project(part, P, fr.e), out = [], vis = recs.filter(r => r.v).sort((a, b) => a.dep - b.dep);
    for (const r of vis) {
      const it = r.it;
      if (it.t === 'x') { if (fr.mini || !desk() || (it.iso && P.view !== 'iso')) continue; out.push(`<text x="${f1(r.sp[0][0] + it.dx)}" y="${f1(r.sp[0][1] + it.dy)}" text-anchor="${it.anchor}" class="${it.cls}">${esc(it.s)}</text>`); continue; }
      const t = tone(it.n), c = mfill(it.m, t), hi = it.band != null && fr.band === it.band && (it.bp == null || it.bp === fr.bp);
      out.push(poly(r.sp, it.smooth ? '' : 'e-mod', ` style="fill:${hi ? `color-mix(in oklch, ${c}, var(--g-gone) 22%)` : c}${it.smooth ? `;stroke:${c};stroke-width:.6` : ''}"`));
      if (it.smooth) edgesOf(r, groups).forEach(([a, b]) => out.push(`<line x1="${f1(a[0])}" y1="${f1(a[1])}" x2="${f1(b[0])}" y2="${f1(b[1])}" class="e-mod"${hi ? ' style="stroke:var(--gone-text, var(--g-gone));stroke-width:1.2"' : ''}/>`));
      decs(it, fr).forEach(d => { const sp = d.p.map(q => P.s(q[0] + r.o[0], q[1] + r.o[1], q[2] + r.o[2]));
        if (d.f) { out.push(poly(sp, 'e-mod', ` style="fill:${DFILL[d.f]};stroke-width:${d.w || .5}"`)); return; }
        out.push(`<${d.c ? 'polygon' : 'polyline'} points="${pts(sp)}" class="${d.k === 'curve' ? 'dcurve' : 'e-dec'}" style="stroke-width:${d.w || 1}${d.sc ? `;stroke:${DFILL[d.sc]}` : ''}"/>`); });
    }
    return out.join('');
  }
  function shadowOf(part, P, e) { // falls away from the light, onto whatever the part stands on
    const b = part.bb, o = part.ex, h = b[5] - Math.max(0, b[2]), sx = h * .3, sy = -h * .08, c = [];
    for (const x of [b[0], b[3]]) for (const y of [b[1], b[4]]) { c.push([x, y], [x + sx, y + sy]); }
    const p = c.slice().sort((a, b2) => a[0] - b2[0] || a[1] - b2[1]), cr = (O, A, B) => (A[0] - O[0]) * (B[1] - O[1]) - (A[1] - O[1]) * (B[0] - O[0]), lo = [], up = [];
    for (const q of p) { while (lo.length >= 2 && cr(lo[lo.length - 2], lo[lo.length - 1], q) <= 0) lo.pop(); lo.push(q); }
    for (const q of p.slice().reverse()) { while (up.length >= 2 && cr(up[up.length - 2], up[up.length - 1], q) <= 0) up.pop(); up.push(q); }
    const z = Math.max(0, b[2]) + .2 + o[2] * e;
    return lo.slice(0, -1).concat(up.slice(0, -1)).map(q => P.s(q[0] + o[0] * e, q[1] + o[1] * e, z));
  }
  const exOf = n => PT[n - 1].ex;
  // a pipe in screen space: each point moves with its part; where two parts meet, a riser joins the layers
  function pipePts(pp, P, e) {
    const own = i => Array.isArray(pp.own) ? pp.own[i] : pp.own, out = [];
    pp.pts.forEach((q, i) => { const z = q[2] != null ? q[2] : PZ, o = exOf(own(i));
      if (i > 0 && own(i) !== own(i - 1) && e > .01) { const pq = pp.pts[i - 1], pz = pq[2] != null ? pq[2] : PZ, o2 = o; out.push(P.s(pq[0] + o2[0] * e, pq[1] + o2[1] * e, pz + o2[2] * e)); }
      out.push(P.s(q[0] + o[0] * e, q[1] + o[1] * e, z + o[2] * e)); });
    return out;
  }
  function chevron(a, b, sz) { const dx = b[0] - a[0], dy = b[1] - a[1], L = Math.hypot(dx, dy) || 1, ux = dx / L, uy = dy / L, mx = (a[0] + b[0]) / 2, my = (a[1] + b[1]) / 2;
    return `M${f1(mx - ux * sz - uy * sz)},${f1(my - uy * sz + ux * sz)} L${f1(mx + ux * sz * .6)},${f1(my + uy * sz * .6)} L${f1(mx - ux * sz + uy * sz)},${f1(my - uy * sz - ux * sz)}`; }

  // ---------- the drawing ----------
  function drawScene(fr) {
    const { w, h } = fr, view = fr.view === 'plan' ? 'top' : 'iso', mini = fr.mini, L = fr.layers, out = [], lab = [], g = [], big = desk() && !mini;
    const st = STEPS[fr.step], station = st.station != null ? st.station : -1, sta = station >= 0 ? G.stations[station] : null;
    fr.age = sta && sta.band != null ? sta.band : null; fr.band = sta ? sta.band : null; fr.bp = sta ? sta.part : null; fr.hour = sta ? sta.hour : null;
    if (!mini && !st.build) return emptyChart(fr);
    if (!mini && seqOn(fr)) return drawSeq(fr, st, station, sta);
    const mg = mini ? [8, 8, 8, 8] : big ? (view === 'top' ? [40, 130, 34, 60] : [46, 60, 40, 60]) : [24, 8, 12, 8];
    const P = projector(view, w, h, fr.e, mg, L), sw = mini ? .5 : big ? 1 : .62, built = st.build, fresh = fr.fresh;
    const vis = p => p.n <= built && shown(PARTS[p.n - 1], L);
    // the sheet: a faint isometric grid
    if (!mini && L.plate) { const gl = []; for (let x = -240; x <= 680; x += 40) { const a = P.s(x, -200, -12), b = P.s(x, 560, -12); gl.push(`M${f1(a[0])},${f1(a[1])}L${f1(b[0])},${f1(b[1])}`); } for (let y = -200; y <= 560; y += 40) { const a = P.s(-240, y, -12), b = P.s(680, y, -12); gl.push(`M${f1(a[0])},${f1(a[1])}L${f1(b[0])},${f1(b[1])}`); } g.push(`<path d="${gl.join('')}" class="grid"/>`); }
    // the base plate: the app's boundary
    if (L.plate && built) { g.push(partSVG(PLATE, P, fr));
      if (big) { const a = view === 'top' ? P.s(0, 400, 0) : P.s(0, 400, -12), anc = view === 'top' ? 'start' : 'end', x = a[0] + (view === 'top' ? 0 : -10), y = a[1] + (view === 'top' ? 18 : 6);
        g.push(`<text x="${f1(x)}" y="${f1(y)}" text-anchor="${anc}" class="t-plate">${esc(G.boundary.name)}</text>`); } }
    // shadows
    if (L.parts && view === 'iso') PT.forEach(p => { if (vis(p)) g.push(poly(shadowOf(p, P, fr.e), '', ' style="fill:var(--g-ink);opacity:.07"')); });
    // the selected part's ring
    if (fr.sel && L.parts && !mini) { const p = PT[fr.sel - 1], b = p.bb, cx = (b[0] + b[3]) / 2 + p.ex[0] * fr.e, cy = (b[1] + b[4]) / 2 + p.ex[1] * fr.e, r = Math.max(b[3] - b[0], b[4] - b[1]) / 2 + 12; g.push(poly(cXY(cx, cy, Math.max(0, b[2]) + .8 + p.ex[2] * fr.e, r, 40).map(q => P.s(...q)), 'sel-ring')); }
    // the pipes, under the parts
    const plab = [];
    if (L.pipes) PIPES.forEach(pp => { const own = [].concat(pp.own); if (own.some(n => !vis(PT[n - 1])) || !vis(PT[pp.to - 1]) || !vis(PT[pp.from - 1])) return; const nw = fresh && (pp.to === built || pp.from === built);
      const sp = pipePts(pp, P, fr.e), dash = false;
      g.push(pl(sp, 'pipe-c' + (nw ? ' don' : ''), ` style="stroke-width:${f1(8.5 * sw)}"${nw ? ' pathLength="1"' : ''}`), pl(sp, 'pipe' + (nw ? ' don' : ''), ` style="stroke-width:${f1(5.5 * sw)}${dash ? ';stroke-dasharray:4 4' : ''}"${nw ? ' pathLength="1"' : ''}`));
      if (!pp.bus && !mini) g.push(pl(sp, 'pipe-f', ` style="stroke-width:${f1(1.6 * sw)}"`));
      if (pp.arrow && !mini) { let li = 0, best = 0; for (let i = 1; i < sp.length; i++) { const d2 = Math.hypot(sp[i][0] - sp[i - 1][0], sp[i][1] - sp[i - 1][1]); if (d2 > best) { best = d2; li = i; } }
        if (best > 14) g.push(`<path d="${chevron(sp[li - 1], sp[li], 3.6 * sw + 1)}" class="pipe-a" style="stroke-width:${f1(1.6 * sw + .3)}"/>`);
        if (pp.what && view === 'top' && big && best > 44) plab.push({ a: sp[li - 1], b: sp[li], s: pp.what, left: pp.lside }); } });
    // the parts, back to front
    const order = PT.filter(vis).sort((a, b) => { const c = q => P.d((q.bb[0] + q.bb[3]) / 2 + q.ex[0] * fr.e, (q.bb[1] + q.bb[4]) / 2 + q.ex[1] * fr.e, view === 'top' ? q.bb[5] + q.ex[2] * fr.e : (q.bb[2] + q.bb[5]) / 4 + q.ex[2] * fr.e); return c(a) - c(b); });
    // the part being placed: its footprint drawn first, faint, then the part over it
    if (fresh && L.parts && built && vis(PT[built - 1])) { const p = PT[built - 1], b = p.bb, o = p.ex.map(v => v * fr.e), z = Math.max(0, b[2]) + o[2] + .5; g.push(poly([[b[0], b[1]], [b[3], b[1]], [b[3], b[4]], [b[0], b[4]]].map(q => P.s(q[0] + o[0], q[1] + o[1], z)), 'guide-l don', ' pathLength="1"')); }
    if (L.parts) order.forEach(p => { const body = partSVG(p, P, fr);
      g.push(mini ? body : `<g class="pk${fr.sel === p.n ? ' sel' : ''}${fresh && p.n === built ? ' rise' : ''}" data-pick="${p.n}" tabindex="0" role="button" aria-label="${esc(PARTS[p.n - 1].name)}, ${esc(G.kinds[PARTS[p.n - 1].kind].toLowerCase())}. Open its card">${body}</g>`); });
    // pipe names, in the plan
    plab.forEach(q => { const mx = (q.a[0] + q.b[0]) / 2, my = (q.a[1] + q.b[1]) / 2, vert = Math.abs(q.b[0] - q.a[0]) < Math.abs(q.b[1] - q.a[1]);
      g.push(`<text x="${f1(mx + (vert ? (q.left ? -8 : 8) : 0))}" y="${f1(my + (vert ? 3 : -8))}" text-anchor="${vert ? (q.left ? 'end' : 'start') : 'middle'}" class="t-pipe">${esc(q.s)}</text>`); });
    // Verify: the browser reads the memo back from Solana, through the air
    if (L.pipes && !mini && vis(PT[AIR.from - 1]) && vis(PT[AIR.to - 1])) { const o1 = exOf(AIR.from), o2 = exOf(AIR.to), e = fr.e, A = P.s(AIR.a[0] + o1[0] * e, AIR.a[1] + o1[1] * e, AIR.a[2] + o1[2] * e), B = P.s(AIR.b[0] + o2[0] * e, AIR.b[1] + o2[1] * e, AIR.b[2] + o2[2] * e);
      g.push(`<path d="M${f1(A[0])},${f1(A[1])} Q${f1((A[0] + B[0]) / 2 + 40)},${f1(Math.min(A[1], B[1]) - 50)} ${f1(B[0])},${f1(B[1])}" class="air"/>`); }
    // names: one short name per part
    if (L.labels && L.parts && !mini) order.forEach(p => { const pp = PARTS[p.n - 1], o = p.ex.map(v => v * fr.e), a = P.s(p.lab[0] + o[0], p.lab[1] + o[1], (view === 'top' ? p.bb[5] : p.lab[2]) + o[2]);
      const only = !big; lab.push({ n: p.n, a, name: pp.name, ball: only, fresh: fresh && p.n === built, w: only ? 24 : pp.name.length * 6.9 + 8, h: only ? 24 : 20 }); });
    placeLabels(lab, w, h, view, big && Math.abs(w - 894) < 120 ? SLOTS[view === 'top' ? 'top' : fr.e < .5 ? 'iso' : 'exp'] : null);
    // the travelling token's pill wins: a name under it steps back
    let pillR = null;
    if (L.life && station >= 0 && !mini) { const q = TOK[station], o = exOf(G.stations[station].part).map(v => v * fr.e), t0 = P.s(q[0] + o[0], q[1] + o[1], q[2] + o[2]), mk = sta.mark, tw = sh(sta).length * 6.9 + (mk === 'gone' || mk === 'alive' || mk === 'low' ? 40 : 24), right = t0[0] + tw + 30 < w;
      pillR = big ? { x: right ? t0[0] - 12 : t0[0] - 18 - tw, y: t0[1] - 15, w: tw + 30, h: 30 } : null; }
    lab.forEach(l => { if (pillR && !l.ball) { const lx = l.side < 0 ? l.x : l.side === 0 || l.side === 2 ? l.x : l.x; l.dim = lx < pillR.x + pillR.w && pillR.x < lx + l.w && l.y < pillR.y + pillR.h && pillR.y < l.y + 20; } });
    lab.forEach(l => { const bx = l.x, by = l.y, onSel = fr.sel === l.n, cxb = l.side < 0 ? bx + l.w : l.side === 0 || l.side === 2 ? bx + l.w / 2 : bx, end = l.side === 0 ? [bx + l.w / 2, by + 19] : [l.side < 0 ? bx + l.w + 3 : bx - 3, by + 10];
      let s0 = `<g class="lb${l.fresh ? ' fin' : ''}${l.dim ? ' dim' : ''}" data-pick="${l.n}">${l.side === 2 ? '' : `<polyline points="${f1(l.a[0])},${f1(l.a[1])} ${f1(end[0])},${f1(end[1])}" class="e-lead"/><circle cx="${f1(l.a[0])}" cy="${f1(l.a[1])}" r="1.8" style="fill:var(--g-ink)"/>`}`;
      if (l.ball) s0 += `<g class="${onSel ? 'on' : ''}"><circle cx="${f1(bx + 12)}" cy="${f1(by + 12)}" r="12" style="fill:${onSel ? 'var(--g-ink)' : 'var(--g-card)'};stroke:var(--g-ink);stroke-width:1"/><text x="${f1(bx + 12)}" y="${f1(by + 16.2)}" text-anchor="middle" class="t-bn">${l.n}</text><title>${esc(l.name)}</title></g>`;
      else s0 += `<text x="${f1(cxb)}" y="${f1(by + 14)}" text-anchor="${l.side < 0 ? 'end' : l.side === 0 || l.side === 2 ? 'middle' : 'start'}" class="t-lab"${onSel ? ' style="font-weight:700"' : ''}>${esc(l.name)}</text>`;
      g.push(s0 + '</g>'); });
    // one launch, travelling through the pipes
    let tok = null;
    if (L.life && station >= 0 && !mini) {
      const ap = TOK.map((q, i) => { const o = exOf(G.stations[i].part).map(v => v * fr.e); return P.s(q[0] + o[0], q[1] + o[1], q[2] + o[2]); });
      tok = ap[station]; const gone = sta.mark === 'gone' || sta.mark === 'hit', alive = sta.mark === 'alive', low = sta.mark === 'low' || sta.mark === 'down', file = sta.chip === 'sheet', coin = sta.chip === 'coin', txt = sh(sta);
      const tw = txt.length * 6.9 + (gone || alive || low ? 40 : 24), right = tok[0] + tw + 30 < w, bx = right ? 18 : -18 - tw;
      const glyph = gone ? `<path d="M${bx + 11},-4 l8,8 m0,-8 l-8,8" style="stroke:var(--gone-text, var(--g-gone));stroke-width:2;fill:none;stroke-linecap:round"/>` : alive ? `<path d="M${bx + 10},0 l3.5,3.5 l6.5,-7" style="stroke:var(--g-ink);stroke-width:2;fill:none;stroke-linecap:round;stroke-linejoin:round"/>` : low ? `<path d="M${bx + 15},-5 v9 m-4,-4 l4,4 l4,-4" style="stroke:var(--g-ink);stroke-width:1.8;fill:none;stroke-linecap:round;stroke-linejoin:round"/>` : '';
      const one = (dx, dy, f) => `<ellipse cx="${dx}" cy="${dy + 3}" rx="11" ry="6" style="fill:var(--g-ink);opacity:.25"/><ellipse cx="${dx}" cy="${dy}" rx="11" ry="6" style="fill:${f};stroke:var(--g-paper);stroke-width:1.5"/><ellipse cx="${dx}" cy="${dy}" rx="5" ry="2.6" style="fill:none;stroke:var(--g-paper);stroke-width:1.1"/>`;
      const twin = sta.twin ? `<g transform="translate(-30 14)">${one(0, 0, 'var(--g-soft, #8a8178)')}<text x="0" y="22" text-anchor="middle" class="t-twin">random</text></g>` : '';
      const chip = coin ? one(0, 6, 'var(--g-gone)') + one(0, 0, 'var(--g-gone)') + one(0, -6, 'var(--g-gone)') : file ? `<path d="M-8,-11 h10 l6,6 v16 h-16z" style="fill:var(--g-gone);stroke:var(--g-paper);stroke-width:1.5"/><path d="M2,-11 v6 h6" style="fill:none;stroke:var(--g-paper);stroke-width:1.2"/><path d="M-4,0 h8 M-4,4 h8" style="stroke:var(--g-paper);stroke-width:1.2"/>`
        : `<ellipse cx="0" cy="3" rx="11" ry="6" style="fill:var(--g-ink);opacity:.25"/><ellipse cx="0" cy="0" rx="11" ry="6" style="fill:var(--g-gone);stroke:var(--g-paper);stroke-width:1.5"/><ellipse cx="0" cy="0" rx="5" ry="2.6" style="fill:none;stroke:var(--g-paper);stroke-width:1.1"/>`;
      const badge = gone || alive ? `<circle cx="17" cy="-12" r="10" style="fill:var(--g-card);stroke:${gone ? 'var(--g-gone)' : 'var(--g-line)'};stroke-width:1"/>${gone ? '<path d="M13,-16 l8,8 m0,-8 l-8,8" style="stroke:var(--gone-text, var(--g-gone));stroke-width:2;fill:none;stroke-linecap:round"/>' : '<path d="M12.5,-12 l3,3 l6,-6.5" style="stroke:var(--g-ink);stroke-width:2;fill:none;stroke-linecap:round;stroke-linejoin:round"/>'}` : '';
      g.push(`<g class="tok" style="translate:${f1(tok[0])}px ${f1(tok[1])}px">${twin}${chip}${!big ? badge : true ? `<rect x="${f1(bx)}" y="-13" width="${f1(tw)}" height="26" rx="13" style="fill:var(--g-card);stroke:${gone ? 'var(--g-gone)' : 'var(--g-line)'};stroke-width:1"/>${glyph}<text x="${f1(bx + (gone || alive || low ? 26 : 12))}" y="4.5" class="t-tok"${gone ? ' style="fill:var(--gone-text, var(--g-gone))"' : ''}>${esc(txt)}</text>` : ''}</g>`);
    }
    draw.tok = tok;
    const Z = [1, 1.6, 2.4][fr.zoom || 0], cxA = w / 2, cyA = h / 2;
    out.push(`<g class="asm${fr.fresh ? ' fresh' : ''}" transform="translate(${cxA + (fr.pan || [0, 0])[0]} ${cyA + (fr.pan || [0, 0])[1]}) scale(${Z}) translate(${-cxA} ${-cyA})">${g.join('')}</g>`);
    if (big && view === 'iso' && fr.e < .01 && !fr.zoom) out.push(inset(fr, built, sta));
    return `<svg viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" role="img" aria-label="${esc(G.sheet.alt)}">${out.join('')}</svg>`;
  }
  // ---------- the opening: this week's chart, empty. The build fills it (the inset at the top right keeps it in view) ----------
  const AGE_T = HOURS.map(hh => Math.log(hh) / Math.log(168)), TICKS = ['1 h', '6 h', '1 d', '3 d', '7 d'];
  const chartFrame = (x0, y0, x1, y1, gap) => ({ X: i => i < 0 ? x0 : x0 + gap + (x1 - x0 - gap) * AGE_T[i], Y: v => y0 + (1 - v) * (y1 - y0), x0, x1, y0, y1 });
  const ln = (a, b, c, d, cls) => `<line x1="${f1(a)}" y1="${f1(b)}" x2="${f1(c)}" y2="${f1(d)}" class="${cls}"/>`;
  const txt = (x, y, t, cls, anc = 'start') => `<text x="${f1(x)}" y="${f1(y)}" text-anchor="${anc}" class="${cls}">${esc(t)}</text>`;
  const curveD = C => { let d = `M${f1(C.X(-1))},${f1(C.Y(1))}`, v = 1; ROWS.forEach((r, i) => { if (r.survival == null || i > 4) return; d += `H${f1(C.X(i))}V${f1(C.Y(r.survival))}`; v = r.survival; }); return d + `H${f1(C.x1)}`; };
  const RC = (LL.lists.every((l) => l.avg != null) ? [...LL.lists].sort((a, b) => a.avg - b.avg) : [...LL.lists]).concat(LL.random ? [LL.random] : []), RX = (C, v) => C.x0 + (C.x1 - C.x0) * (Math.max(-.4, Math.min(.4, v)) + .4) / .8;
  function emptyChart(fr) {
    const { w, h } = fr, big = desk(), tx0 = big ? 64 : 16, nameW = big ? 250 : 18, L = tx0 + nameW, R = big ? 72 : 34, T = big ? 196 : 130, B = big ? 60 : 40, o = [];
    const C = { x0: L, x1: w - R }, rh = (h - T - B) / RC.length;
    o.push(txt(tx0, big ? 66 : 36, big ? G.sheet.chart.title : 'Each list, a day later', 't-ch'), txt(tx0, big ? 92 : 58, big ? `${G.sheet.chart.sub}, with the likely range.` : 'Price a day later, on average', 't-chs'));
    [-.4, -.2, 0, .2, .4].forEach(v => { o.push(ln(RX(C, v), T - 10, RX(C, v), h - B, v ? 'ch-grid' : 'ch-axis')); if (big || v !== -.2 && v !== .2) o.push(txt(RX(C, v), h - B + 20, v ? (v < 0 ? '−' : '+') + Math.abs(v * 100) + '%' : '0', 't-cht', 'middle')); });
    RC.forEach((l, i) => { const y = T + (i + .5) * rh; o.push(ln(C.x0, y, C.x1, y, 'ch-chk')); if (big) o.push(txt(tx0, y + 4, l.name, i === RC.length - 1 ? 't-chs' : 't-cht')); });
    o.push(txt((C.x0 + C.x1) / 2, T + rh * 2.2, G.sheet.chart.empty, 't-chi', 'middle'));
    draw.go = [tx0 + (big ? 2 : 0), big ? 108 : 70];
    return `<svg viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" role="img" aria-label="${esc(G.sheet.altEmpty)}">${o.join('')}</svg>`;
  }
  // the same report card, small, filling as the parts are placed: a dot per list once prices are checked, the ranges and the grey random band once the card stands
  function inset(fr, built, sta) {
    const W = 228, H = 132, x = fr.w - W - 14, y = 14, C = { x0: x + 14, x1: x + W - 14 }, top = y + 34, rh = (H - 58) / RC.length, o = [];
    o.push(`<rect x="${x}" y="${y}" width="${W}" height="${H}" rx="10" class="ins-bg"/>`, txt(x + 12, y + 22, 'The report card', 't-insh'));
    o.push(ln(RX(C, 0), top - 4, RX(C, 0), top + rh * RC.length, 'ch-axis'));
    const R0 = LL.random;
    if (built >= 6 && R0 && R0.lo != null) o.push(`<rect x="${f1(RX(C, R0.lo))}" y="${f1(top - 4)}" width="${f1(RX(C, R0.hi) - RX(C, R0.lo))}" height="${f1(rh * RC.length + 4)}" class="ins-band"/>`);
    RC.forEach((l, i) => { const yy = top + (i + .5) * rh, on = sta && sta.seg === 'list' && sta.n >= 5 && l.id === 'trending_pools';
      if (built >= 6 && l.lo != null) o.push(ln(RX(C, l.lo), yy, RX(C, l.hi), yy, 'ins-rng'));
      if (built >= 5 && l.avg != null) o.push(`<circle cx="${f1(RX(C, l.avg))}" cy="${f1(yy)}" r="${on ? 4 : 2.6}" class="${on ? 'ins-dot on' : 'ins-dot'}"/>`); });
    if (built < 5) o.push(txt((C.x0 + C.x1) / 2, top + rh * 3, 'Not drawn yet', 't-insi', 'middle'));
    if (built >= 6 && TRL && TRL.avg != null) o.push(txt(x + 12, y + H - 8, `Trending on Solana: ${sayChg(TRL.avg)}`, 't-inst'));
    return `<g class="inset" aria-hidden="true">${o.join('')}</g>`;
  }

  // ---------- on a phone: the parts top to bottom in the order of the build, each in its own form with its name beside it ----------
  const seqOn = fr => !desk() && fr.view === 'assembled';
  const SQ = { top: 10, rowH: n => PARTS[n - 1].id === 'launchpads' ? 92 : 78, sx: 15, dx: 30, dw: 100, tx: 142 };
  const seqHeight = step => { const b = STEPS[step].build; let hh = SQ.top * 2; PARTS.forEach(p => { if (p.n <= b) hh += SQ.rowH(p.n); }); return hh; };
  function drawSeq(fr, st, station, sta) {
    const { w } = fr, L = fr.layers, built = st.build, fresh = fr.fresh, rows = [], g = [], P0 = PROJ.iso;
    let y = SQ.top; PARTS.forEach(p => { if (p.n <= built) { const hh = SQ.rowH(p.n); rows.push({ p, y, h: hh, cy: y + hh / 2 }); y += hh; } });
    const tokRow = sta ? rows.find(r => r.p.n === sta.part) : null;
    // the path down the side: one token's way, top to bottom
    if (L.pipes && rows.length > 1) { const a = rows[0].cy, b = rows[rows.length - 1].cy, sp = [[SQ.sx, a], [SQ.sx, b]];
      g.push(pl(sp, 'pipe-c', ' style="stroke-width:7"'), pl(sp, 'pipe', ' style="stroke-width:4.5"'), pl(sp, 'pipe-f', ' style="stroke-width:1.4"'));
      rows.slice(1).forEach(r => g.push(`<path d="${chevron([SQ.sx, r.y - 6], [SQ.sx, r.y + 6], 3.4)}" class="pipe-a" style="stroke-width:1.5"/>`)); }
    rows.forEach(r => { const p = r.p, part = PT_SEQ[p.n - 1], b = part.bb, xs = [], ys = [], on = tokRow === r, sel = fr.sel === p.n;
      for (const X of [b[0], b[3]]) for (const Y of [b[1], b[4]]) for (const Z of [b[2], b[5]]) { const q = P0.p(X, Y, Z); xs.push(q[0]); ys.push(q[1]); }
      const x0 = Math.min(...xs), x1 = Math.max(...xs), y0 = Math.min(...ys), y1 = Math.max(...ys), k = Math.min(SQ.dw / (x1 - x0), (r.h - 14) / (y1 - y0), .72);
      const ox = SQ.dx + (SQ.dw - (x1 - x0) * k) / 2 - x0 * k, oy = r.y + (r.h - (y1 - y0) * k) / 2 - y0 * k;
      const P = { s: (X, Y, Z) => { const q = P0.p(X, Y, Z); return [ox + q[0] * k, oy + q[1] * k]; }, d: P0.d, v: P0.v, k, view: 'iso' };
      let o = `<rect x="26" y="${f1(r.y + 3)}" width="${f1(w - 30)}" height="${f1(r.h - 6)}" rx="10" class="seq-bg${on ? ' on' : ''}${sel ? ' sel' : ''}"/>`;
      if (L.parts) o += poly(shadowOf(part, P, 0), '', ' style="fill:var(--g-ink);opacity:.07"') + partSVG(part, P, Object.assign({}, fr, { e: 0 }));
      const ty = on && L.life ? r.cy - 10 : r.cy - 2;
      if (L.labels) o += txt(SQ.tx, ty, p.name, 't-seq') + txt(SQ.tx, ty + 18, p.line, 't-seqs');
      if (on && L.life) { const gone = sta.mark === 'gone' || sta.mark === 'hit', alive = sta.mark === 'alive', gx0 = SQ.tx, gy = ty + 36;
        const gl = gone ? `<path d="M${gx0 + 1},${gy - 9} l8,8 m0,-8 l-8,8" class="seq-x"/>` : alive ? `<path d="M${gx0},${gy - 5} l3.5,3.5 l6.5,-7" class="seq-v"/>` : '';
        o += gl + txt(gx0 + (gl ? 15 : 0), gy, sh(sta), 't-seqt' + (gone ? ' gone' : '')); }
      g.push(`<g class="pk${sel ? ' sel' : ''}${fresh && p.n === built ? ' rise' : ''}" data-pick="${p.n}" tabindex="0" role="button" aria-label="${esc(p.name)}, ${esc(G.kinds[p.kind].toLowerCase())}. Open its card">${o}</g>`); });
    let tok = null;
    if (L.life && tokRow) { tok = [SQ.sx, tokRow.cy]; const file = sta.chip === 'sheet';
      const coin = sta.chip === 'coin';
      g.push(`<g class="tok" style="translate:${f1(tok[0])}px ${f1(tok[1])}px">${coin ? [6, 0, -6].map(dy => `<ellipse cx="0" cy="${dy}" rx="10" ry="5.5" style="fill:var(--g-gone);stroke:var(--g-paper);stroke-width:1.5"/>`).join('') : file ? `<path d="M-7,-10 h9 l5,5 v15 h-14z" style="fill:var(--g-gone);stroke:var(--g-paper);stroke-width:1.5"/>` : `<ellipse cx="0" cy="0" rx="10" ry="10" style="fill:var(--g-gone);stroke:var(--g-paper);stroke-width:2"/><circle cx="0" cy="0" r="4" style="fill:none;stroke:var(--g-paper);stroke-width:1.3"/>`}</g>`); }
    draw.tok = tok;
    return `<svg viewBox="0 0 ${w} ${fr.h}" width="${w}" height="${fr.h}" role="img" aria-label="${esc(G.sheet.alt)}">${g.join('')}</svg>`;
  }
  // names: each to the outer side of its part, then nudged apart until none touch
  // Assembled on a desk: each name has its own place, measured on a 894 by 584 canvas. side -1 ends there, 1 starts there, 0 centred above, 2 on the part
  const SLOT = { 1: [540, 100, -1], 2: [440, 166, -1], 3: [586, 262, 1], 4: [771, 246, 1], 5: [552, 222, 1], 6: [760, 318, 1], 7: [74, 290, 0], 8: [288, 256, -1], 9: [338, 398, -1], 10: [622, 422, 1], 11: [358, 214, -1], 12: [700, 372, 1], 13: [392, 436, -1] };
  // Exploded and Plan on a desk have their own places too
  const ESLOT = null;
  const PSLOT = null;
  const SLOTS = { iso: SLOT, exp: ESLOT, top: PSLOT };
  function placeLabels(lab, w, h, view, slots) {
    if (slots) { const kx = w / 894, ky = h / 584; lab.forEach(l => { const q = slots[l.n]; l.side = q[2]; const x = q[0] * kx, y = q[1] * ky;
      l.x = q[2] < 0 ? x - l.w : q[2] > 0 && q[2] < 2 ? x : x - l.w / 2; l.y = q[2] === 2 ? y - 10 : y; }); return; }
    const cx = w / 2;
    lab.forEach(l => { l.side =  l.a[0] > cx ? 1 : -1; const dx = l.ball ? 6 : 16, dy = l.ball ? 24 : 30;
      l.x = l.side < 0 ? l.a[0] - dx - l.w : l.a[0] + dx; l.y = l.a[1] - dy; l.x = clampN(l.x, 6, w - l.w - 6); l.y = clampN(l.y, 6, h - l.h - 6); });
    const hit = (A, B) => A.x < B.x + B.w + 6 && B.x < A.x + A.w + 6 && A.y < B.y + B.h + 2 && B.y < A.y + A.h + 2;
    for (let it = 0; it < 60; it++) { let moved = false;
      lab.slice().sort((a, b) => a.y - b.y).forEach((A, i, arr) => arr.slice(i + 1).forEach(B => { if (hit(A, B)) { B.y = A.y + A.h + 3; moved = true; if (B.y > h - B.h - 4) { B.y = Math.max(4, A.y - B.h - 3); } } }));
      if (!moved) break; }
  }

  // ---------- the workspace ----------
  const GL = {
    assembled: '<svg viewBox="0 0 16 16"><path d="M8 1.5 14 5v6l-6 3.5L2 11V5z"/><path d="M2 5l6 3.5L14 5M8 8.5v6"/></svg>',
    exploded: '<svg viewBox="0 0 16 16"><path d="M8 1 13 3.8 8 6.6 3 3.8z"/><path d="M3 7.6 8 10.4l5-2.8M3 11.2 8 14l5-2.8"/></svg>',
    plan: '<svg viewBox="0 0 16 16"><rect x="2.5" y="2.5" width="11" height="11" rx="1"/><path d="M2.5 8h5v5.5M7.5 8V2.5"/></svg>',
    check: '<svg viewBox="0 0 12 12"><path d="m2.5 6 2.5 2.5 4.5-5"/></svg>', cross: '<svg viewBox="0 0 12 12"><path d="m3 3 6 6M9 3l-6 6"/></svg>', down: '<svg viewBox="0 0 12 12"><path d="M6 2v8M2.5 6.5 6 10l3.5-3.5"/></svg>',
  };
    // copy-lint-ignore: markup with tooltips, not a sentence
    const wrap = document.createElement('div'); wrap.innerHTML = `<section class="gx" aria-label="How ${APP} works, as a model">
      <div class="gx-card">
        <div class="gx-bar">
          <div class="seg views" role="group" aria-label="View">${G.views.map(v => `<button data-view="${v.key}" aria-pressed="false"${v.key === 'exploded' ? ' title="Pull apart or put back (key: x)" aria-keyshortcuts="x"' : ''}>${GL[v.key]}${v.phone ? `<span class="v-desk">${v.name}</span><span class="v-hand">${v.phone}</span>` : v.name}</button>`).join('')}</div>
          <span class="sp"></span>
          <button class="tb ic" data-act="layers" aria-pressed="false" aria-label="Layers" title="Layers">${GLYPH.layers}</button>
        </div>
        <div class="gx-canvas"><div class="lyr" role="group" aria-label="Layers" hidden></div><div class="cv"></div><button class="gx-go" data-go="build"><svg viewBox="0 0 16 16"><path d="M5 3v10l8-5z"/></svg>${esc(G.sheet.chart.go)}</button>
          <div class="zm" role="group" aria-label="Zoom"><button class="tb ic" data-act="zout" aria-label="Zoom out" title="Zoom out (key: minus)" aria-keyshortcuts="-">${GLYPH.minus}</button><button class="tb ic" data-act="zin" aria-label="Zoom in" title="Zoom in (key: plus)" aria-keyshortcuts="+">${GLYPH.plus}</button><button class="tb ic" data-act="fit" aria-label="Fit the model" title="Fit the model (key: 0)" aria-keyshortcuts="0">${GLYPH.fit}</button></div></div>
        <div class="gx-foot"><button class="tb ic play" data-act="play" aria-label="Play" title="Play or pause (key: Space)" aria-keyshortcuts="Space">${GLYPH.play}</button>
          <div class="gx-tl"><div class="gx-track" role="slider" tabindex="0" aria-label="The build, then three journeys, step by step" title="Step back or forward (keys: Left, Right)" aria-keyshortcuts="ArrowLeft ArrowRight" aria-valuemin="0" aria-valuemax="${MAX}"></div><div class="gx-now"><span class="now"></span><span class="att">${esc(data.attribution)}</span></div></div></div>
      </div>
      <aside class="gsheet" aria-live="polite" aria-label="Detail"></aside>
    </section>`;
  $('[data-gx-host]').append(...wrap.childNodes);
  const gx = $('.gx'), canvas = $('.gx-canvas', gx), cv = $('.cv', canvas), lyr = $('.lyr', canvas), track = $('.gx-track', gx), sheet = $('.gsheet', gx);
  cv.style.cssText = 'position:absolute;inset:0';

  function frame() { return { w: canvas.clientWidth || 900, h: canvas.clientHeight || 560, view: s.view, step: s.step, e: s.e, zoom: s.zoom, pan: s.pan, layers: s.layers, sel: s.sel }; }
  function drawCanvas(moveTok) {
    const seq = !desk() && s.view === 'assembled' && s.step > 0;
    canvas.toggleAttribute('data-seq', seq); canvas.toggleAttribute('data-empty', s.step === 0);
    canvas.style.height = seq ? seqHeight(s.step) + 'px' : '';
    const fr = frame(); fr.fresh = !reduced() && moveTok && s.step === prevStep + 1 && s.step <= BUILT && s.step > 0;
    draw.go = null; cv.innerHTML = drawScene(fr);
    canvas.dataset.view = s.view;
    const go = $('.gx-go', canvas); if (draw.go) { go.style.left = draw.go[0] + 'px'; go.style.top = draw.go[1] + 'px'; }
    const tk = $('.tok', cv);
    if (tk && prevTok && draw.tok && !reduced() && moveTok && (prevTok[0] !== draw.tok[0] || prevTok[1] !== draw.tok[1])) { const to = tk.style.translate; tk.style.transition = 'none'; tk.style.translate = `${prevTok[0]}px ${prevTok[1]}px`; tk.getBoundingClientRect(); tk.style.transition = ''; tk.style.translate = to; }
    prevTok = draw.tok;
    // on a phone, keep the moving token (or the part just placed) in view, above the sticky scrubber
    if (seq && moveTok) { const ty = draw.tok ? draw.tok[1] : s.step <= BUILT ? seqHeight(s.step) - 50 : null;
      if (ty != null) { const r = canvas.getBoundingClientRect(), y = r.top + ty, foot = $('.gx-foot', gx).offsetHeight;
        if (y < 80 || y > innerHeight - foot - 40) scrollTo({ top: scrollY + y - innerHeight / 2, behavior: reduced() ? 'auto' : 'smooth' }); } }
  }
  function draw() { }
  function paint(o = {}) {
    drawCanvas(!o.still);
    $$('[data-view]', gx).forEach(b => b.setAttribute('aria-pressed', b.dataset.view === s.view));
    $('[data-act=layers]', gx).setAttribute('aria-pressed', s.layersOpen);
    $('[data-act=zin]', gx).setAttribute('aria-disabled', s.zoom >= 2); $('[data-act=zout]', gx).setAttribute('aria-disabled', s.zoom <= 0);
    const pb = $('[data-act=play]', gx); pb.innerHTML = GLYPH[s.playing ? 'pause' : 'play']; pb.setAttribute('aria-label', s.playing ? 'Pause' : 'Play'); pb.title = s.playing ? 'Pause' : 'Play';
    layersUI(); trackUI(); sheetUI(o); $('.gx-go', gx).hidden = s.step !== 0 || s.playing;
    const st = STEPS[s.step];
    $('.now', gx).innerHTML = st.station != null ? (q => `<b>${esc(q.seg)}</b> · stop ${q.k} of ${q.of}: ${esc(st.name)}`)(stopOf(st.station)) : st.build ? `<b>The build</b> · part ${st.build} of ${NP}: ${esc(st.name)}` : `<b>Sheet</b> · step 0 of ${MAX}`;
    belowSync(); prevStep = s.step;
    const u = new URLSearchParams(location.search); u.set('view', s.view); u.set('step', s.step); u.delete('draw'); u.delete('play'); u.delete('explode'); u.delete('stage');
    if (s.sel) u.set('detail', s.sel); else u.delete('detail'); if (s.zoom) u.set('zoom', s.zoom); else u.delete('zoom');
    if (!o.first) data.setUrl(location.pathname + '?' + u + location.hash);
  }
  function layersUI() {
    lyr.hidden = !s.layersOpen;
    lyr.innerHTML = `<h3>Layers</h3>` + LAYERS.map(([k, n]) => { const off = k === 'life' && STEPS[s.step].station == null; return `<button role="switch" aria-checked="${s.layers[k]}" data-l="${k}"${off ? ' aria-disabled="true" title="Shown while one token travels"' : ''}>${n}<i></i></button>`; }).join('');
  }
  function trackUI() {
    track.innerHTML = SEGS.map(g2 => { const n = g2.b - g2.a + 1, on = s.step >= g2.a && s.step <= g2.b, fl = s.step > g2.b ? 1 : s.step < g2.a ? 0 : (s.step - g2.a + 1) / n;
      return `<div class="sg${on ? ' on' : ''}" style="flex:${g2.a === 0 ? 2.4 : n} 1 0" data-a="${g2.a}" data-b="${g2.b}"><span class="fl" style="width:${fl * 100}%"></span><b>${desk() ? esc(g2.name) : on && g2.a ? esc(g2.short || (g2.a === 1 ? 'Build' : g2.name)) : ''}</b>${Array.from({ length: n - 1 }, (_, k) => `<span class="tk" style="left:${(k + 1) / n * 100}%"></span>`).join('')}</div>`; }).join('') + '<span class="kn"></span>';
    const sg = $$('.sg', track).find(e => s.step >= +e.dataset.a && s.step <= +e.dataset.b), a = +sg.dataset.a, b = +sg.dataset.b;
    $('.kn', track).style.left = (sg.offsetLeft + sg.offsetWidth * (s.step - a + .5) / (b - a + 1)) + 'px';
    track.setAttribute('aria-valuenow', s.step); track.setAttribute('aria-valuetext', STEPS[s.step].name);
  }
  // ---------- the detail sheet ----------
  const stateChip = t => t.mark === 'gone' ? `<span class="state gone">${GL.cross}Gone</span>` : t.mark === 'hit' ? `<span class="state gone">${GL.cross}Warning sign hit</span>` : t.mark === 'down' ? `<span class="state">${GL.down}Down</span>` : t.mark === 'alive' ? `<span class="state">${GL.check}${t.seg === 'narr' ? 'None hit' : 'Still trading'}</span>` : '';
  const kindTag = p => `<span class="kind k-${p.kind}">${esc(G.kinds[p.kind])}</span>`;
  const whereLink = p => `<a class="btn2 go" href="${p.where.href}">${esc(p.where.action)}<svg viewBox="0 0 16 16"><path d="M6 3.5 10.5 8 6 12.5" style="fill:none;stroke:currentColor;stroke-width:1.8;stroke-linecap:round;stroke-linejoin:round"/></svg></a>`;
  function partSheet(p, kick) {
    return `<p class="kick"><span class="bn">${p.n}</span>${kick || kindTag(p)}</p><h2>${esc(p.name)}</h2><p class="lbl">${esc(p.line)}</p><p class="does">${termify(p.means)}</p>
      <h3>Where you meet it</h3><p class="where">${esc(p.where.page)}</p>${whereLink(p)}
      ${fill(p.example) ? `<h3>Right now</h3><p class="ex">${esc(fill(p.example))}</p>` : ''}<p class="att">${esc(data.attribution)}. ${esc(LIVE.mode_line || '')}</p>
      <div class="nav"><button class="btn2 q" data-go="part" data-n="${p.n === 1 ? NP : p.n - 1}">Previous part</button><button class="btn2 q" data-go="part" data-n="${p.n === NP ? 1 : p.n + 1}">Next part</button></div>`;
  }
  function buildSheet(st) {
    const p = PARTS[st.part - 1];
    return `<p class="kick"><span class="bn">${p.n}</span>Part ${p.n} of ${NP} placed · ${esc(G.kinds[p.kind])}</p><h2>${esc(p.name)}</h2><p class="lbl">${esc(p.line)}</p><p class="does">${esc(p.means)}</p>
      <h3>Where you meet it</h3>${whereLink(p)}
      <div class="nav"><button class="btn2 q" data-go="step" data-n="${st.build - 1}">Back</button><button class="btn2" data-go="step" data-n="${st.build + 1}">${st.build === NP ? 'Follow a token on a list' : 'Next part'}</button></div>`;
  }
  function stationSheet(i) {
    const t = G.stations[i], p = PARTS[t.part - 1];
    const q = stopOf(i);
    // copy-lint-ignore: markup, not a sentence
    return `<p class="kick">${esc(q.seg)} · stop ${q.k} of ${q.of}</p><h2>${esc(t.state)}</h2>${t.mark ? `<p style="margin:2px 0 12px">${stateChip(t)}</p>` : ''}<p class="does">${termify(fill(t.means) || t.means0 || '')}</p>
      <h3>Where it is</h3><div class="parts"><button data-go="part" data-n="${p.n}"><span class="bn">${p.n}</span>${esc(p.name)}<small>${esc(G.kinds[p.kind])}</small></button></div>
      <p class="att" style="margin-top:10px">${t.seg === 'list' ? 'One example token; the average is the report card\'s.' : t.seg === 'launch' ? 'One example token; the shares are this week\'s.' : 'One example narrative.'} ${esc(G.attribution)}.</p>
      <div class="nav"><button class="btn2 q" data-go="step" data-n="${LIFE0 + i - 1}">Back</button><button class="btn2${i === NS - 1 ? ' q' : ''}" data-go="step" data-n="${i === NS - 1 ? 0 : LIFE0 + i + 1}">${i === NS - 1 ? 'Build it again' : G.stations[i + 1].seg !== t.seg ? 'Next: ' + SEGN[G.stations[i + 1].seg].toLowerCase() : 'Next stop'}</button></div>`;
  }
  function overview(st) {
    if (!st.build) return `<p class="kick">How ${APP} works</p><h2>What you will see</h2><ol class="steps">${G.start.map(l => `<li>${esc(l)}</li>`).join('')}</ol>`;
    const v = G.views.find(q => q.key === s.view), kinds = ['source', 'working', 'kept', 'get', 'seal', 'bring'];
    return `<p class="kick">How ${APP} works</p><h2>${esc(v.name)}</h2><p class="does">${esc(G.sheet.done)}</p>
      <div class="nav first"><button class="btn2" data-go="launch"><svg viewBox="0 0 16 16"><path d="M5 3v10l8-5z"/></svg>Follow a token on a list</button></div>
      ${kinds.map(k => `<h3>${esc(G.kinds[k])}</h3><div class="parts">${PARTS.filter(p => p.kind === k).map(p => `<button data-go="part" data-n="${p.n}"><span class="bn">${p.n}</span>${esc(p.name)}</button>`).join('')}</div>`).join('')}`;
  }
  let lastSheet = '';
  function sheetUI(o) {
    const st = STEPS[s.step], body = s.sel ? partSheet(PARTS[s.sel - 1]) : st.station != null ? stationSheet(st.station) : st.part && st.build < BUILT ? buildSheet(st) : overview(st);
    const html = `<div class="grab"><button data-go="close">Close</button></div>` + body;
    if (html !== lastSheet) { sheet.innerHTML = html; lastSheet = html; sheet.classList.remove('swap'); if (!reduced() && !o.first) { void sheet.offsetWidth; sheet.classList.add('swap'); } }
    sheet.classList.toggle('open', s.sheetOpen && !desk());
  }

  // ---------- moving ----------
  function go(n, user) { n = clampN(n, 0, MAX); if (user) stop(); if (n === s.step) return; s.step = n; s.sel = null; }
  function stop() { s.playing = false; clearTimeout(timer); timer = null; }
  // Play builds to the end of the build, then, pressed again, follows the token to the end
  function play() { if (s.playing) { stop(); return; } if (s.step >= MAX) { s.step = 0; prevStep = 0; s.sel = null; } const end = s.step < BUILT ? BUILT : MAX; if (s.step === BUILT) { go(LIFE0); }
    s.playing = true; const tick = () => { if (s.step >= end) { stop(); paint({ still: true }); return; } go(s.step + 1); paint(); timer = setTimeout(tick, s.step < BUILT ? (reduced() ? 1200 : 750) : (reduced() ? 1600 : 1400)); };
    timer = setTimeout(tick, 350); }
  function setView(v) {
    const was = s.view; s.view = v; s.pan = [0, 0]; const to = v === 'exploded' ? 1 : 0; cancelAnimationFrame(anim);
    if (reduced() || v === 'plan' || was === 'plan') { s.e = to; paint({ still: true }); return; }
    const from = s.e, t0 = performance.now(), D0 = 520, ease = x => x < .5 ? 2 * x * x : 1 - Math.pow(-2 * x + 2, 2) / 2;
    paint({ still: true }); s.view = v;
    const tick = now => { const k = Math.min(1, (now - t0) / D0); s.e = from + (to - from) * ease(k); drawCanvas(false); if (k < 1) anim = requestAnimationFrame(tick); else paint({ still: true }); };
    anim = requestAnimationFrame(tick);
  }
  gx.addEventListener('click', e => {
    const b = e.target.closest('button'), pk = e.target.closest('[data-pick]');
    if (b && b.dataset.view) { if (s.step < BUILT) { stop(); s.step = BUILT; prevStep = BUILT; } setView(b.dataset.view); return; }
    if (b && b.dataset.l) { if (b.getAttribute('aria-disabled')) return; s.layers[b.dataset.l] = !s.layers[b.dataset.l]; paint({ still: true }); return; }
    if (b && b.dataset.act) { const a = b.dataset.act; if (b.getAttribute('aria-disabled') === 'true') return;
      if (a === 'layers') s.layersOpen = !s.layersOpen; if (a === 'zin') s.zoom = Math.min(2, s.zoom + 1); if (a === 'zout') { s.zoom = Math.max(0, s.zoom - 1); if (!s.zoom) s.pan = [0, 0]; } if (a === 'fit') { s.zoom = 0; s.pan = [0, 0]; }
      if (a === 'play') { play(); paint(); return; } paint({ still: true }); return; }
    if (b && b.dataset.go) { const g2 = b.dataset.go;
      if (g2 === 'close') { s.sheetOpen = false; s.sel = null; sheet.classList.remove('open'); paint({ still: true }); return; }
      if (g2 === 'part') { s.sel = +b.dataset.n; s.sheetOpen = true; stop(); paint({ still: true }); return; }
      if (g2 === 'step') { go(+b.dataset.n, true); s.sheetOpen = true; paint(); return; }
      if (g2 === 'launch') { stop(); s.sel = null; go(LIFE0); s.sheetOpen = true; paint(); return; }
      if (g2 === 'build') { stop(); s.sel = null; s.step = 0; prevStep = 0; play(); paint(); return; } }
    if (pk && !dragged) { s.sel = +pk.dataset.pick; s.sheetOpen = true; stop(); paint({ still: true }); }
  });
  canvas.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { const pk = e.target.closest('[data-pick]'); if (pk) { e.preventDefault(); e.stopPropagation(); s.sel = +pk.dataset.pick; s.sheetOpen = true; paint({ still: true }); } } });
  let drag = null, dragged = false;
  canvas.addEventListener('pointerdown', e => { dragged = false; if (s.zoom) drag = { x: e.clientX, y: e.clientY, p: s.pan.slice() }; });
  on(window, 'pointermove', e => { if (!drag) return; const dx = e.clientX - drag.x, dy = e.clientY - drag.y; if (Math.abs(dx) + Math.abs(dy) > 4) dragged = true; if (dragged) { s.pan = [drag.p[0] + dx, drag.p[1] + dy]; const a = $('.asm', cv); if (a) { const fr = frame(); a.setAttribute('transform', `translate(${fr.w / 2 + s.pan[0]} ${fr.h / 2 + s.pan[1]}) scale(${[1, 1.6, 2.4][s.zoom]}) translate(${-fr.w / 2} ${-fr.h / 2})`); } } });
  on(window, 'pointerup', () => { drag = null; setTimeout(() => { dragged = false; }, 0); });
  (function () { let dn = false; const at = e => { const r = track.getBoundingClientRect(), x = e.clientX - r.left, sg = $$('.sg', track).find(el => x >= el.offsetLeft - 2 && x <= el.offsetLeft + el.offsetWidth + 2) || (x < 0 ? $('.sg', track) : $$('.sg', track).pop()), a = +sg.dataset.a, b = +sg.dataset.b; return clampN(a + Math.floor((x - sg.offsetLeft) / sg.offsetWidth * (b - a + 1)), a, b); };
    track.addEventListener('pointerdown', e => { dn = true; track.setPointerCapture(e.pointerId); go(at(e), true); paint(); });
    track.addEventListener('pointermove', e => { if (!dn) return; const n = at(e); if (n !== s.step) { go(n, true); paint(); } });
    track.addEventListener('pointerup', () => { dn = false; });
    track.addEventListener('keydown', e => { if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') { e.preventDefault(); e.stopPropagation(); go(s.step + (e.key === 'ArrowRight' ? 1 : -1), true); paint(); } if (e.key === 'Home') { go(0, true); paint(); } if (e.key === 'End') { go(MAX, true); paint(); } }); })();
  on(window, 'keydown', e => {
    if (e.target.matches('input, textarea, select') || e.metaKey || e.ctrlKey || e.altKey) return;
    if (e.target.closest && e.target.closest('.seg')) return;
    if (e.key === 'ArrowRight') { go(s.step + 1, true); paint(); } else if (e.key === 'ArrowLeft') { go(s.step - 1, true); paint(); }
    else if (e.key === ' ' && !e.target.closest('button, a, [data-pick]')) { e.preventDefault(); play(); paint(); }
    else if ((e.key === 'x' || e.key === 'X') && s.step >= BUILT) setView(s.view === 'exploded' ? 'assembled' : 'exploded');
    else if (e.key === '+' || e.key === '=') { s.zoom = Math.min(2, s.zoom + 1); paint({ still: true }); } else if (e.key === '-') { s.zoom = Math.max(0, s.zoom - 1); if (!s.zoom) s.pan = [0, 0]; paint({ still: true }); } else if (e.key === '0') { s.zoom = 0; s.pan = [0, 0]; paint({ still: true }); }
    else if (e.key === 'Escape' && (s.sel || s.sheetOpen)) { s.sel = null; s.sheetOpen = false; paint({ still: true }); }
  });
  let rz; on(window, 'resize', () => { clearTimeout(rz); rz = setTimeout(() => { if (!desk()) s.layersOpen = false; paint({ still: true }); stills(); }, 100); });

  // ---------- under the workspace: almost no words ----------
    const GLOSS = {}; G.words.forEach(g2 => g2[1].forEach(wd => { GLOSS[slug(wd[0])] = wd; }));
    // A dotted word opens its meaning in place. Only the first use of each term in a passage is dotted.
  function termify(text) {
    let out = esc(text); const done = new Set();
    G.dotted.forEach(([w, k]) => { if (done.has(k) || !GLOSS[k]) return; const we = w.replace(/[.*+?^$()|[\]\\]/g, '\\$&'), re = new RegExp('(?<![\\w$])(' + we + ')(?![\\w])', 'i');
      if (re.test(out)) { done.add(k); out = out.replace(re, `<button type="button" class="term" data-term="${k}" aria-expanded="false">$1</button>`); } });
    return out;
  }
  const below = $('.gbelow');
  const dlg = $('#words', below), pop = $('.tpop', below);
  function openWords(k) { if (k && !GLOSS[k] && G.wordAlias[k]) k = G.wordAlias[k]; pop.hidden = true; if (!dlg.open) dlg.showModal(); $$('dt', dlg).forEach(d => d.classList.toggle('hit', d.id === 'term-' + k)); const t = k && $('#term-' + k, dlg); if (t) t.scrollIntoView({ block: 'center' }); }
  let popFor = null;
  function openTerm(btn) {
    if (popFor === btn && !pop.hidden) { closeTerm(); return; }
    const wd = GLOSS[btn.dataset.term]; $('b', pop).textContent = wd[0]; $('span', pop).textContent = wd[1]; $('[data-words]', pop).dataset.k = btn.dataset.term;
    pop.hidden = false; if (popFor) popFor.setAttribute('aria-expanded', 'false'); popFor = btn; btn.setAttribute('aria-expanded', 'true');
    const r = btn.getBoundingClientRect(), w = Math.min(300, innerWidth - 24); pop.style.width = w + 'px';
    pop.style.left = Math.max(12, Math.min(innerWidth - w - 12, r.left)) + scrollX + 'px'; pop.style.top = r.bottom + scrollY + 6 + 'px';
  }
  function closeTerm() { pop.hidden = true; if (popFor) { popFor.setAttribute('aria-expanded', 'false'); popFor.focus({ preventScroll: true }); } popFor = null; }
  on(document, 'click', e => {
    const t = e.target.closest('.term'), w = e.target.closest('[data-words]');
    if (t) { e.stopPropagation(); openTerm(t); return; }
    if (w) { openWords(w.dataset.k); return; }
    if (e.target.closest('[data-wclose]')) { dlg.close(); return; }
    if (!pop.hidden && !e.target.closest('.tpop')) closeTerm();
  }, true);
  on(document, 'keydown', e => { if (e.key === 'Escape' && !pop.hidden) { e.stopImmediatePropagation(); closeTerm(); } }, true);
  dlg.addEventListener('click', e => { if (e.target === dlg) dlg.close(); });
  const hashTerm = () => { const h = location.hash.slice(1); if (h === 'words') openWords(); else if (h.startsWith('term-')) openWords(h.slice(5)); };
  on(window, 'hashchange', hashTerm);
  dlg.addEventListener('close', () => { if (/^#(words|term-)/.test(location.hash)) data.setUrl(location.pathname + location.search); });
  function stills() { $$('[data-sv]', below).forEach(el => { const v = el.dataset.sv, w = el.clientWidth || 300, h = el.clientHeight || 190;
    el.innerHTML = drawScene({ w, h, view: v, step: BUILT, e: v === 'exploded' ? 1 : 0, zoom: 0, pan: [0, 0], layers: Object.fromEntries(LAYERS.map(l => [l[0], true])), sel: null, mini: true }); }); }
  below.addEventListener('click', e => {
    const sv = e.target.closest('[data-still]'), pr = e.target.closest('[data-part]'), st = e.target.closest('[data-step]'), s2 = e.target.closest('[data-sel2]');
    if (!sv && !pr && !st && !s2) return; stop();
    if (sv) { s.view = sv.dataset.still; s.e = s.view === 'exploded' ? 1 : 0; s.sel = null; if (s.step < BUILT) s.step = BUILT; prevStep = s.step; }
    if (st) { s.step = +st.dataset.step; s.sel = null; prevStep = s.step; }
    if (pr || s2) { s.sel = +(pr ? pr.dataset.part : s2.dataset.sel2); s.sheetOpen = true; }
    paint({ still: true }); gx.scrollIntoView({ behavior: reduced() ? 'auto' : 'smooth', block: 'start' });
  });
  function belowSync() { $$('tr[data-part]', below).forEach(r => r.setAttribute('aria-selected', +r.dataset.part === s.sel)); $$('tr[data-step]', below).forEach(r => r.setAttribute('aria-selected', +r.dataset.step === s.step)); $$('[data-still]', below).forEach(b => b.setAttribute('aria-current', b.dataset.still === s.view)); }

  paint({ first: true, still: true });
  stills(); hashTerm();
  if (Q.get('play') === '1') { play(); paint(); }
  return () => { stop(); clearTimeout(rz); cancelAnimationFrame(anim); offs.forEach((f) => f()); if (dlg.open) dlg.close(); };
}
