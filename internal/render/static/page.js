// The pages' own script, one file so that a Content-Security-Policy can
// allow scripts from this server alone (script-src 'self', decisions/0024):
// no page has an inline script or event handler. It runs deferred, after
// htmx and before the page's first requests.
//
// Plain ES5, for old browsers (decisions/0001).
(function () {
  // The alert's sound (internal/server/sound.go): an answer that moves the
  // page to a new alert mode may name one to play. Each step is guarded,
  // as an old browser may have no Audio, no MP3, or no promise from play;
  // what came of it goes back to the server for the Consoles tab: played,
  // blocked (the browser plays sound only after a tap on the page) or
  // unsupported.
  function soundSays(status) {
    if (window.htmx) htmx.ajax('POST', '_/sound-status', { values: { status: status }, swap: 'none' });
  }
  var SOUND_TYPES = { mp3: 'audio/mpeg', ogg: 'audio/ogg', wav: 'audio/wav', m4a: 'audio/mp4' };
  document.addEventListener('dlcars-sound', function (e) {
    var d = e.detail || {}, a, p;
    var type = SOUND_TYPES[String(d.src).split('?')[0].split('.').pop().toLowerCase()];
    try { a = new Audio(); } catch (x) { soundSays('unsupported'); return; }
    if (!a.canPlayType || (type && !a.canPlayType(type))) { soundSays('unsupported'); return; }
    a.volume = d.volume;
    a.src = d.src;
    try { p = a.play(); } catch (x) { soundSays('unsupported'); return; }
    if (p && p.then) {
      p.then(function () { soundSays('played'); }, function (err) {
        soundSays(err && err.name === 'NotAllowedError' ? 'blocked' : 'unsupported');
      });
    } else {
      soundSays('played');
    }
  });

  // A chart or a slider is drawn to fit its box: each request for one says
  // its size, a chart's the page's rem in px, which sizes its text, and a
  // slider's overlay where it was touched.
  function has(el, cls) {
    return el && el.classList && el.classList.contains(cls);
  }
  document.addEventListener('htmx:configRequest', function (e) {
    var el = e.detail.elt, p = e.detail.parameters;
    var box = has(el, 'chart') ? el : el.closest && el.closest('.slider');
    if (!box) return;
    p.w = box.drawnW = box.clientWidth;
    p.h = box.drawnH = box.clientHeight;
    if (has(box, 'chart')) p.f = parseFloat(getComputedStyle(document.documentElement).fontSize) || '';
    if (el.hasAttribute('data-x')) {
      p.x = el.getAttribute('data-x');
      p.y = el.getAttribute('data-y');
      if (el.hasAttribute('data-prev')) p.prev = el.getAttribute('data-prev');
    }
  });

  // A chart asks for itself again the time its last drawing says
  // (X-Redraw-After, server/timing.go) after it arrives, at most a day; a
  // request that fails tries again after the time it had, and no sooner
  // than 15 seconds. Each drawing, whatever asked for it, starts the time
  // again.
  document.addEventListener('htmx:afterRequest', function (e) {
    var box = e.detail.elt;
    if (!has(box, 'chart')) return;
    var xhr = e.detail.xhr, ok = e.detail.successful;
    var after = ok && xhr && parseFloat(xhr.getResponseHeader('X-Redraw-After'));
    if (after > 0) box.redrawAfter = Math.min(after, 86400);
    var wait = box.redrawAfter || 60;
    if (!ok) wait = Math.max(wait, 15);
    clearTimeout(box.redrawTimer);
    box.redrawTimer = setTimeout(function () {
      if (document.body.contains(box)) htmx.trigger(box, 'redraw');
    }, wait * 1000);
  });

  // A box that changes size once drawn (the page settling as its fonts
  // arrive, say) is drawn again at its new size. A dashboard is laid out at
  // its screen's size and scaled to the window, so its boxes change only
  // while it settles: without a ResizeObserver (Chrome 64, Safari 13.1),
  // they are looked at again once the page and its fonts have loaded.
  function check(box) {
    if (box.drawnW && (Math.abs(box.clientWidth - box.drawnW) > 1 || Math.abs(box.clientHeight - box.drawnH) > 1)) {
      htmx.trigger(box, 'resized');
    }
  }
  if (window.ResizeObserver) {
    var resized = new ResizeObserver(function (entries) {
      for (var i = 0; i < entries.length; i++) check(entries[i].target);
    });
    document.addEventListener('DOMContentLoaded', function () {
      var boxes = document.querySelectorAll('.chart, .slider');
      for (var i = 0; i < boxes.length; i++) resized.observe(boxes[i]);
    });
  } else {
    window.addEventListener('load', function () {
      setTimeout(function () {
        var boxes = document.querySelectorAll('.chart, .slider');
        for (var i = 0; i < boxes.length; i++) check(boxes[i]);
      }, 100);
    });
  }

  // An entity's picture (a .picture-slot, server/entitypic.go) gets its
  // image's new address on the stream. The image loads first and is
  // swapped in once it has, so the picture neither goes blank nor
  // collapses while it loads (a camera's every 10 seconds); one it shows
  // already changes nothing, and of two arriving together the later wins.
  //
  // A camera's frame is never stored by the browser (no-store), so nothing
  // may ask for it twice: an <img> is swapped for the very image that
  // loaded it, and a box (a picture with a height, drawn as a background)
  // gets the frame's bytes, fetched once into a blob: address that loads
  // again from memory. A browser without XMLHttpRequest blobs or blob:
  // addresses asks for a box's frame again.
  //
  // A camera's frame is named without a size (data-src): it is asked for
  // at the narrowest of the server's widths (16:9) that covers the box the
  // picture is shown in, so a console fetches and decodes no more than it
  // shows.
  var CAMERA_WIDTHS = [320, 640, 960, 1280];
  function cameraWidth(w, h) {
    var r = window.devicePixelRatio || 1;
    for (var i = 0; i < CAMERA_WIDTHS.length - 1; i++) {
      if (CAMERA_WIDTHS[i] >= w * r && CAMERA_WIDTHS[i] * 9 / 16 >= h * r) return CAMERA_WIDTHS[i];
    }
    return CAMERA_WIDTHS[CAMERA_WIDTHS.length - 1];
  }
  var blobs = !!(window.URL && URL.createObjectURL && window.Blob && window.XMLHttpRequest &&
    'responseType' in new XMLHttpRequest());
  // pictureSrc is the address of the image el holds; a camera's at the
  // size its picture is shown in slot.
  function pictureSrc(el, slot) {
    var sized = el.querySelector('[data-src]');
    if (sized) {
      var src = sized.getAttribute('data-src'), shown = slot.querySelector('.picture-box');
      var w = shown ? cameraWidth(shown.clientWidth, shown.clientHeight) : cameraWidth(slot.clientWidth, 0);
      return src + (src.indexOf('?') < 0 ? '?' : '&') + 'w=' + w;
    }
    var img = el.querySelector('img');
    if (img) return img.getAttribute('src') || '';
    var box = el.querySelector('.picture-box');
    var m = box && /url\(["']?([^"')]*)["']?\)/.exec(box.style.backgroundImage);
    return m ? m[1] : '';
  }
  // pictureParse reads markup without loading what it names: in a
  // document of its own, which has no window.
  function pictureParse(html) {
    var body = document.implementation.createHTMLDocument('').body;
    body.innerHTML = html;
    return body;
  }
  // pictureFetch gives done an address that loads src again without
  // asking the server: its blob's, or src itself when there are no blobs.
  function pictureFetch(src, done) {
    if (!blobs) { done(src); return; }
    var x = new XMLHttpRequest();
    x.open('GET', src);
    x.responseType = 'blob';
    x.onload = function () { done(x.status === 200 ? URL.createObjectURL(x.response) : src); };
    x.onerror = function () { done(src); };
    x.send();
  }
  function pictureFree(url) {
    if (url && url.indexOf('blob:') === 0) URL.revokeObjectURL(url);
  }
  document.addEventListener('htmx:sseBeforeMessage', function (e) {
    var ev = e.detail, slot = ev && ev.type && document.getElementById(ev.type);
    if (!slot || !has(slot, 'picture-slot')) return;
    e.preventDefault();
    var next = pictureParse(ev.data);
    var src = pictureSrc(next, slot);
    if (src === (slot.pictureShown || pictureSrc(slot, slot))) return;
    slot.pictureNext = src;
    var img = next.querySelector('img'), box = next.querySelector('.picture-box');
    function swap(loaded, url) {
      if (slot.pictureNext !== src) { pictureFree(url); return; }
      if (img) img.removeAttribute('src');
      if (box) box.style.backgroundImage = 'url("' + url + '")';
      slot.innerHTML = next.innerHTML;
      var shown = img && slot.querySelector('img');
      if (shown) {
        for (var i = 0; i < shown.attributes.length; i++) {
          loaded.setAttribute(shown.attributes[i].name, shown.attributes[i].value);
        }
        shown.parentNode.replaceChild(loaded, shown);
      }
      pictureFree(slot.pictureURL);
      slot.pictureURL = url;
      slot.pictureShown = src;
      slot.pictureHeld = loaded;
    }
    function load(url) {
      var loaded = new Image();
      loaded.onload = loaded.onerror = function () { swap(loaded, url); };
      loaded.src = url;
    }
    if (img) load(src);
    else if (box) pictureFetch(src, load);
    else swap(null, src);
  });
  // The cameras' first frames, once the page is laid out to measure.
  (function () {
    var slots = document.querySelectorAll('.picture-slot');
    for (var i = 0; i < slots.length; i++) {
      var el = slots[i].querySelector('[data-src]');
      if (!el) continue;
      var src = pictureSrc(slots[i], slots[i]);
      if (el.tagName === 'IMG') el.src = src;
      else el.style.backgroundImage = 'url("' + src + '")';
      slots[i].pictureShown = src;
    }
  })();

  // While a slider is dragged it is "sliding", and its redraws wait: they
  // would replace the control under the finger.
  function sliding(el) {
    return has(el, 'slider') && has(el, 'sliding');
  }
  document.addEventListener('htmx:beforeRequest', function (e) {
    if (sliding(e.detail.elt)) e.preventDefault();
  });
  document.addEventListener('htmx:beforeSwap', function (e) {
    if (sliding(e.detail.target)) e.detail.shouldSwap = false;
  });
  // Pointer events where the browser has them (Chrome 55, Safari 13,
  // Firefox 59); touch and mouse events where it doesn't. A touch is
  // followed by a copy as mouse events, which are let pass.
  // Listeners that may cancel a touch's scrolling take ACTIVE, the same
  // object to add and remove them: a browser older than the option reads
  // it as "capture", and must remove them as such.
  var POINTER = !!window.PointerEvent, touched = 0, ACTIVE = { passive: false };
  var MOVE = { pointer: 'pointermove', touch: 'touchmove', mouse: 'mousemove' };
  var UP = { pointer: ['pointerup', 'pointercancel'], touch: ['touchend', 'touchcancel'], mouse: ['mouseup'] };
  function kind(e) {
    return e.type.indexOf('touch') === 0 ? 'touch' : e.type.indexOf('mouse') === 0 ? 'mouse' : 'pointer';
  }
  function down(e) {
    var t = e.target, k = kind(e);
    if (k === 'touch') touched = Date.now();
    else if (k === 'mouse' && Date.now() - touched < 1000) return;
    if (!has(t, 'slider-range') && !has(t, 'slider-touch')) return;
    t.closest('.slider').classList.add('sliding');
    if (has(t, 'slider-touch')) {
      e.preventDefault();
      drag(t, e, k);
    }
  }
  function stop() {
    var all = document.querySelectorAll('.slider.sliding');
    for (var i = 0; i < all.length; i++) all[i].classList.remove('sliding');
  }
  var kinds = POINTER ? ['pointer'] : ['touch', 'mouse'];
  for (var i = 0; i < kinds.length; i++) {
    document.addEventListener(kinds[i] === 'pointer' ? 'pointerdown' : kinds[i] === 'touch' ? 'touchstart' : 'mousedown', down, ACTIVE);
    for (var j = 0; j < UP[kinds[i]].length; j++) document.addEventListener(UP[kinds[i]][j], stop);
  }

  // A slider's control sends its value with "slide" as it moves, at most
  // five times a second and once more when it rests, and with "slideend"
  // when it is let go. (htmx's own throttle would drop the last value.)
  function slide(t) {
    var wait = 200 - (Date.now() - (t.sentAt || 0));
    clearTimeout(t.later);
    if (wait <= 0) {
      t.sentAt = Date.now();
      htmx.trigger(t, 'slide');
    } else {
      t.later = setTimeout(function () { slide(t); }, wait);
    }
  }
  function slideEnd(t) {
    clearTimeout(t.later);
    htmx.trigger(t, 'slideend');
  }
  document.addEventListener('input', function (e) {
    if (has(e.target, 'slider-range')) slide(e.target);
  });
  document.addEventListener('change', function (e) {
    if (has(e.target, 'slider-range')) slideEnd(e.target);
  });

  // An upright slider's or a ring's overlay reports where it is touched, as
  // fractions of its box (the server's LCARdS works out the value). A ring
  // also sends the last place the server gave it in this drag, which keeps
  // a drag past an end there.
  function drag(t, e, k) {
    var first = true;
    // A touch's moves go to where it started; a mouse's go anywhere.
    var on = k === 'mouse' ? document : t;
    function at(ev) {
      var p = ev.changedTouches ? ev.changedTouches[0] : ev;
      var r = t.getBoundingClientRect();
      t.setAttribute('data-x', ((p.clientX - r.left) / r.width).toFixed(4));
      t.setAttribute('data-y', ((p.clientY - r.top) / r.height).toFixed(4));
      var d = document.getElementById(t.getAttribute('data-slider') + '-draw');
      var f = !first && d && d.getAttribute('data-fraction');
      if (f) t.setAttribute('data-prev', f);
      else t.removeAttribute('data-prev');
      first = false;
    }
    function move(ev) {
      if (k === 'touch') ev.preventDefault();
      at(ev);
      slide(t);
    }
    function up(ev) {
      on.removeEventListener(MOVE[k], move, ACTIVE);
      for (var i = 0; i < UP[k].length; i++) on.removeEventListener(UP[k][i], up);
      at(ev);
      slideEnd(t);
    }
    if (k === 'pointer') {
      try { t.setPointerCapture(e.pointerId); } catch (x) {}
    }
    on.addEventListener(MOVE[k], move, ACTIVE);
    for (var i = 0; i < UP[k].length; i++) on.addEventListener(UP[k][i], up);
    move(e);
  }
})();

