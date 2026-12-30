// A minimal Chrome DevTools Protocol driver. Playwright can't drive a
// Chromium this old, so both browsers are driven the same plain way: launch
// headless, attach to its page, and use only long-standing commands.
import { spawn } from 'child_process';
import { mkdtempSync, rmSync } from 'fs';
import { tmpdir } from 'os';
import { join } from 'path';
import { track, trackDir } from './children.mjs';

export async function launch(executable) {
  const profile = trackDir(mkdtempSync(join(tmpdir(), 'oldcheck-')));
  const proc = track(spawn(executable, [
    '--headless', '--no-sandbox', '--disable-gpu', '--hide-scrollbars',
    '--font-render-hinting=none', '--no-first-run', '--mute-audio',
    `--user-data-dir=${profile}`, '--remote-debugging-port=0', 'about:blank',
  ], { stdio: ['ignore', 'ignore', 'pipe'] }));
  const port = await new Promise((resolve, reject) => {
    let err = '';
    proc.stderr.on('data', (d) => {
      err += d;
      const m = /DevTools listening on ws:\/\/[^:]+:(\d+)\//.exec(err);
      if (m) resolve(m[1]);
    });
    proc.on('exit', (code) => reject(new Error(`${executable} exited (${code}):\n${err}`)));
  });
  let page;
  for (let i = 0; i < 50 && !page; i++) {
    const targets = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
    page = targets.find((t) => t.type === 'page');
    if (!page) await new Promise((r) => setTimeout(r, 100));
  }
  if (!page) throw new Error(`${executable}: no page to attach to`);
  const ws = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = reject; });

  let id = 0;
  const pending = new Map();
  const listeners = new Map();
  ws.onmessage = (ev) => {
    const msg = JSON.parse(ev.data);
    if (msg.id && pending.has(msg.id)) {
      const { resolve, reject } = pending.get(msg.id);
      pending.delete(msg.id);
      msg.error ? reject(new Error(msg.error.message)) : resolve(msg.result);
    } else if (msg.method && listeners.has(msg.method)) {
      for (const f of listeners.get(msg.method)) f(msg.params);
      listeners.delete(msg.method);
    }
  };
  const send = (method, params = {}) => new Promise((resolve, reject) => {
    pending.set(++id, { resolve, reject });
    ws.send(JSON.stringify({ id, method, params }));
  });
  const once = (method) => new Promise((resolve) => {
    if (!listeners.has(method)) listeners.set(method, []);
    listeners.get(method).push(resolve);
  });
  await send('Page.enable');
  const version = (await send('Runtime.evaluate', { expression: 'navigator.userAgent', returnByValue: true })).result.value;

  return {
    version: (/Chrome\/([\d.]+)/.exec(version) || [])[1] || version,
    // load opens url in a window of the given size and waits for its fonts.
    async load(url, width, height) {
      await send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: false });
      const loaded = once('Page.loadEventFired');
      await send('Page.navigate', { url });
      await loaded;
      await this.eval('document.fonts.ready.then(function () { return new Promise(function (r) { setTimeout(r, 600); }); })');
    },
    async eval(expression) {
      const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
      if (r.exceptionDetails) throw new Error(`${expression.slice(0, 60)}…: ${r.exceptionDetails.text}`);
      return r.result.value;
    },
    async screenshot() {
      return Buffer.from((await send('Page.captureScreenshot', { format: 'png' })).data, 'base64');
    },
    async close() {
      ws.close();
      const exited = proc.exitCode === null ? new Promise((r) => proc.once('exit', r)) : null;
      proc.kill();
      await exited;
      // Its helper processes may still be writing to the profile.
      rmSync(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 });
    },
  };
}
