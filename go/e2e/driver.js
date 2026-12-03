// Runs inside the real app (test builds only): clicks through the heavy features like a user and reports each step to Go.
(async function () {
  'use strict';
  // Every report is awaited: Go may otherwise handle two calls out of order and see E2E_DONE too early.
  const report = (step, ok, info) =>
    window.go.main.App.Log('E2E ' + JSON.stringify({ step, ok, info: String(info).slice(0, 600) }));
  const q = (s) => document.querySelector(s);
  // Waiting is driven by Go calling window.__tick (a hidden page's own timers are throttled).
  let waiting = [];
  window.__tick = () => {
    const now = performance.now();
    const due = waiting.filter((w) => w.at <= now);
    waiting = waiting.filter((w) => w.at > now);
    due.forEach((w) => w.done());
  };
  const sleep = (ms) => new Promise((done) => waiting.push({ at: performance.now() + ms, done }));
  async function waitFor(test, timeout = 60000) {
    const end = Date.now() + timeout;
    for (;;) {
      const v = test();
      if (v) return v;
      if (Date.now() > end) throw new Error('timed out waiting for ' + test);
      await sleep(10);
    }
  }
  const click = async (sel) => (await waitFor(() => q(sel))).click();
  function set(sel, value) {
    const el = q(sel);
    el.value = String(value);
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
  }
  const menu = (action) =>
    window.dispatchEvent(new CustomEvent('outbreakscope:menu', { detail: action }));
  async function step(name, run) {
    try {
      await report(name, true, await run());
    } catch (e) {
      await report(name, false, e && e.message ? e.message : e);
    }
  }

  await step('ensemble', async () => {
    set('#f-population', 1000000);
    set('#f-initialInfected', 20);
    set('#f-ensembleSize', 1000);
    await click('#tab-stochastic');
    await sleep(100);
    const t = performance.now();
    await click('#btn-run');
    await waitFor(() => q('#fizzle-panel'));
    const ms = performance.now() - t;
    return JSON.stringify({ ms: Math.round(ms), text: q('#fizzle-panel').innerText.slice(0, 200) });
  });
  await step('ensemble-cancel', async () => {
    set('#f-horizonDays', 3650);
    await sleep(200);
    await click('#btn-run');
    await click('#btn-cancel');
    await waitFor(() => q('[data-state="cancelled"]'), 10000);
    return 'cancelled';
  });
  await step('fit', async () => {
    set('#f-horizonDays', 365);
    await click('#rail button[data-target="fit"]');
    await waitFor(() => q('#fit-sample'));
    set('#fit-sample', 'synthetic-seir-weekly');
    await waitFor(() => q('#fit-summary'));
    set('#fit-length', 'standard');
    const t = performance.now();
    await click('#fit-run');
    await waitFor(() => q('#verdict'), 120000);
    const ms = performance.now() - t;
    return JSON.stringify({
      ms: Math.round(ms),
      converged: q('#verdict').getAttribute('data-converged'),
      table: q('#fit-table') ? q('#fit-table').innerText.replace(/\s+/g, ' ').slice(0, 250) : '',
    });
  });
  await step('fit-cancel', async () => {
    set('#fit-length', 'long');
    await click('#fit-run');
    await click('#btn-cancel');
    await waitFor(() => q('[data-state="cancelled"]'), 10000);
    return 'cancelled';
  });
  await step('open-csv', async () => {
    await click('#fit-open');
    await waitFor(() => q('#toast') && /Read good-weekly\.csv/.test(q('#toast').textContent), 10000);
    return q('#toast').textContent;
  });
  await step('save-scenario', async () => {
    await click('#rail button[data-target="simulator"]');
    menu('file:save-scenario');
    await waitFor(() => /saved as/.test(q('#toast').textContent), 10000);
    return q('#toast').textContent;
  });
  await step('network-blocked', async () => {
    try {
      await fetch('https://example.com/');
    } catch (e) {
      return 'blocked: ' + e.message;
    }
    throw new Error('a network request was allowed');
  });
  await step('bad-link-refused', async () => {
    const r = await window.outbreakscope.openExternal('http://evil.example/');
    if (r.ok) throw new Error('an http link to an unlisted host was accepted');
    return r.message;
  });
  window.go.main.App.Log('E2E_DONE');
})();
