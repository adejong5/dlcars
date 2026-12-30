// oldcheck: does an old browser lay Duotronic LCARS out as a current one does?
//
// It builds the server and serves examples/site.yaml at each screen size in
// OLDCHECK_SIZES, its pages set to that size; or, with OLDCHECK_URL, checks
// a server you started (its pages at their own sizes). Every page, and the
// Core's tabs at a few window sizes, is rendered in a current Chromium and
// in each old one (browsers.mjs), and every element's box is compared. Both
// browsers get the same bytes: a proxy records each response the first time
// and replays it, and holds the live stream open without events, so mock
// data can't change between the two renders.
//
// Inline boxes are left out: they are runs of text, whose size is how each
// version rounds glyph metrics (Chrome 103 makes a monospace run 1px taller
// than current Chrome, and long runs differ in width by a pixel or two);
// what they're laid out in is compared. A difference over
// OLDCHECK_TOLERANCE px (default 2: text-sized boxes may round apart) fails
// the check. Only
// where the layouts first diverge is reported (an element whose parent
// matches), or every moved element with OLDCHECK_VERBOSE=1; screenshots of
// failing cases, and a diff image, go to out/.
//
// On each dashboard page it also compares the columns' row width with the
// one the server reckons (data-row, site.ColumnsWidth), which check uses to
// warn about columns that wrap, and the frame's sidebar's height with the
// server's (data-side, site.SidebarHeight), which caps its buttons: a
// change to the frame's sizes must be made in internal/site/layout.go too.
import http from 'http';
import { spawn, execFileSync } from 'child_process';
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync, rmSync } from 'fs';
import { tmpdir } from 'os';
import { join } from 'path';
import { PNG } from 'pngjs';
import { chromium } from 'playwright';
import { browsers, executable, here } from './browsers.mjs';
import { launch } from './cdp.mjs';
import { track, trackDir } from './children.mjs';

const root = join(here, '..', '..');
const tolerance = Number(process.env.OLDCHECK_TOLERANCE || 2);
const verbose = !!process.env.OLDCHECK_VERBOSE; // report every moved element
const sizes = (process.env.OLDCHECK_SIZES || '1920x1080,1366x768,1024x600,800x480').split(',');
const corePaths = ['/', '/_/pages', '/_/components', '/_/consoles'];
const coreWindows = ['1920x1080', '1366x768', '390x844'];
const serverPort = 8094;
const proxyPort = 8098;
const out = join(here, 'out');

// ── the recording proxy ────────────────────────────────────────────────
function startProxy(upstream) {
  const cache = new Map();
  const streams = new Set();
  const server = http.createServer((req, res) => {
    if (req.url.indexOf('/_/sse') >= 0) {
      res.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-cache' });
      res.write(': held open by oldcheck\n\n');
      streams.add(res);
      return;
    }
    const hit = req.method === 'GET' && cache.get(req.url);
    if (hit) {
      res.writeHead(hit.status, hit.headers);
      res.end(hit.body);
      return;
    }
    // Only paths are forwarded, to the upstream's host: an absolute URL in
    // the request line is refused, not followed.
    if (req.url[0] !== '/' || req.url[1] === '/') {
      res.writeHead(400);
      res.end('oldcheck forwards paths only');
      return;
    }
    const to = new URL(upstream);
    const fwd = http.request({
      protocol: to.protocol, hostname: to.hostname, port: to.port, path: req.url,
      method: req.method, headers: { ...req.headers, host: to.host },
    }, (up) => {
      const chunks = [];
      up.on('data', (c) => chunks.push(c));
      up.on('end', () => {
        const entry = { status: up.statusCode, headers: up.headers, body: Buffer.concat(chunks) };
        if (req.method === 'GET') cache.set(req.url, entry);
        res.writeHead(entry.status, entry.headers);
        res.end(entry.body);
      });
    });
    fwd.on('error', (e) => { res.writeHead(502); res.end(String(e)); });
    req.pipe(fwd);
  });
  return new Promise((resolve) => server.listen(proxyPort, '127.0.0.1', () => resolve({
    base: `http://127.0.0.1:${proxyPort}`,
    close: () => new Promise((r) => { for (const s of streams) s.destroy(); server.close(r); server.closeAllConnections(); }),
  })));
}

// ── the server under test ──────────────────────────────────────────────
function buildServer(dir) {
  const bin = join(dir, 'dlcars');
  execFileSync('go', ['build', '-o', bin, './cmd/dlcars'], { cwd: root, stdio: 'inherit' });
  return bin;
}

async function startServer(bin, dir, size) {
  // Each page set to this screen size; run from an empty folder so no .env
  // is read.
  const site = readFileSync(join(root, 'examples', 'site.yaml'), 'utf8')
    .replace(/^ {4}screen: .*\n/gm, '')
    .replace(/^( {2}- slug: \S+)$/gm, `$1\n    screen: ${size}`);
  const file = join(dir, `site-${size}.yaml`);
  writeFileSync(file, site);
  const proc = track(spawn(bin, [], {
    cwd: dir, stdio: 'ignore',
    env: { PATH: process.env.PATH, HOME: dir, MOCK: 'true', PAIRING: 'false', PORT: String(serverPort), SITE: file },
  }));
  for (let i = 0; i < 100; i++) {
    try {
      if ((await fetch(`http://127.0.0.1:${serverPort}/healthz`)).ok) return proc;
    } catch { /* not up yet */ }
    await new Promise((r) => setTimeout(r, 100));
  }
  proc.kill();
  throw new Error('the server did not start');
}

