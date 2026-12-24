// showcase: builds docs/img/showcase.gif, the README's tour of Duotronic LCARS.
//
// It builds the server, serves tools/showcase/site.yaml with mock data once
// per theme (some with panels.yaml's panels), screenshots the frames below
// with Playwright, and joins them into a GIF with ffmpeg. Run from
// anywhere: npm run build.
import { chromium } from 'playwright';
import { spawn, execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '..', '..');
const out = join(root, 'docs', 'img', 'showcase.gif');

// Each frame: a theme, a page, how long it shows (seconds, a still each
// second), and how many of panels.yaml's panels its site has (every frame of
// a theme the same; the bridge's three columns leave no room for one). A frame with a viewport other than 1920×1080 shows its
// page laid out for that screen size, centered on black. A frame with an
// alert shows the page for `before` seconds, then raises that LCARdS alert
// (lcards.<alert>) over it, and clears it after. A frame with `on` turns
// those entities on, and one with `states` sets those entities' states, on a
// server of its own whose mock data holds still; with `motion`, its stills are
// that many ms apart and the items' animations (blink, strobe, pulse), and a
// weather section's clouds and lightning, play through them.
const frames = [
  { theme: 'classic', page: 'bridge', secs: 3, panels: 0 },
  { theme: 'classic', page: 'environment', secs: 3, panels: 0 },
  { theme: 'lower-decks', page: 'systems', secs: 3, panels: 1 },
  { theme: 'nemesis-blue', page: 'engineering', secs: 3, panels: 2 },
  { theme: 'nemesis-blue', page: 'planetside', secs: 4, panels: 0, motion: 250, states: { 'weather.planetside': 'lightning-rainy', 'sensor.planetside_alert': 'severe' } },
  { theme: 'classic', page: 'bridge', secs: 5, panels: 0, alert: 'red_alert', before: 1 },
  { theme: 'lcards-picard-blue-accent', page: 'bridge', secs: 3, panels: 0 },
  { theme: 'ha-lcars-kronos', page: 'bridge', secs: 3, panels: 0 },
  { theme: 'ha-lcars-breen', page: 'environment', secs: 3, panels: 2 },
  { theme: 'ha-lcars-picard-ii', page: 'systems', secs: 3, panels: 1 },
  { theme: 'ha-lcars-romulus', page: 'engineering', secs: 3, panels: 1 },
  { theme: 'ha-lcars-red-alert', page: 'environment', secs: 3, panels: 1 },
  { theme: 'lower-decks-padd', page: 'bridge', secs: 3, panels: 0, viewport: { width: 1024, height: 1366 } },
  { theme: 'classic', page: 'bridge', secs: 3.6, panels: 0, motion: 300, on: ['binary_sensor.hull_breach', 'binary_sensor.airlock_1', 'binary_sensor.airlock_2'] },
];
const width = 960; // the GIF's width; frames scale down to it

const work = mkdtempSync(join(tmpdir(), 'dlcars-showcase-'));
const bin = join(work, 'dlcars');
execFileSync('go', ['build', '-o', bin, './cmd/dlcars'], { cwd: root, stdio: 'inherit' });

// One server per theme, run in the empty work folder so no .env applies.
// Each serves its own copy of the site file, with its frames' panels, and in
// which a page that one of its frames shows in another viewport is given
// that screen size.
const siteYAML = readFileSync(join(here, 'site.yaml'), 'utf8');
const panels = readFileSync(join(here, 'panels.yaml'), 'utf8').split(/^(?=  - )/m).slice(1);
// A frame's server: its theme's, or with `on` or `states`, one of its own.
const serverOf = (f) => f.theme + (f.on || f.states ? '-held' : '');
const keys = [...new Set(frames.map(serverOf))];
const servers = new Map();
let port = 18300;
for (const key of keys) {
  const theme = frames.find((f) => serverOf(f) === key).theme;
  const p = port++;
  const counts = new Set(frames.filter((f) => serverOf(f) === key).map((f) => f.panels));
  if (counts.size > 1) throw new Error(`${theme}: its frames show different panels`);
  const [count] = counts;
  let yaml = siteYAML;
  if (count > 0) yaml = yaml.replace(/^pages:$/m, `panels:\n${panels.slice(0, count).join('')}\npages:`);
  for (const f of frames) {
    if (serverOf(f) !== key || !f.viewport) continue;
    const slug = new RegExp(`^( {2}- slug: ${f.page})$`, 'm');
    if (!slug.test(yaml)) throw new Error(`no page ${f.page} in site.yaml`);
    yaml = yaml.replace(slug, `$1\n    screen: ${f.viewport.width}x${f.viewport.height}`);
  }
  const site = join(work, `site-${key}.yaml`);
  writeFileSync(site, yaml);
  const proc = spawn(bin, [], {
    cwd: work,
    stdio: 'ignore',
    env: {
      PATH: process.env.PATH,
      SITE: site,
      MOCK: 'true',
      PAIRING: 'false', // a local mock server for screenshots
      DEBUG_API: 'true', // to raise and clear alerts
      PORT: String(p),
      THEME: theme,
      ...(key !== theme ? { MOCK_FROZEN: 'true' } : {}),
    },
  });
  // the site is named after its file: its pages are at /site-<key>/<page>
  servers.set(key, { proc, base: `http://localhost:${p}/`, site: `site-${key}/` });
}

