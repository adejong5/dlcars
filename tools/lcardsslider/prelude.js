// What QuickJS lacks that the bundle's modules use as they load, before any
// of its own code runs: console, timers and atob (the HTML entity decoder's
// tables are base64).
var g = globalThis;
g.console = g.console || (function () {
  var quiet = function () {};
  return { log: quiet, info: quiet, warn: quiet, error: quiet, debug: quiet, trace: quiet, group: quiet,
    groupCollapsed: quiet, groupEnd: quiet, table: quiet, time: quiet, timeEnd: quiet, assert: quiet };
})();
g.setTimeout = g.setTimeout || function () { return 0; };
g.clearTimeout = g.clearTimeout || function () {};
g.setInterval = g.setInterval || function () { return 0; };
g.clearInterval = g.clearInterval || function () {};
g.queueMicrotask = g.queueMicrotask || function (f) { Promise.resolve().then(f); };
g.performance = g.performance || { now: function () { return Date.now(); } };
g.atob = g.atob || function (s) {
  var abc = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/', out = '', bits = 0, n = 0;
  for (var i = 0; i < s.length; i++) {
    var v = abc.indexOf(s.charAt(i));
    if (v < 0) continue;
    bits = (bits << 6) | v;
    n += 6;
    if (n >= 8) {
      n -= 8;
      out += String.fromCharCode((bits >> n) & 255);
    }
  }
  return out;
};

// QuickJS never frees a WeakMap entry whose value refers back to its key, and
// linkedom keeps a node's style, class list and window that way: every
// document it parsed would stay in memory. This WeakMap keeps each value on
// its key, in a property only the map knows, so the cycle collector frees the
// two together. A key that can't take a property goes in a real WeakMap.
g.WeakMap = (function (Native) {
  var n = 0;
  var own = Object.prototype.hasOwnProperty;
  function WeakMap(entries) {
    if (!(this instanceof WeakMap)) throw new TypeError('WeakMap needs new');
    this._key = Symbol('WeakMap ' + n++);
    this._rest = new Native();
    if (entries) for (var e of entries) this.set(e[0], e[1]);
  }
  var holds = function (m, k) { return (typeof k === 'object' || typeof k === 'function') && k !== null && own.call(k, m._key); };
  WeakMap.prototype.set = function (k, v) {
    if (holds(this, k)) k[this._key] = v;
    else if ((typeof k === 'object' || typeof k === 'function') && k !== null && Object.isExtensible(k)) {
      Object.defineProperty(k, this._key, { value: v, writable: true, configurable: true });
    } else this._rest.set(k, v);
    return this;
  };
  WeakMap.prototype.get = function (k) { return holds(this, k) ? k[this._key] : this._rest.get(k); };
  WeakMap.prototype.has = function (k) { return holds(this, k) || this._rest.has(k); };
  WeakMap.prototype['delete'] = function (k) { return holds(this, k) ? delete k[this._key] : this._rest['delete'](k); };
  return WeakMap;
})(g.WeakMap);
