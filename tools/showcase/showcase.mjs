// showcase: builds docs/img/showcase.gif, the README's tour of Duotronic LCARS.
//
// It builds the server, serves tools/showcase/site.yaml with mock data once
// per theme (some with panels.yaml's panels), screenshots the frames below
// with Playwright, and joins them into a GIF with ffmpeg. Run from
// anywhere: npm run build.
import { chromium } from 'playwright';
import { spawn, execFileSync } from 'node:child_process';
import { cpSync, mkdtempSync, readFileSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, '..', '..');
const out = join(root, 'docs', 'img', 'showcase.gif');

// Each frame: a theme, a page (site.yaml's header says what each must
// show), how long it shows (seconds, a still each second), and which of
// panels.yaml's panels its site has, by their place there (every frame of a
// theme the same). A frame with a viewport other than 1920×1080 shows its
// page laid out for that screen size, centered on black. A frame with an
// alert shows the page for `before` seconds, then raises that LCARdS alert
// (lcards.<alert>) over it, and clears it after. A frame with `on` turns
// those entities on, and one with `states` sets those entities' states, on a
// server of its own whose mock data holds still; with `motion`, its stills are
// that many ms apart and the items' animations (blink, strobe, pulse), and a
// weather section's lightning, play through them. A weather section's
// clouds hold still in every frame, on one picture of them.
const frames = [
  { theme: 'classic', page: 'operations', secs: 4, panels: [] },
  { theme: 'ha-lcars-default', page: 'engineering', secs: 4, panels: [0] },
  { theme: 'ha-lcars-classic', page: 'life-support', secs: 6, panels: [0, 1], alert: 'red_alert', before: 2 },
  { theme: 'ha-lcars-modern', page: 'starfleet-hq', secs: 4, panels: [1], states: { 'weather.starfleet_hq': 'rainy', 'sensor.starfleet_hq_alert': 'moderate' } },
  { theme: 'lcards-picard-blue-accent', page: 'security', secs: 4, panels: [] },
  { theme: 'lower-decks-padd', page: 'emitters', secs: 4, panels: [], viewport: { width: 1024, height: 1366 } },
  { theme: 'nemesis-blue', page: 'subspace', secs: 4, panels: [] },
];
const width = 960; // the GIF's width; frames scale down to it

const work = mkdtempSync(join(tmpdir(), 'dlcars-showcase-'));
const bin = join(work, 'dlcars');
execFileSync('go', ['build', '-o', bin, './cmd/dlcars'], { cwd: root, stdio: 'inherit' });

// One server per theme, run in the empty work folder so no .env applies.
// Each serves its own copy of the site file, with its frames' panels, and in
// which a page that one of its frames shows in another viewport is given
// that screen size.
cpSync(join(here, 'images'), join(work, 'images'), { recursive: true }); // the pictures the site names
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
  const sets = new Set(frames.filter((f) => serverOf(f) === key).map((f) => f.panels.join()));
  if (sets.size > 1) throw new Error(`${theme}: its frames show different panels`);
  const shown = frames.find((f) => serverOf(f) === key).panels;
  let yaml = siteYAML;
  if (shown.length > 0) yaml = yaml.replace(/^pages:$/m, `panels:\n${shown.map((n) => panels[n]).join('')}\npages:`);
  for (const f of frames) {
    if (serverOf(f) !== key || !f.viewport) continue;
    const page = new RegExp(`^( {2}- path: ${f.page})$`, 'm');
    if (!page.test(yaml)) throw new Error(`no page ${f.page} in site.yaml`);
    yaml = yaml.replace(page, `$1\n    screen: ${f.viewport.width}x${f.viewport.height}`);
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
          const cloud = a.effect.target.classList.contains('wx-cl');
          if (cloud) {
            // the clouds hold still on their first picture alone, midway
            // through its slide, not partway through fading into the second
            a.effect.updateTiming({ delay: 0 });
            a.currentTime = a.effect.target.classList.contains('wx-cl1') ? 0 : a.effect.getTiming().duration / 2;
          } else {
            a.currentTime = played;
          }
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
    // SHOWCASE_STILLS names a folder that gets each frame's first and last
    // still at full size, to look a page over while reworking it.
    if (process.env.SHOWCASE_STILLS) {
      const mine = shots.slice(-stills);
      cpSync(mine[0].file, join(process.env.SHOWCASE_STILLS, `${i + 1}-${f.page}.png`));
      if (f.alert) cpSync(mine.at(-1).file, join(process.env.SHOWCASE_STILLS, `${i + 1}-${f.page}-alert.png`));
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