// Scale the page, laid out at its screen size, to fit the window, centered.
// When the page would land within 1% of a whole number of device pixels per
// pixel, it lands on exactly that, so its edges fall on device pixels: an
// Android app's WebView on a 1366x768 screen at a pixel ratio of 1.25 has a
// 1093x614 window, which would scale the page by 0.7995 where 0.8 maps it
// pixel for pixel. Edges between device pixels draw soft, and where two
// shapes meet, hairlines. The page then overflows the window by up to 1%,
// cut off at its right and bottom. Its offset is whole device pixels too.
(function () {
  var root = document.documentElement;
  var W = +root.getAttribute('data-screen-w'), H = +root.getAttribute('data-screen-h');
  if (!W || !H) return;
  function fit() {
    var vw = window.innerWidth, vh = window.innerHeight, r = window.devicePixelRatio || 1;
    var s = Math.min(vw / W, vh / H);
    var d = Math.round(s * r);
    if (d >= 1 && Math.abs(s * r - d) <= 0.01 * d) s = d / r;
    var x = Math.round(Math.max(0, (vw - W * s) / 2) * r) / r;
    var y = Math.round(Math.max(0, (vh - H * s) / 2) * r) / r;
    var t = 'translate(' + x + 'px,' + y + 'px) scale(' + s + ')';
    document.body.style.webkitTransform = t;
    document.body.style.transform = t;
  }
  fit();
  window.addEventListener('resize', fit);
  window.addEventListener('orientationchange', fit);
})();

// A control's confirmation (internal/server/confirm.go): the question
// arrives in #confirm-overlay beside the pressed button, and its cancel
// button is focused. Cancel, a tap on the dimmed page or Escape takes it
// away without a request; its answer takes it away once its press is
// made, or has failed.
(function () {
  function overlay() {
    return document.getElementById('confirm-overlay');
  }
  function clear() {
    var o = overlay();
    if (o && o.firstChild) {
      o.innerHTML = '';
    }
  }
  document.addEventListener('htmx:oobAfterSwap', function () {
    var o = overlay(), b = o && o.querySelector('[autofocus]');
    if (b && b.focus) b.focus();
  });
  document.addEventListener('click', function (e) {
    var el = e.target;
    if (el && el.hasAttribute && el.hasAttribute('data-confirm-cancel')) clear();
  });
  document.addEventListener('keydown', function (e) {
    if (e.key === 'Escape' || e.key === 'Esc' || e.keyCode === 27) clear();
  });
  document.addEventListener('htmx:afterRequest', function (e) {
    var el = e.detail.elt, o = overlay();
    if (o && el && o.contains(el)) clear();
  });
})();
