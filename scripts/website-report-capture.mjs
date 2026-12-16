// Drive the browser workspace through the report builder with real pointer
// input, for the website's Reports recording and the release-note stills.
// scripts/website-report-capture.sh runs it twice on a fresh fixture: once for
// the stills and once for the screencast. Run that, not this, by hand.
//
// Usage: node website-report-capture.mjs stills|video <outdir> [url]
// PLAYWRIGHT_DIR names a node_modules folder that holds playwright.
import { createRequire } from 'node:module';
import { mkdirSync, writeFileSync } from 'node:fs';
import path from 'node:path';

const [mode, out, url = 'http://127.0.0.1:8081/library/'] = process.argv.slice(2);
if (!['stills', 'video'].includes(mode) || !out) {
  console.error('usage: node website-report-capture.mjs stills|video <outdir> [url]');
  process.exit(2);
}
const pwDir = process.env.PLAYWRIGHT_DIR;
if (!pwDir) { console.error('set PLAYWRIGHT_DIR to a node_modules folder with playwright'); process.exit(2); }
const { chromium } = createRequire(path.join(pwDir, 'x.js'))('playwright');
mkdirSync(out, { recursive: true });

// The headless shell has no WebGPU; the full Chromium build does.
const browser = await chromium.launch({
  channel: 'chromium',
  args: ['--enable-unsafe-webgpu', '--enable-gpu', '--use-angle=metal', '--ignore-gpu-blocklist'],
});
const page = await browser.newPage({ viewport: { width: 1360, height: 850 }, deviceScaleFactor: 2 });
page.on('console', m => { if (m.type() === 'error' && !/404/.test(m.text())) console.log('console:', m.text()); });

// Headless Chrome draws no pointer. This draws one where the real pointer
// events land, so the drags can be followed. It takes no input itself.
await page.addInitScript(() => {
  addEventListener('DOMContentLoaded', () => {
    const c = document.createElement('div');
    c.id = 'capture-pointer';
    c.style.cssText = 'position:fixed;left:0;top:0;width:18px;height:24px;pointer-events:none;z-index:2147483647;transform:translate(-100px,-100px)';
    c.innerHTML = '<svg width="18" height="24" viewBox="0 0 18 24"><path d="M1 1 L1 19 L5.5 14.8 L8.6 22 L11.6 20.7 L8.6 13.6 L14.6 13.6 Z" fill="#fff" stroke="#000" stroke-width="1.3" stroke-linejoin="round"/></svg>';
    document.body.appendChild(c);
    addEventListener('pointermove', e => { c.style.transform = `translate(${e.clientX}px,${e.clientY}px)`; }, true);
  });
});

const m = page.mouse;
const wait = ms => page.waitForTimeout(ms);
let at = { x: 420, y: 640 };
async function glide(x, y, ms = 450) { // move the real pointer in small steps
  const steps = Math.max(8, Math.round(ms / 16));
  const from = at;
  for (let i = 1; i <= steps; i++) {
    const t = i / steps, e = t < 0.5 ? 2 * t * t : 1 - (-2 * t + 2) ** 2 / 2;
    await m.move(from.x + (x - from.x) * e, from.y + (y - from.y) * e);
    await wait(ms / steps);
  }
  at = { x, y };
}
async function click(x, y, ms) { await glide(x, y, ms); await wait(120); await m.down(); await wait(70); await m.up(); }
async function pointer(show) {
  await page.evaluate(s => { document.getElementById('capture-pointer').style.visibility = s ? 'visible' : 'hidden'; }, show);
}
async function shot(name) { await page.screenshot({ path: path.join(out, name) }); }

// CSS coordinates in the 1360x850 window, read from screenshots of this fixture.
const P = {
  reportsChevron: [34, 246], reportsRow: [85, 246], teamHandbook: [110, 298],
  harbourSurvey: [123, 272], contentsToggle: [1336, 50], exportButton: [1297, 50],
  fieldSafetyInTree: [130, 402],         // with Reports expanded
  betweenMethodsAndFindings: [392, 222], // organiser, rows 01..04
  fieldSafetyRow: [360, 235],            // organiser, after the drop
  aboveFirstRow: [360, 163],
  park: [420, 640],
};

await page.goto(url);
await wait(6000);
// Starting state, before anything is recorded: Reports folded, team-handbook
// open so field-safety.md is in view, and the contents panel shown.
await m.move(...P.park);
await m.click(...P.reportsChevron); await wait(400);
await m.click(...P.teamHandbook); await wait(500);
await m.click(...P.contentsToggle); await wait(500);
await m.move(...P.park); at = { x: P.park[0], y: P.park[1] };
await wait(800);

let cdp, frames = [];
if (mode === 'video') {
  cdp = await page.context().newCDPSession(page);
  cdp.on('Page.screencastFrame', async f => {
    frames.push({ data: f.data, t: f.metadata.timestamp });
    await cdp.send('Page.screencastFrameAck', { sessionId: f.sessionId }).catch(() => {});
  });
  await cdp.send('Page.startScreencast', { format: 'jpeg', quality: 95, maxWidth: 2720, maxHeight: 1700, everyNthFrame: 1 });
  await wait(1000);
}

// 1. Open Reports and the Harbour survey report.
await click(...P.reportsRow, 700); await wait(600);
await click(...P.harbourSurvey, 400); await wait(1400);
await glide(...P.park, 500);
if (mode === 'stills') { await pointer(false); await wait(300); await shot('organiser.png'); await pointer(true); }
await wait(900);

// 2. Drag field-safety.md from team-handbook in between methods and findings.
await glide(...P.fieldSafetyInTree, 700); await wait(250);
await m.down(); await wait(150);
await glide(...P.betweenMethodsAndFindings, 1300); await wait(700);
if (mode === 'stills') await shot('drag.png');
await m.up(); await wait(700);
await glide(...P.park, 500);
if (mode === 'stills') { await pointer(false); await wait(300); await shot('report.png'); await pointer(true); }
await wait(1200);

// 3. Drag the new row to the top. The reading now starts with it.
await glide(...P.fieldSafetyRow, 600); await wait(250);
await m.down(); await wait(150);
await glide(...P.aboveFirstRow, 900); await wait(600);
if (mode === 'stills') await shot('reorder.png');
await m.up(); await wait(700);
await glide(...P.park, 500); await wait(1300);

// 4. Export Report… opens on the report's template.
await click(...P.exportButton, 800); await wait(2200);
if (mode === 'stills') await shot('export.png');

if (mode === 'video') {
  await cdp.send('Page.stopScreencast');
  await wait(300);
  // One JPEG per frame and an ffmpeg concat list that holds each frame until
  // the next one arrived, so the timing is the real timing.
  const dir = path.join(out, 'frames');
  mkdirSync(dir, { recursive: true });
  let list = '';
  frames.forEach((f, i) => {
    const name = `f${String(i).padStart(5, '0')}.jpg`;
    writeFileSync(path.join(dir, name), Buffer.from(f.data, 'base64'));
    const next = i + 1 < frames.length ? frames[i + 1].t : f.t + 1.0;
    list += `file '${name}'\nduration ${(next - f.t).toFixed(4)}\n`;
  });
  list += `file 'f${String(frames.length - 1).padStart(5, '0')}.jpg'\n`;
  writeFileSync(path.join(dir, 'list.txt'), list);
  console.log(`${frames.length} frames over ${(frames.at(-1).t - frames[0].t + 1).toFixed(1)} s`);
}
await browser.close();
