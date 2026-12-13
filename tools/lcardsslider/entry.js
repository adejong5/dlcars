// Duotronic LCARS's side of the slider bundle: LCARdS's slider card
// (lcards-slider.js) run as Home Assistant runs it. Its config is merged
// with its preset and checked against its schema by LCARdS's config
// manager, its templates are evaluated, and its own render draws it, with
// the entity's state handed over by the server. Everything that decides how
// a slider looks and what it sets is LCARdS's own code; keep this file to
// the card's glue, in the card's words. It also hands the server LCARdS's
// alert mode transform (dlcarsAlertVars), which recolors a theme as LCARdS
// recolors its own in an alert, and LCARdS's sound packs (dlcarsAlertSound),
// which name the file an alert plays.
//
// The card's control (a range input, or the overlay a vertical slider or a
// ring is dragged on) is taken out of the drawing and returned as its box
// and range: the page draws a control of its own there, and sends back the
// value, or where the overlay was touched.

import { setVars, readVar } from './shims.js';
import { TemplateResult, Unsafe } from './lit.js';
import { parseHTML } from 'linkedom';
import { LCARdSSlider } from '@lcards/cards/lcards-slider.js';
import { ComponentManager } from '@lcards/core/components/ComponentManager.js';
import { StylePresetManager } from '@lcards/core/presets/StylePresetManager.js';
import { ThemeManager } from '@lcards/core/themes/ThemeManager.js';
import { CoreConfigManager } from '@lcards/core/config-manager/index.js';
import { CoreValidationService } from '@lcards/core/validation-service/index.js';
import { LCARDS_SLIDERS_PACK } from '@lcards/core/packs/lcards-sliders-pack.js';
import { BUILTIN_THEMES_PACK } from '@lcards/core/packs/builtin-themes.js';
import { GREEN_ALERT_PALETTE } from '@lcards/core/themes/paletteInjector.js';
import {
  transformColorToAlertMode, resetAllAlertModeTransforms, loadAlertTransformsFromHelpers
} from '@lcards/core/themes/alertModeTransform.js';
import { BUILTIN_SOUNDS_PACK } from '@lcards/core/packs/lcards-default-sound-scheme.js';
import { LCARDS_BEEPS_PACK } from '@lcards/core/packs/lcards-beeps-pack.js';
import { LCARDS_ALERTS_PACK } from '@lcards/core/packs/lcards-alerts-pack.js';
import { LCARDS_POWER_PACK } from '@lcards/core/packs/lcards-power-pack.js';

/**
 * A slider to draw, from the server.
 * @typedef {Object} Request
 * @property {Record<string, any>} config - an lcards-slider card config, without its type
 * @property {{state: string, attributes: Record<string, any>}|null} state - the entity's state
 * @property {Record<string, {state: string, attributes: Record<string, any>}>} [states] - the
 *   states of the other entities it reads: those its settings name ({states.…} tokens,
 *   states['…']), and those its drawings asked for before (Result's missing)
 * @property {number} width - px
 * @property {number} height - px
 * @property {Record<string, string>} vars - CSS variables, for colors
 * @property {string} id - the slider's id: its drawing's element ids start with it
 * @property {string} page - the page's address, for references to those ids
 * @property {number} [value] - draw at this value: one being set
 * @property {{x: number, y: number, prev?: number}} [point] - where the control's
 *   overlay was touched, as fractions of its box; prev is the ring's last fraction
 * @property {boolean} [send] - also return the service call that sets the value
 */

/**
 * The drawing.
 * @typedef {Object} Result
 * @property {string} html - the card's markup, less its control
 * @property {Control|null} control - where its control goes; null when locked
 * @property {number} value - the value drawn, in the control's units
 * @property {number|null} fraction - a ring's value as a fraction of its sweep
 * @property {{domain: string, service: string, data: Record<string, any>}|null} call
 * @property {string[]} missing - the entities the card asked for that it wasn't given,
 *   such as one a template builds the id of (states['sensor.' + room]), sorted
 * @property {Record<string, {state: boolean, attributes: string[], all: boolean}>} reads - what
 *   was read of each entity given but its own that the card looked up: its state, its
 *   attributes by name (sorted), or all of it (its keys were listed); nothing more when
 *   it only looked it up
 * @property {string[]} errors - LCARdS's findings on the config
 * @property {string[]} warnings
 */