// pagesOf reads each page's address and screen size from the Pages tab.
async function pagesOf(base) {
  const html = await (await fetch(`${base}/_/pages`)).text();
  const re = /<td><a href="([^"]+)">[^<]*<\/a><\/td>[\s\S]*?<td>(\d+)x(\d+)<\/td>/g;
  const pages = [];
  for (let m; (m = re.exec(html));) pages.push({ path: '/' + m[1].replace(/^\.?\//, ''), w: +m[2], h: +m[3] });
  if (!pages.length) throw new Error(`${base}/_/pages lists no pages`);
  return pages;
}

// ── layout capture and comparison ──────────────────────────────────────
// Every element's box (inline ones and SVG internals aside: charts are drawn
// by the server),
// with its path and the index of its nearest listed ancestor.
const capture = `(function () {
  var list = [], index = new Map();
  var all = document.body.getElementsByTagName('*');
  function name(e) {
    var n = e.tagName.toLowerCase();
    if (e.id) return n + '#' + e.id;
    var c = typeof e.className === 'string' ? e.className.trim().split(/\\s+/).slice(0, 2).join('.') : '';
    return c ? n + '.' + c : n;
  }
  for (var i = 0; i < all.length; i++) {
    var e = all[i];
    if (e.tagName === 'SCRIPT' || e.tagName === 'STYLE' || e.ownerSVGElement) continue;
    if (getComputedStyle(e).display === 'inline') continue;
    var p = e.parentElement, parent = -1, path = name(e);
    while (p && p !== document.body) {
      if (parent < 0 && index.has(p)) parent = index.get(p);
      p = p.parentElement;
    }
    var q = e.parentElement, depth = 0;
    while (q && q !== document.body && depth < 3) { path = name(q) + ' > ' + path; q = q.parentElement; depth++; }
    var r = e.getBoundingClientRect();
    index.set(e, list.length);
    list.push({ path: path, parent: parent, box: [r.left, r.top, r.width, r.height].map(function (v) { return Math.round(v * 100) / 100; }) });
  }
  return list;
})()`;

function compare(modern, old) {
  if (modern.length !== old.length || modern.some((m, i) => m.path !== old[i].path)) {
    return { dom: `the pages differ: ${modern.length} elements in the current browser, ${old.length} in the old` };
  }
  const differs = modern.map((m, i) => m.box.some((v, k) => Math.abs(v - old[i].box[k]) > tolerance));
  const roots = [];
  modern.forEach((m, i) => {
    if (differs[i] && (verbose || m.parent < 0 || !differs[m.parent])) roots.push({ path: m.path, modern: m.box, old: old[i].box });
  });
  return { count: differs.filter(Boolean).length, roots };
}

function pixelDiff(a, b, file) {
  const A = PNG.sync.read(a), B = PNG.sync.read(b);
  if (A.width !== B.width || A.height !== B.height) return 1;
  const w = A.width, h = A.height;
  const side = new PNG({ width: w * 3, height: h });
  let n = 0;
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      const i = (y * w + x) * 4;
      const d = Math.abs(A.data[i] - B.data[i]) + Math.abs(A.data[i + 1] - B.data[i + 1]) + Math.abs(A.data[i + 2] - B.data[i + 2]);
      if (d > 48) n++;
      for (const [img, col] of [[A, 0], [B, 1]]) {
        const o = (y * w * 3 + col * w + x) * 4;
        side.data[o] = img.data[i]; side.data[o + 1] = img.data[i + 1]; side.data[o + 2] = img.data[i + 2]; side.data[o + 3] = 255;
      }
      const o = (y * w * 3 + 2 * w + x) * 4;
      side.data[o] = d > 48 ? 255 : A.data[i] / 4; side.data[o + 1] = d > 48 ? 0 : A.data[i + 1] / 4;
      side.data[o + 2] = d > 48 ? 0 : A.data[i + 2] / 4; side.data[o + 3] = 255;
    }
  }
  if (file) writeFileSync(file, PNG.sync.write(side));
  return n / (w * h);
}

// ── main ───────────────────────────────────────────────────────────────
const fmt = (b) => `${b[0]},${b[1]} ${b[2]}×${b[3]}`;
rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });

const current = await launch(chromium.executablePath());
const olds = [];
for (const b of browsers) olds.push({ name: b.name, page: await launch(executable(b)) });
console.log(`current: Chromium ${current.version}; old: ${olds.map((o) => `${o.name} (${o.page.version})`).join(', ')}`);

