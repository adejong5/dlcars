// The documentation's pictures (docshots.mjs takes them): one scene each,
// written to docs/img/<name>.webp.
//
// A scene names its site file (from this folder), the page (`page`, a path
// of that site) or the address (`url`), the browser window (`viewport`, CSS
// pixels), and what to keep:
//
//   demo      a part of the component demo (/_/components), by its heading
//   selector  an element (CSS; `nth` picks one of several)
//   union     the box round every element the selectors find (`pad` px
//             more on each side)
//   (none)    the whole window
//
// It may also set the server's `theme`, give its page a `screen` size (the
// window should match), make Home Assistant `calls` on the mock data first
// ([domain, service, entity, data]; input_select.select_option sets any
// entity's state), hold animations `at` ms in, show only the kept element
// (`isolate`, hiding the frame drawn behind it), and mark a `weather`
// place, to warn when it's dark there.

const example = '../../examples/site.yaml'; // the committed example site
const showcase = '../showcase/site.yaml'; // the README tour's site
const docs = 'docs.yaml'; // this folder's own scenes
const hd = { width: 1920, height: 1080 };
const demo = { site: example, url: '/_/components', viewport: { width: 1021, height: 900 } };
const sf = { lat: 37.8, lon: -122.4 }; // where the weather scenes look down
const alertOn = ['input_select', 'select_option', 'binary_sensor.demo_weather_alert', { option: 'on' }];

export const scenes = [
  // the component demo, in a window that makes its renders 786px wide
  { name: 'lcarsbar', ...demo, demo: 'Text bar' },
  { name: 'pillgauge', ...demo, demo: 'Pill gauge' },
  { name: 'barchart', ...demo, demo: 'Bar chart' },
  { name: 'levelmeter', ...demo, demo: 'Level meter' },
  { name: 'datacascade', ...demo, demo: 'Data cascade', at: 1500 }, // every group lit
  { name: 'colors', ...demo, demo: 'Colors' },
  { name: 'animations', ...demo, demo: 'Animations' },
  { name: 'toggle', ...demo, demo: 'Toggle' },
  { name: 'accordion', ...demo, demo: 'Accordion' },
  { name: 'bezel', ...demo, demo: 'Bezel (elbow frame)' },
  { name: 'imageframe', ...demo, demo: 'Image frame' },
  { name: 'gallery', ...demo, demo: 'Gallery' },
  // the button row two to a row, as on a screen wider than 1300px
  { name: 'navbuttons', ...demo, viewport: { width: 1400, height: 900 }, selector: '.demo-render .btn-row' },

  // the example site's operations page, and parts of it
  { name: 'layout-standard', site: example, page: 'ops', viewport: hd },
  { name: 'side-panels', site: example, page: 'ops', viewport: hd, selector: '.sidebar' },
  { name: 'status-pillbox', site: example, page: 'ops', viewport: hd, selector: '.dash-cols .pillbox', nth: 0 },
  { name: 'control-cluster', site: example, page: 'ops', viewport: hd, selector: '.dash-sec.bezel-box' },

  // the tour's bridge page on a PADD
  {
    name: 'layout-padd', site: showcase, theme: 'lower-decks-padd', page: 'bridge',
    screen: '1024x1366', viewport: { width: 1024, height: 1366 },
  },

  // sections of this folder's site, each page laid out so its columns have
  // the picture's width
  { name: 'charts', site: docs, isolate: true, page: 'charts', viewport: hd, selector: '.dash-cols' },
  { name: 'value-charts', site: docs, isolate: true, page: 'values', viewport: hd, selector: '.dash-cols' },
  { name: 'chart', site: docs, isolate: true, page: 'chart', screen: '858x1080', viewport: { width: 858, height: 1080 }, selector: '.col' },
  {
    name: 'sliders', site: docs, isolate: true, page: 'sliders', screen: '1294x1080', viewport: { width: 1294, height: 1080 }, selector: '.dash-cols',
    calls: [
      ['light', 'turn_on', 'light.bridge', { brightness: 214 }],
      ['light', 'turn_on', 'light.ready_room', { brightness: 184 }],
      ['cover', 'open_cover', 'cover.shuttle_bay'],
      ['cover', 'set_cover_position', 'cover.shuttle_bay', { position: 60 }],
      ['fan', 'turn_on', 'fan.co2_scrubbers'],
      ['media_player', 'volume_set', 'media_player.comms', { volume_level: 0.45 }],
    ],
  },
  { name: 'pictures', site: docs, isolate: true, page: 'pictures', screen: '1459x1080', viewport: { width: 1459, height: 1080 }, selector: '.dash-cols' },
  { name: 'weather', site: docs, isolate: true, page: 'weather', screen: '1225x1080', viewport: { width: 1225, height: 1080 }, selector: '.col', nth: 0, calls: [alertOn], weather: sf },
  { name: 'weather-compact', site: docs, isolate: true, page: 'weather', screen: '1225x1080', viewport: { width: 1225, height: 1080 }, selector: '.col', nth: 1, calls: [alertOn], weather: sf },
  { name: 'weather-profile', site: docs, isolate: true, page: 'profile', screen: '1027x1080', viewport: { width: 1027, height: 1080 }, selector: '.col', calls: [alertOn], weather: sf },
  { name: 'weather-frame', site: docs, isolate: true, page: 'frame', viewport: hd, selector: '.col', calls: [alertOn], weather: sf },
  { name: 'meter-row', site: docs, isolate: true, page: 'meters', screen: '999x1080', viewport: { width: 999, height: 1080 }, selector: '.col' },
  {
    name: 'readoutstack', site: docs, isolate: true, page: 'readouts', screen: '690x1080', viewport: { width: 690, height: 1080 }, selector: '.col',
    calls: [
      ['input_select', 'select_option', 'sensor.deck_2_temperature', { option: '63' }],
      ['input_select', 'select_option', 'sensor.core_load', { option: '88' }],
      ['input_select', 'select_option', 'sensor.aux_load', { option: 'unknown' }],
    ],
  },
  {
    name: 'quick-controls', site: docs, isolate: true, page: 'bridge', viewport: hd, union: ['.head-ctl .toggle-slot'], pad: 6,
    calls: [['switch', 'turn_on', 'switch.shields'], ['input_boolean', 'turn_off', 'input_boolean.red_alert']],
  },
  { name: 'text-bar-end', site: docs, isolate: true, page: 'bridge', screen: '657x1080', viewport: { width: 657, height: 1080 }, selector: '.dash-sec .text-bar' },
];

