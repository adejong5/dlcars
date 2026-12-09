// The few browser objects LCARdS's chart code reads, for a JavaScript engine
// with no page: CSS variables come from the server (setVars), timers do
// nothing (a chart is drawn once, without animation).

let vars = {};

/** setVars sets the CSS variables getComputedStyle answers with. */
export function setVars(v) {
  vars = v || {};
}

/** readVar is a CSS variable's value, or ''. */
export function readVar(name) {
  return vars[name] ?? '';
}

const element = {
  tagName: 'DLCARS-CHART',
  style: {},
  shadowRoot: null,
  appendChild() {},
  removeChild() {}
};

const g = /** @type {any} */ (globalThis);
g.window ??= g;
// ZRender reads the user agent to pick its environment: Node.js means a server
g.navigator ??= { userAgent: 'Node.js (Duotronic LCARS)', language: 'en' };
g.document ??= {
  documentElement: element,
  body: element,
  createElement: () => ({ style: {}, remove() {}, getContext: () => null })
};
g.getComputedStyle ??= () => ({ getPropertyValue: readVar, color: '' });
g.setTimeout ??= () => 0;
g.clearTimeout ??= () => {};
g.setInterval ??= () => 0;
g.clearInterval ??= () => {};
g.queueMicrotask ??= (fn) => Promise.resolve().then(fn);
g.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });

export { element };