// rowWidth is a dashboard's row of columns: its width in the browser (not
// scaled), the server's (data-row), and whether the frame's sidebar is
// narrower than --bar-width, which it is when the content's least width
// needs the room: the row is then wider than the stylesheets' sizes add up
// to, and the server's reckoning only the least it can be.
const rowWidth = `(function () {
  var e = document.querySelector('.dash-cols[data-row]');
  var sb = document.querySelector('.frame .sidebar');
  if (!e || !sb) return null;
  var bar = parseFloat(getComputedStyle(sb).getPropertyValue('--bar-width'));
  return [e.offsetWidth, parseFloat(e.getAttribute('data-row')), sb.offsetWidth < bar - 0.5];
})()`;

// sideHeight is the frame's sidebar between the elbow and the closing
// block: its height in the browser, the server's (data-side), which sets
// how many buttons the site file may put there, and whether the upper elbow
// is taller than its blocks' least heights, which it is when the banner or
// quick controls need the room (on a narrow screen, or when the quick
// controls wrap): the sidebar is then shorter than the stylesheets' sizes
// add up to, and the server's reckoning only the most it can be.
const sideHeight = `(function () {
  var e = document.querySelector('.dash-frame .blocks[data-side]');
  var head = document.querySelector('.dash-frame .sidebar-head');
  if (!e || !head) return null;
  var least = 0;
  for (var i = 0; i < head.children.length; i++) least += parseFloat(getComputedStyle(head.children[i]).minHeight);
  return [e.getBoundingClientRect().height, parseFloat(e.getAttribute('data-side')), head.getBoundingClientRect().height > least + 0.25];
})()`;

let cases = 0, failed = 0, rowsOff = 0;
async function check(base, path, w, h) {
  cases++;
  const label = `${path} at ${w}x${h}`;
  await current.load(base + path, w, h);
  const modern = await current.eval(capture);
  const row = await current.eval(rowWidth);
  if (row && (row[2] ? row[0] < row[1] - 3 : Math.abs(row[0] - row[1]) > 3)) {
    rowsOff++;
    console.log(`FAIL  row ${label}: the columns' row is ${row[0]}px, the server reckons ${row[1]}px; update internal/site/layout.go`);
  }
  const side = await current.eval(sideHeight);
  if (side && (side[2] ? side[0] > side[1] + 1 : Math.abs(side[0] - side[1]) > 1)) {
    rowsOff++;
    console.log(`FAIL  sidebar ${label}: the sidebar is ${side[0]}px tall, the server reckons ${side[1]}px; update internal/site/layout.go`);
  }
  const modernShot = await current.screenshot();
  for (const o of olds) {
    await o.page.load(base + path, w, h);
    const r = compare(modern, await o.page.eval(capture));
    const shot = await o.page.screenshot();
    const bad = r.dom || r.roots.length;
    const file = bad ? join(out, `${o.name}${path.replace(/\//g, '_')}-${w}x${h}.png`) : null;
    const pixels = pixelDiff(modernShot, shot, file);
    if (!bad) {
      console.log(`ok    ${o.name} ${label} (${(pixels * 100).toFixed(2)}% of pixels differ)`);
      continue;
    }
    failed++;
    console.log(`FAIL  ${o.name} ${label}: ${r.dom || `${r.count} element(s) moved; where they diverge:`}`);
    for (const d of (r.roots || []).slice(0, verbose ? Infinity : 8)) console.log(`        ${d.path}\n          current ${fmt(d.modern)}  old ${fmt(d.old)}`);
    console.log(`        current | old | difference: ${file}`);
  }
}

const tmp = trackDir(mkdtempSync(join(tmpdir(), 'oldcheck-site-')));
try {
  if (process.env.OLDCHECK_URL) {
    const proxy = await startProxy(process.env.OLDCHECK_URL);
    try {
      for (const p of await pagesOf(proxy.base)) await check(proxy.base, p.path, p.w, p.h);
      for (const win of coreWindows) for (const path of corePaths) await check(proxy.base, path, ...win.split('x').map(Number));
    } finally { await proxy.close(); }
  } else {
    const bin = buildServer(tmp);
    for (const [i, size] of sizes.entries()) {
      const server = await startServer(bin, tmp, size);
      const proxy = await startProxy(`http://127.0.0.1:${serverPort}`);
      try {
        for (const p of await pagesOf(proxy.base)) await check(proxy.base, p.path, p.w, p.h);
        if (i === 0) for (const win of coreWindows) for (const path of corePaths) await check(proxy.base, path, ...win.split('x').map(Number));
      } finally {
        await proxy.close();
        server.kill();
        await new Promise((r) => server.on('exit', r));
      }
    }
  }
} finally {
  await current.close();
  for (const o of olds) await o.page.close();
  rmSync(tmp, { recursive: true, force: true });
}
console.log(failed ? `\n${failed} of ${cases * olds.length} layouts differ` : `\nall ${cases * olds.length} layouts match`);
if (rowsOff) console.log(`${rowsOff} page(s) whose columns' row or sidebar the server reckons wrongly`);
process.exitCode = failed || rowsOff ? 1 : 0;