try {
  for (const { base } of servers.values()) await waitFor(base + 'healthz');

  const browser = await chromium.launch();
  const shots = [];
  for (const [i, f] of frames.entries()) {
    const vp = f.viewport ?? { width: 1920, height: 1080 };
    const page = await browser.newPage({ viewport: vp });
    const srv = servers.get(serverOf(f));
    for (const id of f.on ?? []) await call(srv.base, id.split('.')[0], 'turn_on', { entity_id: id });
    // the mock sets any entity's state with select_option
    for (const [id, state] of Object.entries(f.states ?? {})) {
      await call(srv.base, 'input_select', 'select_option', { entity_id: id }, { option: state });
    }
    const res = await page.goto(srv.base + srv.site + f.page);
    if (!res.ok()) throw new Error(`${f.theme} ${f.page}: ${res.status()}`);
    // Stills: start while the data cascade's color cycle (6 s, set by the
    // clock) has every row lit. Then a still each second (or each `motion`
    // ms), the live values moving on and the color cycle held where it was:
    // each animation, new ones too, set to the first still's time. Items'
    // animations (anim-*) are held at their start, or with `motion` play on
    // by a still's step.
    await page.waitForTimeout(1500);
    while (Date.now() % 6000 < 2400 || Date.now() % 6000 > 3400) await page.waitForTimeout(50);
    const held = await page.evaluate(() => document.timeline.currentTime);
    const base = srv.base;
    const step = f.motion ?? 1000;
    const stills = Math.round((f.secs * 1000) / step);
    for (let s = 0; s < stills; s++) {
      if (s > 0) await page.waitForTimeout(step);
      if (f.alert && s === f.before) {
        await call(base, 'lcards', f.alert);
        await page.waitForTimeout(1500); // the page recolors and shows the symbol
      }
      await page.evaluate(async ([t, played]) => {
        const item = (a) => a.effect.target && a.effect.target.closest &&
          a.effect.target.closest('[class*="anim-"], .wx-anim'); // a weather section's clouds and lightning too
        for (const a of document.getAnimations().filter(item)) {
          await a.ready;
          a.currentTime = played;
          a.pause();
        }
        // the alert symbol's own animation runs on from still to still
        const running = document.getAnimations().filter((a) => a.playState !== 'paused' && !item(a) &&
          !(a.effect.target && a.effect.target.closest && a.effect.target.closest('#alert-overlay')));
        await Promise.all(running.map((a) => a.ready)); // a new one has no start time until then
        for (const a of running) {
          // the first still's time, a whole number of cycles on for one
          // started since (its clock-set delay puts it in the same place)
          const { delay, duration } = a.effect.getTiming();
          let time = t - a.startTime;
          while (duration > 0 && time + delay < 0) time += duration;
          a.currentTime = time;
          a.pause();
        }
      }, [held, f.motion ? s * step : 0]);
      const file = join(work, `frame-${i}-${s}.png`);
      await page.screenshot({ path: file });
      shots.push({ file, secs: step / 1000 });
    }
    if (f.alert) await call(base, 'lcards', 'clear_alert');
    await page.close();
  }
  await browser.close();

  // ffmpeg: fit each still into 1920×1080 (portrait ones centered on black),
  // scale to the GIF width, and give each frame its own palette so every
  // theme keeps its colors.
  const list = join(work, 'frames.txt');
  writeFileSync(list, shots.map((s) => `file '${s.file}'\nduration ${s.secs}\n`).join('') + `file '${shots.at(-1).file}'\n`);
  const fit = 'scale=1920:1080:force_original_aspect_ratio=decrease,pad=1920:1080:(ow-iw)/2:(oh-ih)/2:black';
  execFileSync('ffmpeg', [
    '-y', '-loglevel', 'error', '-f', 'concat', '-safe', '0', '-i', list,
    '-vf', `${fit},scale=${width}:-1:flags=lanczos,split[a][b];[a]palettegen=stats_mode=single:reserve_transparent=0[p];[b][p]paletteuse=new=1:dither=none`,
    '-fps_mode', 'vfr', '-loop', '0', out,
  ], { stdio: 'inherit' });
  console.log('wrote', out);
} finally {
  for (const { proc } of servers.values()) proc.kill();
  rmSync(work, { recursive: true, force: true });
}

// call calls a Home Assistant action on a server's mock data.
async function call(base, domain, service, target, data) {
  const res = await fetch(base + '_/api/call', { method: 'POST', body: JSON.stringify({ domain, service, target, service_data: data }) });
  if (!res.ok) throw new Error(`${domain}.${service}: ${res.status} ${await res.text()}`);
}

async function waitFor(url) {
  for (let i = 0; i < 100; i++) {
    try {
      if ((await fetch(url)).ok) return;
    } catch {}
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error(`no server at ${url}`);
}
