package tpl

// script runs a JavaScript template as LCARdS runs its cards' (its
// _safeEvalCode): the code is a function's body given entity, config,
// hass, states, user, variables and theme, and its result is a string
// ("" for none). States are looked up from Go one at a time
// (dlcarsState), so a template that builds an id gets it; what it reads of
// each is noted, as is an id it asked for that Home Assistant doesn't have,
// listing every state (every), and reading the clock (time). Variables
// (varsJSON) are values, or templates' results, read as states. The result
// is JSON: value or error, and reads, missing, every and time.
const script = `(function () {
var entityID = /^[a-z0-9_]+\.[a-z0-9_]+$/;
var fns = {};
var hasOwn = Object.prototype.hasOwnProperty;

globalThis.dlcarsRun = function (code, entityId, varsJSON) {
  var reads = {}, missing = {}, every = false, time = false;
  var cache = {}, wrapped = {};
  function readOf(id) {
    return reads[id] || (reads[id] = { state: false, attributes: {}, all: false });
  }
  function lookup(id) {
    if (!hasOwn.call(cache, id)) {
      var j = dlcarsState(id);
      cache[id] = j ? JSON.parse(j) : undefined;
    }
    return cache[id];
  }
  function listed(id) {
    return function (t) { readOf(id).all = true; return Reflect.ownKeys(t); };
  }
  function wrap(id, st) {
    var attrs = st.attributes && typeof st.attributes === 'object'
      ? new Proxy(st.attributes, {
        get: function (t, k) { if (typeof k === 'string') readOf(id).attributes[k] = true; return t[k]; },
        has: function (t, k) { if (typeof k === 'string') readOf(id).attributes[k] = true; return k in t; },
        ownKeys: listed(id)
      })
      : st.attributes;
    return new Proxy(st, {
      get: function (t, k) {
        if (k === 'state') readOf(id).state = true;
        else if (k !== 'attributes' && k !== 'entity_id' && typeof k === 'string') readOf(id).all = true;
        return k === 'attributes' ? attrs : t[k];
      },
      ownKeys: listed(id)
    });
  }
  function get(k) {
    if (typeof k !== 'string') return undefined;
    var st = lookup(k);
    if (st === undefined) {
      if (entityID.test(k)) missing[k] = true;
      return undefined;
    }
    readOf(k);
    return wrapped[k] || (wrapped[k] = wrap(k, st));
  }
  var states = new Proxy({}, {
    get: function (t, k) { return get(k); },
    has: function (t, k) { return get(k) !== undefined; },
    ownKeys: function () { every = true; return JSON.parse(dlcarsStateIDs()); },
    getOwnPropertyDescriptor: function (t, k) {
      var v = get(k);
      return v === undefined ? undefined : { value: v, writable: false, enumerable: true, configurable: true };
    }
  });
  var clock = new Proxy(Date, {
    construct: function (T, a, nt) { if (a.length === 0) time = true; return Reflect.construct(T, a, nt); },
    apply: function (T, self, a) { time = true; return T.apply(self, a); },
    get: function (T, k) { if (k === 'now') time = true; return T[k]; }
  });
  // A variable is its value, or a template's result (dlcarsVar), which is
  // read like a state.
  var defs = JSON.parse(varsJSON || '{}');
  var variables = new Proxy({}, {
    get: function (t, k) {
      if (typeof k !== 'string' || !hasOwn.call(defs, k)) return undefined;
      var d = defs[k];
      if (d.id === undefined) return d.value;
      readOf(d.id).state = true;
      var v = dlcarsVar(d.id);
      return v == null ? undefined : v;
    },
    has: function (t, k) { return typeof k === 'string' && hasOwn.call(defs, k); },
    ownKeys: function () { return Object.keys(defs); },
    getOwnPropertyDescriptor: function (t, k) {
      if (typeof k !== 'string' || !hasOwn.call(defs, k)) return undefined;
      return { value: variables[k], writable: false, enumerable: true, configurable: true };
    }
  });
  var out = {};
  try {
    var f = fns[code] || (fns[code] = new Function('entity', 'config', 'hass', 'states', 'user', 'variables', 'theme',
      'Math', 'String', 'Number', 'Boolean', 'parseFloat', 'parseInt', 'Array', 'Object', 'Date', code));
    var entity = entityId ? get(entityId) : undefined;
    var hass = { states: states, user: {} };
    var v = f(entity, {}, hass, states, {}, variables, {}, Math, String, Number, Boolean, parseFloat, parseInt, Array, Object, clock);
    out.value = v == null ? '' : String(v);
  } catch (e) {
    out.error = String(e && e.message !== undefined ? e.message : e);
  }
  out.reads = {};
  for (var id in reads) {
    var r = reads[id];
    out.reads[id] = { state: r.state, attributes: Object.keys(r.attributes).sort(), all: r.all };
  }
  out.missing = Object.keys(missing).sort();
  out.every = every;
  out.time = time;
  return JSON.stringify(out);
};
})();`