/**
 * @typedef {Object} Control
 * @property {'range'|'vertical'|'ring'} kind
 * @property {number} left - px, from the drawing's top left
 * @property {number} top
 * @property {number} width
 * @property {number} height
 * @property {number} min
 * @property {number} max
 * @property {number} step
 * @property {boolean} live - values are sent while dragging, not only on release
 */

// LCARdS's core, the part a slider reads: made once per engine.
let core;
let checked = null; // the config manager's result for the card being drawn

async function start() {
  const validationService = new CoreValidationService({ validateEntities: false, cacheResults: true, debug: false });
  const configManager = new CoreConfigManager();
  await configManager.initialize({ validationService });
  const themeManager = new ThemeManager();
  await themeManager.initialize([BUILTIN_THEMES_PACK], 'lcards-default');
  const stylePresetManager = new StylePresetManager();
  await stylePresetManager.initialize([LCARDS_SLIDERS_PACK]);
  const componentManager = new ComponentManager();
  await componentManager.initialize();
  configManager.themeManager = themeManager;
  configManager.stylePresetManager = stylePresetManager;
  const process = configManager.processConfig.bind(configManager);
  configManager.processConfig = async (...args) => (checked = await process(...args));
  /** @type {any} */ (window).lcards = {
    core: {
      configManager, themeManager, stylePresetManager, componentManager, validationService,
      getComponentManager: () => componentManager,
      getStylePresetManager: () => stylePresetManager,
      getThemeManager: () => themeManager,
      ingestHass() {}
    }
  };
  LCARdSSlider.registerSchema();
}

// LCARdS's palette, which its themes and presets name (--lcards-orange …),
// under the theme's own variables.
const palette = Object.fromEntries(Object.entries(GREEN_ALERT_PALETTE).map(([k, v]) => ['--lcards-' + k, v]));

// entityID is an entity's id, domain.object_id.
const entityID = /^[a-z0-9_]+\.[a-z0-9_]+$/;

