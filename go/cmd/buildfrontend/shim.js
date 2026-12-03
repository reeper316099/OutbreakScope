// OutbreakScope bridge: gives the page the same four-function API the Electron preload exposed (window.outbreakscope),
// implemented on top of the Go methods Wails binds, and turns native-menu events into the page's menu CustomEvent.
// It also reports "ready" to Go once the first result is drawn (Go prints it only in test runs).
(function () {
  'use strict';

  /** The bound Go object, or undefined until Wails has injected it. */
  function goApp() {
    return window.go && window.go.main && window.go.main.App;
  }

  /** Resolves with the bound Go object as soon as it exists. */
  function whenReady() {
    return new Promise(function (resolve) {
      (function check() {
        var app = goApp();
        if (app) resolve(app);
        else setTimeout(check, 10);
      })();
    });
  }

  /** Calls a bound Go method by name once the bridge is up. */
  function call(name, arg) {
    return whenReady().then(function (app) {
      return arg === undefined ? app[name]() : app[name](arg);
    });
  }

  // A web view that is not visible (automated test runs keep the window out of sight) stops animation frames, which would
  // stop the page from drawing at all. In that case frames are driven by a timer instead; a visible window is never affected.
  if (document.visibilityState === 'hidden') {
    // Timers in a hidden web view are throttled or paused, so test builds also call window.__tick from Go.
    var frames = new Map();
    var lastFrame = 0;
    var runFrame = function (id) {
      var callback = frames.get(id);
      if (!callback) return;
      frames.delete(id);
      callback(performance.now());
    };
    window.requestAnimationFrame = function (callback) {
      var id = ++lastFrame;
      frames.set(id, callback);
      setTimeout(runFrame, 16, id);
      return id;
    };
    window.cancelAnimationFrame = function (id) {
      frames.delete(id);
    };
    window.__frames = function () {
      Array.from(frames.keys()).forEach(runFrame);
    };
  }

  var api = Object.freeze({
    openFile: function (request) {
      return call('OpenFile', request);
    },
    saveFile: function (request) {
      return call('SaveFile', request);
    },
    openExternal: function (url) {
      return call('OpenExternal', url);
    },
    getAppInfo: function () {
      return call('GetAppInfo');
    },
  });
  Object.defineProperty(window, 'outbreakscope', { value: api, enumerable: true });

  // Native menu clicks arrive as a Wails event; the page listens for this CustomEvent.
  whenReady().then(function () {
    if (window.runtime && window.runtime.EventsOn) {
      window.runtime.EventsOn('menu', function (action) {
        window.dispatchEvent(new CustomEvent('outbreakscope:menu', { detail: action }));
      });
    }
  });

  // Links never navigate the window: an allowlisted https link opens in the system browser, everything else is ignored.
  document.addEventListener(
    'click',
    function (event) {
      var node = event.target;
      var anchor = node && node.closest ? node.closest('a[href]') : null;
      if (!anchor) return;
      var href = anchor.getAttribute('href') || '';
      if (/^[a-z][a-z0-9+.-]*:/i.test(href) || href.indexOf('//') === 0) {
        event.preventDefault();
        void call('OpenExternal', anchor.href);
      }
    },
    true,
  );
  window.open = function (url) {
    if (url) void call('OpenExternal', String(url));
    return null;
  };

  // Forward script errors and blocked requests to Go (printed only in test runs), so a broken start-up is easy to diagnose.
  window.addEventListener('error', function (e) {
    void call('Log', 'error: ' + e.message + ' at ' + e.filename + ':' + e.lineno);
  });
  window.addEventListener('unhandledrejection', function (e) {
    void call('Log', 'unhandled rejection: ' + String(e.reason));
  });
  document.addEventListener('securitypolicyviolation', function (e) {
    void call('Log', 'CSP blocked ' + e.violatedDirective + ': ' + e.blockedURI);
  });

  // Tell Go when the page has drawn its first result and finished its self-checks.
  var started = Date.now();
  (function poll() {
    var result = document.querySelector('[data-stat="Peak infectious"]');
    var checks = document.querySelectorAll('#checks li[data-ok]');
    if (result && checks.length >= 3) {
      var list = [];
      checks.forEach(function (li) {
        list.push({ id: li.id, ok: li.getAttribute('data-ok') === 'true', text: li.textContent });
      });
      call('Ready', JSON.stringify({ checks: list }));
    } else if (Date.now() - started < 60000) {
      if (Date.now() - started > 4000 && !poll.reported) {
        poll.reported = true;
        var seen = [];
        checks.forEach(function (li) {
          seen.push(li.textContent);
        });
        void call('Log', 'waiting: visibility=' + document.visibilityState + ' result=' + Boolean(result) + ' checks=' + seen.join(' | '));
      }
      setTimeout(poll, 25);
    }
  })();
})();
