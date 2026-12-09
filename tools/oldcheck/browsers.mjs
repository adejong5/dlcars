// The old browsers oldcheck renders with, as Chromium snapshot builds
// (https://commondatastorage.googleapis.com/chromium-browser-snapshots/).
// A snapshot is named by its position on Chromium's main branch; take the
// milestone's "chromium_main_branch_position" from
// https://chromiumdash.appspot.com/fetch_milestones?mstone=N and use the
// nearest snapshot at or below it, which lays pages out as that milestone.
import { fileURLToPath } from 'url';
import { dirname, join } from 'path';

export const here = dirname(fileURLToPath(import.meta.url));

export const browsers = [
  // Chrome 103 (mid-2022): the last Chrome of Chromebooks whose updates
  // ended then, which make cheap wall displays.
  { name: 'chrome-103', position: '1002910' },
];

export const dir = (b) => join(here, 'browsers', b.name);
export const executable = (b) => join(dir(b), 'chrome-linux', 'chrome');
export const url = (b) =>
  `https://commondatastorage.googleapis.com/chromium-browser-snapshots/Linux_x64/${b.position}/chrome-linux.zip`;