/** draw draws a slider. @param {Request} req @returns {Promise<Result>} */
async function draw(req) {
  await (core ??= start());
  setVars({ ...palette, ...req.vars });
  const entityId = req.config.entity;
  let call = null;
  const given = {};
  for (const [id, st] of Object.entries(req.states || {})) given[id] = { entity_id: id, ...st };
  if (req.state && entityId) given[entityId] = { entity_id: entityId, ...req.state };
  // The card and its templates look entities up one at a time, so each one
  // asked for that wasn't given is noted: the server draws the slider with
  // it from then on. A part id (LCARdS's own scan of states['sensor.' + room]
  // finds 'sensor.') isn't an entity. Of each other entity given, what is
  // read is noted too, its state or attributes, or all of it when its keys
  // are listed: the server passes only that, and redraws only when it
  // changes.
  const missing = new Set();
  const reads = {};
  const readOf = (id) => (reads[id] ??= { state: false, attributes: new Set(), all: false });
  const listed = (id) => (t) => { readOf(id).all = true; return Reflect.ownKeys(t); };
  const wrapped = {};
  const wrap = (id, st) => {
    const attrs = st.attributes && typeof st.attributes === 'object'
      ? new Proxy(st.attributes, {
        get(t, k) { if (typeof k === 'string') readOf(id).attributes.add(k); return t[k]; },
        has(t, k) { if (typeof k === 'string') readOf(id).attributes.add(k); return k in t; },
        ownKeys: listed(id)
      })
      : st.attributes;
    return new Proxy(st, {
      get(t, k) {
        if (k === 'state') readOf(id).state = true;
        return k === 'attributes' ? attrs : t[k];
      },
      ownKeys: listed(id)
    });
  };
  const look = (k) => {
    if (typeof k !== 'string') return undefined;
    if (!Object.prototype.hasOwnProperty.call(given, k)) {
      if (entityID.test(k)) missing.add(k);
      return undefined;
    }
    if (k === entityId) return given[k]; // the card's own, read whole
    readOf(k); // looked up, if nothing more: still one the drawing asks for
    return (wrapped[k] ??= wrap(k, given[k]));
  };
  const states = new Proxy(given, {
    get(t, k) { return typeof k === 'string' ? look(k) : t[k]; },
    has(t, k) { look(k); return k in t; }
  });
  const hass = {
    states,
    locale: { language: 'en', number_format: 'language', time_format: 'language' },
    language: 'en',
    config: { unit_system: {} },
    callService: async () => {}
  };

  checked = null;
  const card = new LCARdSSlider();
  card.setConfig({ type: 'custom:lcards-slider', ...req.config, width: req.width, height: req.height });
  await card._configProcessingPromise;
  card.hass = hass;
  card._containerSize = { width: req.width, height: req.height };
  card._pushLiveValue = () => {}; // the page sends each value itself
  card.callService = async (domain, service, data) => { call = { domain, service, data }; };
  await card._loadSliderComponent();
  card._handleFirstUpdate?.();
  await card._processTemplates();

  const { min, max } = card._controlConfig;
  if (req.point) {
    card._renderCard(); // lays out the ring and the overlays
    const unit = { getBoundingClientRect: () => ({ left: 0, top: 0, width: 1, height: 1 }) };
    const at = { clientX: req.point.x, clientY: req.point.y, currentTarget: unit };
    if (card._ringLayout) {
      card._ringDragFraction = req.point.prev ?? null;
      card._setRingValueFromPoint(card._ringPoint(at));
    } else {
      card._verticalSliderOverlay = unit;
      card._updateVerticalSliderValue(at);
    }
  } else if (typeof req.value === 'number' && Number.isFinite(req.value)) {
    card._sliderValue = Math.max(Math.min(min, max), Math.min(Math.max(min, max), req.value));
  }
  if (req.send) await card._sendEntityValue(card._sliderValue);

  // A drawing is a still: it shows the value itself, not the start of the
  // tween LCARdS would run toward it.
  card._valueTween?.cancel?.();
  card._valueTween = null;
  card._pendingTween = false;
  card._displayValue = card._sliderValue;
  card._displayMarkerValues = [...(card._resolvedMarkerValues || [])];

  // updated(): what the card changes on the page once drawn
  const { document } = parseHTML('<!doctype html><html><body>' + toHTML(card._renderCard()) + '</body></html>');
  const body = document.body;
  card.shadowRoot = card.renderRoot = body;
  card._updateDynamicElements();

  let control = null;
  const overlay = body.querySelector('.slider-input-overlay, .ring-overlay');
  if (overlay) {
    const kind = overlay.classList.contains('ring-overlay') ? 'ring' : overlay.tagName === 'INPUT' ? 'range' : 'vertical';
    control = { kind, ...box(overlay.getAttribute('style') || ''), min: Number(min), max: Number(max), step: Number(card._controlConfig.step) || 1,
      live: !!card._controlConfig.liveUpdate };
    overlay.remove();
  }
  inert(body);
  absoluteDashes(body);
  ownIDs(body, req.id, req.page);
  resolveVars(body);

  const lines = (list) => (list || []).map((e) => e.formattedMessage || e.message || String(e));
  return {
    html: body.innerHTML,
    control,
    value: Number(card._sliderValue),
    fraction: card._ringDragFraction ?? null,
    call,
    missing: [...missing].sort(),
    reads: Object.fromEntries(Object.entries(reads).map(([id, r]) => [id, { state: r.state, attributes: [...r.attributes].sort(), all: r.all }])),
    errors: lines(checked?.errors),
    warnings: lines(checked?.warnings)
  };
}

// ── Lit templates, written out ──────────────────────────────────────────

const escape = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/"/g, '&quot;');

