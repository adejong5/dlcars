// The browser LCARdS's slider card expects, for a JavaScript engine with no
// page: elements that hold attributes and ignore events, a document and
// DOMParser from linkedom (the card edits its SVG as a DOM), CSS variables
// from the server (setVars), and observers and timers that do nothing (a
// slider is drawn once, without animation).

import { DOMParser, parseHTML } from 'linkedom';

let vars = {};

/** setVars sets the CSS variables getComputedStyle answers with. */
export function setVars(v) {
  vars = v || {};
}

/** readVar is a CSS variable's value, or ''. */
export function readVar(name) {
  return vars[name] ?? '';
}

const noop = () => {};

/** The element a card is: attributes kept, events and layout ignored. */
class Element {
  constructor() {
    this.style = { setProperty: noop, removeProperty: noop, getPropertyValue: () => '' };
    this.dataset = {};
    this.classList = { add: noop, remove: noop, contains: () => false, toggle: noop };
    this._attributes = {};
  }
  setAttribute(k, v) { this._attributes[k] = String(v); }
  getAttribute(k) { return this._attributes[k] ?? null; }
  removeAttribute(k) { delete this._attributes[k]; }
  hasAttribute(k) { return k in this._attributes; }
  toggleAttribute(k, on) { if (on ?? !(k in this._attributes)) this._attributes[k] = ''; else delete this._attributes[k]; }
  addEventListener() {}
  removeEventListener() {}
  dispatchEvent() { return true; }
  querySelector() { return null; }
  querySelectorAll() { return []; }
  appendChild(c) { return c; }
  removeChild(c) { return c; }
  contains() { return false; }
  closest() { return null; }
  attachShadow() { return new Element(); }
  getRootNode() { return g.document; }
  getBoundingClientRect() { return { x: 0, y: 0, width: 0, height: 0, top: 0, left: 0, right: 0, bottom: 0 }; }
  get isConnected() { return false; }
  get parentElement() { return null; }
  get parentNode() { return null; }
}

class Observer {
  observe() {}
  unobserve() {}
  disconnect() {}
  takeRecords() { return []; }
}

const g = /** @type {any} */ (globalThis);
g.window ??= g;
g.addEventListener ??= noop;
g.removeEventListener ??= noop;
g.dispatchEvent ??= () => true;
g.HTMLElement ??= Element;
g.Element ??= Element;
g.Node ??= Element;
g.customElements ??= { define: noop, get: () => undefined, whenDefined: () => Promise.resolve() };
g.document ??= parseHTML('<!doctype html><html><head></head><body></body></html>').document;
g.DOMParser ??= DOMParser;
g.XMLSerializer ??= class { serializeToString(node) { return node.outerHTML ?? String(node); } };
g.getComputedStyle ??= () => ({ getPropertyValue: readVar });
g.ResizeObserver ??= Observer;
g.MutationObserver ??= Observer;
g.IntersectionObserver ??= Observer;
g.requestAnimationFrame ??= () => 0;
g.cancelAnimationFrame ??= noop;
g.matchMedia ??= () => ({ matches: false, addEventListener: noop, removeEventListener: noop, addListener: noop, removeListener: noop });
g.navigator ??= { userAgent: 'Duotronic LCARS', language: 'en' };
g.location ??= { href: 'http://localhost/', origin: 'http://localhost', search: '', pathname: '/', hash: '' };
g.localStorage ??= { getItem: () => null, setItem: noop, removeItem: noop };
g.sessionStorage ??= g.localStorage;
g.CSS ??= { supports: () => false, escape: (s) => s };
g.Event ??= class { constructor(type, init) { this.type = type; Object.assign(this, init); } };
g.CustomEvent ??= class extends g.Event { constructor(type, init) { super(type, init); this.detail = init?.detail; } };
