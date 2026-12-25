// docshots: takes the documentation's pictures, docs/img/*.webp, at twice
// their size, so they stay sharp on phones and high-DPI screens.
//
// It builds the server and serves each scene's site file (scenes.mjs) with
// mock data on a free port from 18100 to 18199, one server at a time, in a
// temporary folder so no .env applies. Playwright screenshots each scene at
// deviceScaleFactor 2, and Pillow writes it as WebP, lossless or lossy at
// quality 90, whichever is smaller. The page then shows it at half its pixel
// size (docs/.vitepress/config.mts reads the size from the file).
//
// Needs Go, Node and Python 3 with Pillow. From this folder:
//
//   npm install && npx playwright install chromium   # the first time
//   npm run shots                                    # every picture
//   npm run shots -- weather colors                  # only these
//
// The planet in the weather pictures is lit as the sun lights it when this
// runs; it warns when the place is in the dark.
import { chromium } from 'playwright';
import { spawn, execFileSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync, rmSync, cpSync, existsSync, statSync } from 'node:fs';
import { createServer } from 'node:net';
import http from 'node:http';
import https from 'node:https';
import { tmpdir } from 'node:os';
import { join, dirname, basename, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { scenes, themes, core } from './scenes.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '..', '..');
const outDir = join(root, 'docs', 'img');
const scale = 2;

const only = process.argv.slice(2);
const want = (name) => only.length === 0 || only.includes(name);
for (const name of only) {
  if (![...scenes.map((s) => s.name), 'themes', ...core.map((s) => s.name)].includes(name)) throw new Error(`no scene ${name}`);
}

const work = mkdtempSync(join(tmpdir(), 'dlcars-docshots-'));
const bin = join(work, 'dlcars');
execFileSync('go', ['build', '-o', bin, './cmd/dlcars'], { cwd: root, stdio: 'inherit' });

const sizes = [];
let browser;
let server; // the server this script started, while one runs
try {
  browser = await chromium.launch({ args: ['--host-resolver-rules=MAP kiosk.example.com 127.0.0.1'] });

  // The scenes, a server for each site file, theme and screen in turn.
  const groups = new Map();
  for (const s of scenes.filter((s) => want(s.name))) {
    const key = JSON.stringify([s.site, s.theme ?? '', s.screen ?? '']);
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(s);
  }
  for (const group of groups.values()) {
    const { site, theme, screen, page } = group[0];
    const srv = await start({ site, theme, screen: screen && { page, size: screen } });
    try {
      for (const s of group) await shoot(srv, s);
    } finally {
      await stop();
    }
  }

  if (want('themes')) await montage();
  if (core.some((s) => want(s.name))) await coreScenes();
} finally {
  await stop();
  if (browser) await browser.close();
  rmSync(work, { recursive: true, force: true });
}

console.log('\npicture                  size      kind');
for (const s of sizes) console.log(`${s.name.padEnd(24)} ${(s.bytes / 1024).toFixed(0).padStart(5)} KB  ${s.kind}`);

// start serves a site file on a free port: its copy in the work folder, with
// the images folder beside it, and the page given a screen size if asked.
async function start({ site, theme, screen, env = {}, cwd }) {
  const src = resolve(here, site);
  const dir = mkdtempSync(join(work, 'site-'));
  const file = join(dir, basename(src));
  let yaml = readFileSync(src, 'utf8');
  if (screen) {
    const page = new RegExp(`^( *- path: ${screen.page})$`, 'm');
    if (!page.test(yaml)) throw new Error(`no page ${screen.page} in ${site}`);
    yaml = yaml.replace(page, (m, p) => `${p}\n${' '.repeat(p.indexOf('-') + 2)}screen: ${screen.size}`);
  }
  writeFileSync(file, yaml);
  const images = join(dirname(src), 'images');
  if (existsSync(images)) cpSync(images, join(dir, 'images'), { recursive: true });
  const port = env.PORT ? Number(env.PORT) : await freePort();
  const data = mkdtempSync(join(work, 'data-'));
  const proc = spawn(bin, [], {
    cwd: cwd ?? work,
    stdio: ['ignore', 'ignore', 'pipe'],
    env: {
      PATH: process.env.PATH,
      HOME: process.env.HOME,
      SITE: env.SITE ?? file,
      DATA: data,
      MOCK: 'true',
      MOCK_FROZEN: 'true',
      PAIRING: 'false',
      DEBUG_API: 'true', // to set entities' states
      PORT: String(port),
      ...(theme ? { THEME: theme } : {}),
      ...env,
    },
  });
  let log = '';
  proc.stderr.on('data', (d) => (log += d));
  server = { proc, port, log: () => log };
  await waitFor(port, env.TLS_CERT, () => log);
  return { port, base: `http://localhost:${port}/`, site: basename(src, '.yaml'), file, dir };
}

// stop stops the server this script started, by its own handle.
async function stop() {
  if (!server) return;
  const { proc } = server;
  server = undefined;
  if (proc.exitCode !== null) return;
  const gone = new Promise((r) => proc.once('exit', r));
  proc.kill();
  await gone;
}

// shoot takes one scene's picture.
async function shoot(srv, s) {
  for (const [domain, service, entity, data] of s.calls ?? []) await call(srv.base, domain, service, entity, data);
  if (s.weather && !srv.clouds) {
    srv.clouds = true;
    await waitForClouds(srv, s);
  }
  const page = await browser.newPage({ viewport: s.viewport, deviceScaleFactor: scale });
  const url = s.url ?? `${srv.site}/${s.page}`;
  const res = await page.goto(srv.base + url.replace(/^\//, ''));
  if (!res.ok()) throw new Error(`${s.name}: ${url}: ${res.status()}`);
  await settle(page, s);
  if (s.weather) warnIfDark(s.name, s.weather);
  await save(page, s, s.name);
  await page.close();
}

// waitForClouds waits for a server's first cloud map: it fetches the map
// in the background once it has started, and until it has one it draws
// the planets' clouds without it. The planets' addresses name the map
// they're drawn with, so they change when it comes.
async function waitForClouds(srv, s) {
  const url = srv.base + (s.url ?? `${srv.site}/${s.page}`).replace(/^\//, '');
  const planets = async () => ((await (await fetch(url)).text()).match(/_\/globe\/[^"'\s]+/g) ?? []).sort().join(' ');
  const first = await planets();
  for (let i = 0; i < 60; i++) {
    await new Promise((r) => setTimeout(r, 1000));
    if ((await planets()) !== first) return;
  }
  console.warn(`${s.name}: no cloud map after 60 s; its planet's clouds are drawn without one`);
}

// settle waits for the page's pictures, charts and fonts, then holds every
// animation at its start (or s.at ms in), so a blink or a color cycle shows
// lit. A planet's clouds are two pictures crossing it half a pass apart,
// each fading in and out at its ends: they're held with the first in the
// middle of its pass, opaque and where the planet's picture puts it, and
// the second between passes, unseen.
async function settle(page, s) {
  await page.waitForLoadState('networkidle');
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(s.wait ?? 1500);
  await page.evaluate(async (at) => {
    for (const a of document.getAnimations()) {
      await a.ready;
      a.pause();
      a.currentTime = at;
    }
    for (const box of document.querySelectorAll('.wx-anim')) {
      const clouds = [...box.querySelectorAll('.wx-cl')].flatMap((e) => e.getAnimations());
      if (!clouds.length) continue;
      const { duration, delay } = clouds[0].effect.getTiming();
      for (const a of clouds) a.currentTime = duration / 2 + delay; // the first's active time: half its pass
    }
  }, s.at ?? 0);
  await page.waitForTimeout(100);
}

// save screenshots the scene's part of the page and writes it as WebP.
async function save(page, s, name) {
  const png = join(work, `${name}.png`);
  const opts = { path: png, caret: 'hide' };
  if (s.isolate) {
    // only the scene's elements show: not the frame's elbow behind them
    const target = s.selector ? [s.selector] : s.union;
    await page.evaluate(([sels, nth]) => {
      document.body.style.visibility = 'hidden';
      const els = sels.length === 1 && nth !== undefined ? [document.querySelectorAll(sels[0])[nth]] : sels.flatMap((q) => [...document.querySelectorAll(q)]);
      for (const e of els) e.style.visibility = 'visible';
    }, [target, s.nth]);
  }
  if (s.demo) {
    // a part of the component demo: the render under the heading it names
    const xp = `//div[contains(@class,"text-bar")][h3[normalize-space()="${s.demo}"]]` +
      `/following-sibling::div[contains(@class,"demo")][1]/div[contains(@class,"demo-render")]`;
    await page.locator(`xpath=${xp}`).screenshot(opts);
  } else if (s.union) {
    // the box round every element the selectors find, and `pad` px more
    const box = await page.evaluate((sels) => {
      const rs = sels.flatMap((q) => [...document.querySelectorAll(q)]).map((e) => e.getBoundingClientRect());
      if (!rs.length) return null;
      const x = Math.min(...rs.map((r) => r.left)), y = Math.min(...rs.map((r) => r.top));
      return { x, y, width: Math.max(...rs.map((r) => r.right)) - x, height: Math.max(...rs.map((r) => r.bottom)) - y };
    }, s.union);
    if (!box) throw new Error(`${name}: nothing at ${s.union}`);
    const pad = s.pad ?? 0;
    await page.screenshot({ ...opts, clip: { x: box.x - pad, y: box.y - pad, width: box.width + 2 * pad, height: box.height + 2 * pad } });
  } else if (s.selector) {
    await page.locator(s.selector).nth(s.nth ?? 0).screenshot(opts);
  } else if (s.fit) {
    // the page down to a little below its content, the sidebar cut there
    const height = await page.evaluate(() => {
      const kids = [...document.querySelectorAll('.body-main *')].filter((e) => e.offsetParent || e.getClientRects().length);
      return Math.ceil(Math.max(...kids.map((e) => e.getBoundingClientRect().bottom + window.scrollY))) + 40;
    });
    await page.screenshot({ ...opts, fullPage: true, clip: { x: 0, y: 0, width: s.viewport?.width ?? page.viewportSize().width, height } });
  } else if (s.clip) {
    await page.screenshot({ ...opts, clip: s.clip });
  } else {
    await page.screenshot({ ...opts, fullPage: !!s.fullPage });
  }
  webp(png, join(outDir, `${name}.webp`), name, s.quality);
}

// webp writes a PNG as WebP: lossless, or lossy at quality (90 unless the
// scene says) when that is smaller.
function webp(png, out, name, quality = 90) {
  const py = `
import sys, io
from PIL import Image
im = Image.open(sys.argv[1]).convert('RGB')
a, b = io.BytesIO(), io.BytesIO()
im.save(a, 'WEBP', lossless=True, method=6)
im.save(b, 'WEBP', quality=int(sys.argv[3]), method=6)
kind, data = ('lossless', a) if a.tell() <= b.tell() else ('lossy', b)
open(sys.argv[2], 'wb').write(data.getvalue())
print(kind, im.size[0], im.size[1])
`;
  const [kind, w, h] = execFileSync('python3', ['-I', '-c', py, png, out, String(quality)], { encoding: 'utf8' }).trim().split(' ');
  sizes.push({ name, bytes: statSync(out).size, kind });
  console.log(`${name}.webp: ${w}×${h} (${w / scale}×${h / scale} shown), ${kind}`);
}

// montage lays the same page out in every theme, five to a row, each named
// under it: docs/img/themes.webp.
async function montage() {
  const shots = [];
  for (const theme of themes.list) {
    const srv = await start({ site: themes.site, theme });
    try {
      const page = await browser.newPage({ viewport: { width: 1920, height: 1080 }, deviceScaleFactor: 1 });
      await page.goto(srv.base + `${srv.site}/${themes.page}`);
      await settle(page, {});
      shots.push({ theme, png: (await page.screenshot()).toString('base64') });
      await page.close();
    } finally {
      await stop();
    }
  }
  // the montage, in the pages' own font, off a server of its own
  const srv = await start({ site: themes.site });
  try {
    const page = await browser.newPage({ viewport: { width: themes.width, height: 400 }, deviceScaleFactor: scale });
    await page.goto(srv.base + 'healthz');
    const font = `${srv.base}_/static/Antonio-Bold.woff2`;
    await page.setContent(`<!DOCTYPE html><style>
      @font-face { font-family: Antonio; font-weight: bold; src: url('${font}') format('woff2'); }
      body { margin: 0; background: #000; width: ${themes.width}px; }
      .grid { display: grid; grid-template-columns: repeat(5, 1fr); gap: 0 ${themes.gap}px; padding: 8px; }
      figure { margin: 0 0 6px; }
      img { display: block; width: 100%; }
      figcaption { font: bold 17px Antonio, sans-serif; color: #fff; text-transform: uppercase; letter-spacing: 0.04em; padding: 4px 0 0; }
    </style><div class="grid">${shots.map((s) => `<figure><img src="data:image/png;base64,${s.png}"><figcaption>${s.theme}</figcaption></figure>`).join('')}</div>`);
    await page.evaluate(() => document.fonts.ready);
    await page.waitForTimeout(300);
    const png = join(work, 'themes.png');
    await page.locator('.grid').screenshot({ path: png });
    webp(png, join(outDir, 'themes.webp'), 'themes', themes.quality);
    await page.close();
  } finally {
    await stop();
  }
}

// coreScenes takes the Duotronic Core's pictures, as its admin sees them on
// a server that pairs consoles over HTTPS: one console paired, one waiting,
// then a change to the site file that doesn't load.
async function coreScenes() {
  const dir = mkdtempSync(join(work, 'core-'));
  mkdirSync(join(dir, 'site'));
  const site = join(dir, 'site', 'site.yaml');
  const good = readFileSync(resolve(here, core.site), 'utf8');
  writeFileSync(site, good);
  // a certificate authority of its own, and the consoles' certificate
  const ssl = (...a) => execFileSync('openssl', a, { cwd: dir, stdio: 'ignore' });
  ssl('req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:P-256', '-nodes', '-days', '1200',
    '-subj', '/O=Example CA/CN=Example CA', '-keyout', 'ca.key', '-out', 'ca.pem');
  ssl('req', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:P-256', '-nodes', '-subj', '/CN=kiosk.example.com',
    '-keyout', 'tls.key', '-out', 'tls.csr');
  writeFileSync(join(dir, 'ext.cnf'), 'subjectAltName=DNS:kiosk.example.com\n');
  ssl('x509', '-req', '-in', 'tls.csr', '-CA', 'ca.pem', '-CAkey', 'ca.key', '-CAcreateserial', '-days', '1185',
    '-extfile', 'ext.cnf', '-out', 'tls.pem');
  writeFileSync(join(dir, 'chain.pem'), readFileSync(join(dir, 'tls.pem'), 'utf8') + readFileSync(join(dir, 'ca.pem'), 'utf8'));

  const adminPort = await freePort();
  const consolePort = await freePort(adminPort);
  const key = [...crypto.getRandomValues(new Uint8Array(16))].map((b) => b.toString(16).padStart(2, '0')).join('');
  const srv = await start({
    site: core.site, cwd: dir,
    env: {
      SITE: 'site', PAIRING: 'true', ADMIN_KEY: key, PORT: String(consolePort), ADMIN_PORT: String(adminPort),
      TLS_CERT: join(dir, 'chain.pem'), TLS_KEY: join(dir, 'tls.key'),
    },
  });
  const consoleBase = `https://kiosk.example.com:${srv.port}/`;
  const adminBase = `https://kiosk.example.com:${adminPort}/`;
  // the docs give the consoles' default port, not this run's
  const tidy = (page) => page.evaluate((port) => {
    const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    while (walk.nextNode()) walk.currentNode.nodeValue = walk.currentNode.nodeValue.split(`:${port}`).join(':8080');
  }, srv.port);
  const ctx = (agent) => browser.newContext({ ignoreHTTPSErrors: true, viewport: { width: 1280, height: 600 }, deviceScaleFactor: scale, userAgent: agent });
  try {
    // two consoles show their codes; the admin signs in and pairs the first
    const bridge = await (await ctx(core.agent)).newPage();
    await bridge.goto(consoleBase);
    const code = (await bridge.locator('.pair-code').innerText()).trim();
    const waiting = await (await ctx(core.agent)).newPage();
    await waiting.goto(consoleBase);
    const admin = await (await ctx()).newPage();
    await admin.goto(adminBase);
    await admin.fill('input[name=key]', key);
    await Promise.all([admin.waitForNavigation(), admin.click('button[type=submit]')]);
    await admin.goto(adminBase + '_/consoles');
    await admin.fill('input[name=code]', code);
    await admin.fill('input[name=name]', core.console);
    await admin.locator('form[hx-post="_/consoles/approve"] button').click();
    await admin.waitForSelector(`text=${core.console}`);
    await bridge.waitForSelector('.pair-code', { state: 'detached', timeout: 20000 }); // it opens its page

    for (const s of core) {
      if (!want(s.name) || s.broken) continue;
      const page = s.console ? bridge : admin;
      await page.goto((s.console ? consoleBase : adminBase) + s.url.replace(/^\//, ''));
      await settle(page, s);
      await tidy(page);
      await save(page, { fit: true }, s.name);
    }

    // a change that doesn't load: the Core shows the problem within seconds
    const broken = core.find((s) => s.broken);
    if (broken && want(broken.name)) {
      writeFileSync(site, good.replace(broken.broken[0], broken.broken[1]));
      for (let i = 0; i < 40; i++) {
        await admin.goto(adminBase);
        if (await admin.locator(`text=didn't load`).count()) break;
        await admin.waitForTimeout(500);
      }
      await settle(admin, broken);
      await tidy(admin);
      await save(admin, { fit: true }, broken.name);
    }
  } finally {
    await stop();
  }
}

// call calls a Home Assistant action on a server's mock data; the mock sets
// any entity's state with input_select.select_option.
async function call(base, domain, service, entity, data) {
  const res = await fetch(base + '_/api/call', {
    method: 'POST',
    body: JSON.stringify({ domain, service, target: { entity_id: entity }, service_data: data ?? {} }),
  });
  if (!res.ok) throw new Error(`${domain}.${service}: ${res.status} ${await res.text()}`);
}

// freePort is a port from 18100 to 18199 that nothing listens on, other
// than one already chosen.
async function freePort(taken) {
  for (let p = 18100; p < 18200; p++) {
    if (p === taken) continue;
    const ok = await new Promise((r) => {
      const t = createServer();
      t.once('error', () => r(false));
      t.listen(p, () => t.close(() => r(true)));
    });
    if (ok) return p;
  }
  throw new Error('no free port from 18100 to 18199');
}

// waitFor waits for a server to answer its health check: over HTTPS when
// it has a certificate (cert, its chain, the scenes' authority last),
// trusting that authority alone, for the name the certificate is for.
async function waitFor(port, cert, log) {
  const check = () => new Promise((ok) => {
    const opts = { host: '127.0.0.1', port, path: '/healthz', timeout: 1000 };
    const req = cert
      ? https.get({ ...opts, ca: readFileSync(cert), servername: 'kiosk.example.com' })
      : http.get(opts);
    req.on('response', (res) => { res.resume(); ok(res.statusCode === 200); });
    req.on('error', () => ok(false));
    req.on('timeout', () => req.destroy());
  });
  for (let i = 0; i < 150; i++) {
    if (await check()) return;
    if (server && server.proc.exitCode !== null) break;
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error(`no server on port ${port}\n${log()}`);
}

// warnIfDark warns when the sun is down at a weather scene's place.
function warnIfDark(name, { lat, lon }) {
  const now = new Date();
  const day = (now - Date.UTC(now.getUTCFullYear(), 0, 0)) / 864e5;
  const decl = -23.44 * Math.cos((2 * Math.PI * (day + 10)) / 365);
  const hour = (now.getUTCHours() + now.getUTCMinutes() / 60 + lon / 15 + 24) % 24;
  const rad = Math.PI / 180;
  const alt = Math.asin(Math.sin(lat * rad) * Math.sin(decl * rad) +
    Math.cos(lat * rad) * Math.cos(decl * rad) * Math.cos((hour - 12) * 15 * rad)) / rad;
  if (alt < 10) console.warn(`${name}: the sun is ${alt < 0 ? 'down' : 'low'} at its place (solar time ${hour.toFixed(1)} h); retake it in daylight there`);
}