// A binding Lit handles as other than text: an event (@), property (.) or
// boolean attribute (?), at the end of the template text before it.
const special = /\s([@.?])([\w-]+)=("?)$/;

function toHTML(v) {
  if (v == null || v === false || typeof v === 'symbol' || typeof v === 'function') return '';
  if (v instanceof Unsafe) return String(v.markup);
  if (Array.isArray(v)) return v.map(toHTML).join('');
  if (!(v instanceof TemplateResult)) return escape(String(v));
  let out = '';
  let unquote = false;
  v.strings.forEach((s, i) => {
    if (unquote && s.startsWith('"')) s = s.slice(1);
    unquote = false;
    if (i === v.values.length) {
      out += s;
      return;
    }
    const m = s.match(special);
    if (!m) {
      out += s + toHTML(v.values[i]);
      return;
    }
    // events and properties are the live card's; a boolean attribute is written when true
    out += s.slice(0, m.index) + (m[1] === '?' && v.values[i] ? ' ' + m[2] : '');
    unquote = m[3] === '"';
  });
  return out;
}

// ── The drawing, made fit for a page ────────────────────────────────────

/** box reads an overlay's position from its style. */
function box(style) {
  const px = (name) => {
    const m = style.match(new RegExp('(?:^|[;\\s])' + name + '\\s*:\\s*(-?[\\d.]+)px'));
    return m ? Number(m[1]) : 0;
  };
  return { left: px('left'), top: px('top'), width: px('width'), height: px('height') };
}

/** inert takes out anything in the drawing that would run on the page. */
function inert(root) {
  for (const el of root.querySelectorAll('script')) el.remove();
  for (const el of root.querySelectorAll('*')) {
    for (const a of [...el.attributes]) {
      if (/^on/i.test(a.name) || /^\s*javascript:/i.test(a.value)) el.removeAttribute(a.name);
    }
  }
}

/**
 * absoluteDashes gives a path's dashes in its own units instead of fractions
 * of a pathLength, which Safari reads only from version 14. A ring's fill is
 * one circular arc ("M x y A r r 0 large sweep x y"), whose length is worked
 * out here; a path of any other shape keeps its pathLength.
 */
function absoluteDashes(root) {
  for (const el of root.querySelectorAll('path')) {
    const name = el.hasAttribute('pathLength') ? 'pathLength' : el.hasAttribute('pathlength') ? 'pathlength' : null;
    if (!name) continue;
    const total = Number(el.getAttribute(name));
    const len = arcLength(el.getAttribute('d'));
    if (!len || !(total > 0)) continue;
    const scale = (v) => v.trim().split(/[\s,]+/).map((x) => +(Number(x) * len / total).toFixed(3)).join(' ');
    for (const a of ['stroke-dasharray', 'stroke-dashoffset']) {
      const v = el.getAttribute(a);
      if (v && v !== 'none') el.setAttribute(a, scale(v));
    }
    el.removeAttribute(name);
  }
}

/** arcLength is the length of "M x y A r r rot large sweep x y", or 0. */
function arcLength(d) {
  const m = /^\s*M\s*([-\d.]+)[\s,]+([-\d.]+)\s*A\s*([-\d.]+)[\s,]+([-\d.]+)[\s,]+[-\d.]+[\s,]+([01])[\s,]*([01])[\s,]*([-\d.]+)[\s,]+([-\d.]+)\s*$/i.exec(d || '');
  if (!m) return 0;
  const [x0, y0, rx, ry, large, , x1, y1] = m.slice(1).map(Number);
  if (Math.abs(rx - ry) > 1e-6 || !(rx > 0)) return 0;
  const half = Math.min(1, Math.hypot(x1 - x0, y1 - y0) / (2 * rx));
  const angle = 2 * Math.asin(half);
  return rx * (large ? 2 * Math.PI - angle : angle);
}

/**
 * ownIDs starts the drawing's element ids with the slider's, as the card's
 * shadow root would keep them apart, and sends references to them through
 * the page's address (its <base href> would otherwise send them elsewhere).
 */
function ownIDs(root, prefix, page) {
  const ids = new Set();
  for (const el of root.querySelectorAll('[id]')) {
    ids.add(el.getAttribute('id'));
    el.setAttribute('id', prefix + '-' + el.getAttribute('id'));
  }
  const ref = (id) => (ids.has(id) ? page + '#' + prefix + '-' + id : '#' + id);
  for (const el of root.querySelectorAll('*')) {
    for (const a of [...el.attributes]) {
      let v = a.value;
      if (v.includes('url(#')) v = v.replace(/url\(#([^)]+)\)/g, (_m, id) => 'url(' + ref(id) + ')');
      if ((a.name === 'href' || a.name === 'xlink:href') && v.startsWith('#')) v = ref(v.slice(1));
      if (v !== a.value) el.setAttribute(a.name, v);
    }
  }
}

// var(--name, fallback), its fallback holding at most one level of brackets
const cssVar = /var\(\s*(--[\w-]+)\s*(?:,((?:[^()]|\([^()]*\))*))?\)/g;

/** resolved is a CSS value with its variables replaced by theirs. */
function resolved(value) {
  for (let i = 0; i < 8 && value.includes('var('); i++) {
    value = value.replace(cssVar, (_m, name, fallback) => readVar(name).trim() || (fallback ?? '').trim());
  }
  return value;
}

/**
 * resolveVars writes the drawing's CSS variables out as the theme's values,
 * so the page needs none of LCARdS's names.
 */
function resolveVars(root) {
  for (const el of root.querySelectorAll('*')) {
    for (const a of [...el.attributes]) {
      if (a.value.includes('var(')) el.setAttribute(a.name, resolved(a.value));
    }
    if (el.tagName === 'STYLE' || el.tagName === 'style') el.textContent = resolved(el.textContent);
  }
}

// ── The engine's entry points ───────────────────────────────────────────

let result = null;

/**
 * dlcarsSlider starts drawing a slider from a JSON Request; the drawing
 * is finished once the engine has run its pending jobs, and
 * dlcarsSliderResult returns it.
 */
globalThis.dlcarsSlider = function (json) {
  result = null;
  draw(JSON.parse(json)).then(
    (r) => { result = JSON.stringify(r); },
    (e) => { result = JSON.stringify({ error: String((e && e.stack) || e) }); }
  );
};

/** dlcarsSliderResult is the last drawing as JSON, or '' while unfinished. */
globalThis.dlcarsSliderResult = function () {
  return result ?? '';
};

/**
 * dlcarsAlertVars recolors CSS variables for an alert mode as LCARdS
 * recolors its theme: with its own transform, tuned by the Alert Mode Lab's
 * helpers as LCARdS reads them. In: {vars, mode, helpers}, helpers by their
 * names less "input_number.lcards_" (alert_lab_red_hue …) with their states.
 * Out: the variables the mode changes, with their new values.
 */
globalThis.dlcarsAlertVars = function (json) {
  const { vars, mode, helpers } = JSON.parse(json);
  resetAllAlertModeTransforms();
  loadAlertTransformsFromHelpers({
    helperExists: (key) => Object.prototype.hasOwnProperty.call(helpers, key),
    getHelperValue: (key) => helpers[key]
  });
  const out = {};
  for (const [name, value] of Object.entries(vars)) {
    const v = transformColorToAlertMode(value, mode);
    if (v !== value) out[name] = v;
  }
  return JSON.stringify(out);
};

// LCARdS's built-in sounds: every pack's audio assets, and its schemes.
const soundPacks = [BUILTIN_SOUNDS_PACK, LCARDS_BEEPS_PACK, LCARDS_ALERTS_PACK, LCARDS_POWER_PACK];
const soundAssets = Object.assign({}, ...soundPacks.map((p) => p.audio_assets || {}));
const soundSchemes = Object.assign({}, ...soundPacks.map((p) => p.sound_schemes || {}));

/**
 * dlcarsAlertSound is the file LCARdS's SoundManager plays for a sound
 * event (alert_red, alert_clear, ...), as its play() resolves it: the
 * per-event overrides (global, then the user's, then the device's, the
 * global ones left out under a custom scheme), else the active scheme;
 * null in either silences it. The active scheme is the first of schemes
 * that is 'none' or exists (built in, or custom: from custom_sound_schemes).
 * Answers {"url": "/lcards/sounds/..."}, the url "" for silence, or with
 * "unsupported" a media library sound.
 * @param {string} json - {event, schemes, custom, overrides: [global, user, device]}
 * @returns {string}
 */
globalThis.dlcarsAlertSound = function (json) {
  const { event, schemes = [], custom = {}, overrides = [] } = JSON.parse(json);
  const all = { ...soundSchemes, ...(custom || {}) };
  const name = schemes.find((n) => n === 'none' || (n && n in all)) || 'none';
  const [global, user, device] = overrides;
  const merged = { ...(name.startsWith('custom:') ? {} : global || {}), ...(user || {}), ...(device || {}) };
  let key;
  if (event in merged) {
    key = merged[event];
  } else {
    key = (all[name] || {})[event];
  }
  if (!key) return JSON.stringify({ url: '' });
  if (key.startsWith('media-source://')) return JSON.stringify({ url: '', unsupported: key });
  if (/^(\/|https?:\/\/)/.test(key)) return JSON.stringify({ url: key });
  return JSON.stringify({ url: (soundAssets[key] && soundAssets[key].url) || '' });
};
