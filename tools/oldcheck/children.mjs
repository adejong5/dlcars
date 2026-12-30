// The browsers and the server stop with oldcheck, however it ends. Stopped
// by a signal, node exits without running finally blocks, which would leave
// them running and their temporary folders behind.
import { rmSync } from 'fs';
import { constants } from 'os';

const procs = new Set();
const dirs = new Set();

// track has proc stopped when oldcheck exits, if it is still running.
export function track(proc) {
  procs.add(proc);
  proc.once('exit', () => procs.delete(proc));
  return proc;
}

// trackDir has dir removed when oldcheck exits, if it is still there.
export function trackDir(dir) {
  dirs.add(dir);
  return dir;
}

process.on('exit', () => {
  for (const p of procs) p.kill('SIGKILL');
  for (const d of dirs) rmSync(d, { recursive: true, force: true });
});
for (const sig of ['SIGINT', 'SIGTERM', 'SIGHUP']) {
  process.on(sig, () => process.exit(128 + constants.signals[sig]));
}
