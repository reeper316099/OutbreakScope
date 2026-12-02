// Measures the packaged Electron app: time from process launch to a drawn first result, and memory (RSS of all its processes).
// Usage: node bench/js/app-metrics.cjs /path/to/OutbreakScope.app/Contents/MacOS/OutbreakScope  (runs hidden; never takes focus)
const { _electron: electron } = require('@playwright/test');
const { execSync } = require('node:child_process');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const exe = process.argv[2];
const appDir = exe.replace(/\/Contents\/MacOS\/.*$/, '');

/** Sum of resident memory (MB) of every process whose command line is inside the app bundle. */
function rssMb() {
  const lines = execSync('ps -axo rss=,command=').toString().split('\n');
  let kb = 0;
  for (const l of lines) if (l.includes(appDir)) kb += Number(l.trim().split(/\s+/)[0]) || 0;
  return kb / 1024;
}

(async () => {
  const runs = [];
  for (let i = 0; i < 5; i++) {
    const userData = fs.mkdtempSync(path.join(os.tmpdir(), 'osm-'));
    const t0 = Date.now();
    const app = await electron.launch({
      executablePath: exe,
      env: { ...process.env, OUTBREAKSCOPE_HIDDEN: '1', OUTBREAKSCOPE_USER_DATA: userData },
    });
    const page = await app.firstWindow();
    await page.waitForSelector('[data-stat="Peak infectious"]', { timeout: 60000 });
    const startMs = Date.now() - t0;
    await new Promise((r) => setTimeout(r, 3000));
    runs.push({ startMs, idleRssMb: rssMb() });
    await app.close();
  }
  const med = (k) => runs.map((r) => r[k]).sort((a, b) => a - b)[Math.floor(runs.length / 2)];
  const out = { runs, medianStartMs: med('startMs'), medianIdleRssMb: med('idleRssMb') };
  fs.writeFileSync('bench/results/js-app.json', JSON.stringify(out, null, 2) + '\n');
  console.log(JSON.stringify(out, null, 2));
})();
