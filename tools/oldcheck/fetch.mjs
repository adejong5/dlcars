// Downloads each old Chromium in browsers.mjs into browsers/ (ignored by
// git), once. Linux x64 only: the snapshots are per platform.
import { existsSync, mkdirSync, writeFileSync, rmSync } from 'fs';
import { join } from 'path';
import { execFileSync } from 'child_process';
import { browsers, dir, executable, url } from './browsers.mjs';

if (process.platform !== 'linux' || process.arch !== 'x64') {
  console.error('oldcheck needs Linux x64: the old Chromium builds are Linux snapshots');
  process.exit(1);
}

for (const b of browsers) {
  if (existsSync(executable(b))) continue;
  console.log(`downloading ${b.name} (Chromium snapshot ${b.position})…`);
  const res = await fetch(url(b));
  if (!res.ok) {
    console.error(`${url(b)}: ${res.status}`);
    process.exit(1);
  }
  mkdirSync(dir(b), { recursive: true });
  const zip = join(dir(b), 'chrome-linux.zip');
  writeFileSync(zip, Buffer.from(await res.arrayBuffer()));
  execFileSync('unzip', ['-q', '-o', zip, '-d', dir(b)]);
  rmSync(zip);
  console.log(`${b.name}: ${executable(b)}`);
}
