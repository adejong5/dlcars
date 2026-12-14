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
  // A state's attributes come from Go when first read (dlcarsAttrs): a
  // template that reads only states, over many, doesn't pay for them.
  function withAttrs(id, st) {
    if (!hasOwn.call(st, 'attributes')) {
      var j = dlcarsAttrs(id);
      st.attributes = j ? JSON.parse(j) : {};
    }
    return st;
  }
  function wrap(id, st) {
    var attrs;
    function attributes() {
      if (attrs === undefined) {
        var a = withAttrs(id, st).attributes;
        attrs = a && typeof a === 'object'
          ? new Proxy(a, {
            get: function (t, k) { if (typeof k === 'string') readOf(id).attributes[k] = true; return t[k]; },
            has: function (t, k) { if (typeof k === 'string') readOf(id).attributes[k] = true; return k in t; },
            ownKeys: function (t) { readOf(id).all = true; return Reflect.ownKeys(t); }
          })
          : a;
      }
      return attrs;
    }
    return new Proxy(st, {
      get: function (t, k) {
        if (k === 'attributes') return attributes();
        if (k === 'state') readOf(id).state = true;
        else if (k !== 'entity_id' && typeof k === 'string') readOf(id).all = true;
        return t[k];
      },
      has: function (t, k) { if (k === 'attributes') return true; return k in t; },
      ownKeys: function (t) { readOf(id).all = true; withAttrs(id, t); return Reflect.ownKeys(t); },
      getOwnPropertyDescriptor: function (t, k) {
        if (k === 'attributes') withAttrs(id, t);
        return Reflect.getOwnPropertyDescriptor(t, k);
      }
    });
  }
  // A state as it is, its attributes coming when first read: once a
  // template has listed every state, any change runs it again, so what it
  // reads of each needn't be noted.
  function plain(id, st) {
    if (!hasOwn.call(st, 'attributes')) {
      Object.defineProperty(st, 'attributes', {
        configurable: true, enumerable: true,
        get: function () {
          var j = dlcarsAttrs(id), a = j ? JSON.parse(j) : {};
          Object.defineProperty(st, 'attributes', { value: a, writable: true, enumerable: true, configurable: true });
          return a;
        }
      });
    }
    return st;
  }
  function get(k) {
    if (typeof k !== 'string') return undefined;
    var st = lookup(k);
    if (st === undefined) {
      if (!every && entityID.test(k)) missing[k] = true;
      return undefined;
    }
    if (hasOwn.call(wrapped, k)) return wrapped[k];
    if (every) return plain(k, st);
    readOf(k);
    return (wrapped[k] = wrap(k, st));
  }
  // Listing every state fetches them all at once, without attributes.
  var ids;
  function list() {
    if (ids === undefined) {
      every = true;
      var all = JSON.parse(dlcarsStates());
      ids = [];
      for (var i = 0; i < all.length; i++) {
        var a = all[i];
        ids.push(a[0]);
        if (!hasOwn.call(cache, a[0])) cache[a[0]] = { entity_id: a[0], state: a[1], last_updated: a[2] };
      }
    }
    return ids.slice();
  }
  var states = new Proxy({}, {
    get: function (t, k) { return get(k); },
    has: function (t, k) { return get(k) !== undefined; },
    ownKeys: function () { return list(); },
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
  // A template that listed every state runs again on any change: what it
  // read of each isn't needed.
  out.reads = {};
  if (!every) for (var id in reads) {
    var r = reads[id];
    out.reads[id] = { state: r.state, attributes: Object.keys(r.attributes).sort(), all: r.all };
  }
  out.missing = Object.keys(missing).sort();
  out.every = every;
  out.time = time;
  return JSON.stringify(out);
};
})();`
