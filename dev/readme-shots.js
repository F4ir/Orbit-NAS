// Makes the README screenshots on a FRESH test NAS with free disks.
// Usage: node dev/readme-shots.js <url> <outdir>
const { chromium } = require('playwright');
const fs = require('fs');
(async () => {
  const [url, out] = process.argv.slice(2);
  fs.mkdirSync(out, { recursive: true });
  const b = await chromium.launch();
  const ctx = await b.newContext({ viewport: { width: 1360, height: 860 }, deviceScaleFactor: 2 });
  const p = await ctx.newPage();
  const api0 = (path, body) => p.evaluate(([a, c]) => fetch('/api/' + a, { method: c ? 'POST' : 'GET', headers: { 'X-Nas': '1', 'Content-Type': 'application/json' }, body: c ? JSON.stringify(c) : undefined }).then(r => r.json()), [path, body]);
  const api = async (path, body) => { const r = await api0(path, body); if (body) console.log(path, JSON.stringify(r).slice(0, 120)); return r; };
  const waitJobs = async () => { for (let i = 0; i < 200; i++) { const j = await api('jobs'); if (!j.some(x => x.status === 'running')) return; await p.waitForTimeout(2000); } };
  // hide real addresses
  const mask = () => p.evaluate(() => {
    const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    while (w.nextNode()) w.currentNode.nodeValue = w.currentNode.nodeValue.replace(/\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b/g, '192.168.1.20');
  });
  const shot = async (name, full) => { await mask(); await p.screenshot({ path: `${out}/${name}.png`, fullPage: !!full }); };
  const go = async (h, ms = 2000) => { await p.goto(url + '#' + h); await p.reload(); await p.waitForTimeout(ms); };

  await p.goto(url); await p.waitForTimeout(800);
  if (await p.$('#lu')) { await p.fill('#lu', 'admin'); await p.fill('#lp', 'demo12345'); await p.click('#loginForm button'); await p.waitForTimeout(1500); }
  else { await p.selectOption('#sLang', 'en'); await p.click('#sNext'); await p.fill('#sHost', 'orbit'); await p.click('#sNext');
  await p.fill('#sUser', 'admin'); await p.fill('#sPw', 'demo12345'); await p.fill('#sPw2', 'demo12345');
  await shot('setup'); await p.click('#sNext'); await p.waitForTimeout(2500); }

  const disks = (await api('disks')).filter(d => d.usage === 'free').map(d => d.id);
  if (!(await api0('pools')).pools.length) await api('pools', { name: 'tank', vdevs: [{ type: 'raidz1', disks: disks.slice(0, 4) }], compression: 'lz4', force: true }); await waitJobs();
  for (const n of ['media', 'documents', 'backups']) await api('datasets', { name: 'tank/' + n, preset: n === 'media' ? 'media' : 'smb' });
  await api('users', { name: 'alex', fullName: 'Alex', password: 'demo12345', new: true });
  await api('users', { name: 'sam', fullName: 'Sam', password: 'demo12345', new: true });
  await api('shares', { name: 'Media', path: '/mnt/tank/media', smb: true, nfs: true, guest: true, nfsNetwork: '*' });
  await api('shares', { name: 'Documents', path: '/mnt/tank/documents', smb: true, writeUsers: ['alex', 'sam'], recycleBin: true });
  await api('shares', { name: 'Backups', path: '/mnt/tank/backups', smb: true, writeUsers: ['alex'], timeMachine: true });
  await api('snaptasks', { dataset: 'tank', every: 'daily', hour: 3, keep: 14, recursive: true, enabled: true });
  await api('snapshots', { dataset: 'tank', name: 'before-upgrade', recursive: true });
  await api('docker/settings', { appsPath: '/mnt/tank' });
  await api('apps/install', { template: 'uptimekuma', name: 'uptimekuma', vars: { PORT: '3002' } }); await waitJobs();

  await go('overview', 9000); await shot('overview');
  await go('storage'); await shot('pools');
  await p.click('#aCreate'); await p.waitForTimeout(400);
  for (const i of [0, 1, 2]) await p.click(`.disk-opt[data-i="${i}"]`).catch(() => {});
  await p.waitForTimeout(300); await shot('create-pool'); await p.keyboard.press('Escape');
  await go('shares'); await shot('shares');
  await go('store'); await shot('app-store');
  await api('system', { theme: 'light' });
  await go('system', 2500); await shot('settings-light');
  await api('system', { theme: 'dark' });
  await b.close();
})();
