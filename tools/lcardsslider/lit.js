// A stand-in for Lit, which LCARdS's cards are written with. The card is
// rendered once per drawing, not mounted: a template is kept as its strings
// and values, and toHTML (entry.js) writes it out. Directives return what
// they would show.

export class TemplateResult {
  constructor(strings, values) {
    this.strings = strings;
    this.values = values;
  }
}

/** Raw markup a template shows as is (unsafeHTML, unsafeSVG). */
export class Unsafe {
  constructor(markup) {
    this.markup = markup;
  }
}

export const html = (strings, ...values) => new TemplateResult(strings, values);
export const svg = html;
export const css = (strings) => ({ cssText: strings.join('') });
export const unsafeCSS = (s) => ({ cssText: String(s) });
export const nothing = Symbol('nothing');
export const noChange = Symbol('noChange');
export const unsafeHTML = (s) => new Unsafe(s);
export const unsafeSVG = (s) => new Unsafe(s);
export const render = () => {};

export class LitElement extends HTMLElement {
  constructor() {
    super();
    this.renderRoot = null;
    this.shadowRoot = null;
    this.updateComplete = Promise.resolve(true);
  }
  requestUpdate() {}
  connectedCallback() {}
  disconnectedCallback() {}
}
export const ReactiveElement = LitElement;

// Directives
export const keyed = (_key, v) => v;
export const ref = () => nothing;
export const createRef = () => ({ value: undefined });
export const styleMap = (o) => Object.entries(o || {}).map(([k, v]) => `${k}:${v}`).join(';');
export const classMap = (o) => Object.entries(o || {}).filter(([, v]) => v).map(([k]) => k).join(' ');
export const repeat = (items, keyOrTemplate, template) => [...(items || [])].map(template || keyOrTemplate);
export const ifDefined = (v) => (v === undefined ? nothing : v);
export const live = (v) => v;
export const until = (...values) => values[values.length - 1];
export const guard = (_deps, f) => f();
export const cache = (v) => v;
export const when = (c, t, f) => (c ? t() : f?.());
export const map = (items, f) => [...(items || [])].map(f);
export const directive = () => () => nothing;
export class Directive {}
export class AsyncDirective {}
export const PartType = {};

// Decorators
export const customElement = () => (c) => c;
export const property = () => () => {};
export const state = () => () => {};
export const query = () => () => {};