// docs/img/themes.webp: the tour's bridge page in every theme.
export const themes = {
  site: showcase,
  page: 'bridge',
  width: 1600, // the montage's, five pages to a row
  quality: 80, // a photo-like montage: lossless is far larger
  gap: 11,
  list: [
    'classic', 'lower-decks', 'lower-decks-padd', 'nemesis-blue',
    'ha-lcars-25c', 'ha-lcars-breen', 'ha-lcars-cardassia', 'ha-lcars-classic', 'ha-lcars-default',
    'ha-lcars-kronos', 'ha-lcars-lower-decks-i', 'ha-lcars-lower-decks-ii', 'ha-lcars-modern',
    'ha-lcars-navigation', 'ha-lcars-nemesis-blue', 'ha-lcars-picard-i', 'ha-lcars-picard-ii',
    'ha-lcars-red-alert', 'ha-lcars-romulus', 'ha-lcars-tng', 'ha-lcars-tngbuttons',
    'ha-lcars-transporter', 'ha-lcars-zeldaar', 'lcards-picard-blue-accent', 'lcards-picard-red-accent',
  ],
};

// The Duotronic Core's pages, 1280px wide, on a server of their own that
// serves the example site as site/site.yaml and pairs consoles over HTTPS
// (kiosk.example.com, from a made-up Example CA). One console, named
// below, is paired and another waits; `console` pages are that console's.
// The broken scene comes last: its site file with the first text swapped
// for the second.
export const core = Object.assign([
  { name: 'core-consoles', url: '/_/consoles' },
  { name: 'core-pages', url: '/_/pages' },
  { name: 'core-status', url: '/_/status', console: true },
  { name: 'core-lcars', url: '/', broken: ['{ name: Shields, entity:', '{ name: Shields, entiy:'] },
], {
  site: example,
  console: 'Bridge console',
  agent: 'Mozilla/5.0 (X11; CrOS x86_64 14816.131.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/103.0.5060.132 Safari/537.36',
});
