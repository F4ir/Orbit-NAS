// Clicks through the whole web UI like a user (fresh NAS with free disks).
// Usage: node dev/ui-test.js <url> <outdir> [container]
const { chromium } = require('playwright');
const fs = require('fs');
(async () => {
  const [url, out, mode] = process.argv.slice(2);
  const ct = mode === 'container';
  fs.mkdirSync(out, { recursive: true });
  const b = await chromium.launch();
  const ctx = await b.newContext({ viewport: { width: 1400, height: 900 }, ignoreHTTPSErrors: true });
  const p = await ctx.newPage();
  const errs = [], steps = [];
  p.on('pageerror', e => errs.push('pageerror: ' + e.message));
  p.on('console', m => { if (m.type() === 'error' && !/simpleicons|favicon|404|401/.test(m.text())) errs.push('console: ' + m.text()); });
  const toasts = [];
  await p.exposeFunction('__toast', (t, k) => toasts.push(k + ': ' + t));
  await p.addInitScript(() => {
    const iv = setInterval(() => { if (window.toast && !window.toast.__w) { const o = window.toast; window.toast = (m, k) => { window.__toast(m, k || 'good'); o(m, k); }; window.toast.__w = 1; } }, 50);
  });
  const shot = async n => p.screenshot({ path: `${out}/${n}.png` });
  const step = async (name, fn) => {
    const before = errs.length, tb = toasts.length;
    try { await fn(); } catch (e) { errs.push(`step ${name}: ${e.message.split('\n')[0]}`); await shot('fail-' + name.replace(/\W+/g, '_')); }
    const bad = toasts.slice(tb).filter(x => x.startsWith('bad'));
    if (bad.length) errs.push(`step ${name}: ${bad.join(' | ')}`);
    steps.push((errs.length > before ? 'FAIL ' : 'ok   ') + name);
  };
  const waitJobs = async () => { for (let i = 0; i < 150; i++) { const r = await p.evaluate(() => fetch('/api/jobs').then(r => r.json())); if (!r.some(j => j.status === 'running')) return r[0]; await p.waitForTimeout(2000); } };
  const go = async h => { await p.evaluate(x => location.hash = x, h); await p.waitForTimeout(1500); };

  await p.goto(url); await p.waitForTimeout(1000);
  await step('setup wizard', async () => {
    await p.selectOption('#sLang', 'nl'); await p.waitForTimeout(200);
    await p.click('#sNext'); await p.fill('#sHost', 'mynas'); await p.click('#sNext');
    await p.fill('#sUser', 'admin'); await p.fill('#sPw', 'secret1234'); await p.fill('#sPw2', 'secret1234');
    await shot('01-setup'); await p.click('#sNext'); await p.waitForTimeout(2000);
    if (!(await p.$('#shell:not([hidden])'))) throw new Error('not in shell after setup');
  });
  await shot('02-overview');
  if (!ct) {
    await step('create pool wizard', async () => {
      await go('storage'); await p.click('#aCreate'); await p.waitForTimeout(400);
      await p.fill('#cpName', 'tank');
      for (const i of [0, 1, 2]) await p.click(`.disk-opt[data-i="${i}"]`);
      await p.click('[data-l=raidz1]'); await shot('03-wizard');
      await p.click('#cpOk'); await p.waitForTimeout(1000); await waitJobs(); await p.waitForTimeout(1500);
      await go('storage'); await shot('04-pool');
      if (!(await p.textContent('#page')).includes('tank')) throw new Error('pool not shown');
    });
    await step('add spare disk', async () => {
      await p.click('[data-add="0"]'); await p.waitForTimeout(300);
      await p.click('#adKind [data-k=spare]'); await p.click('.modal .disk-opt[data-i="0"]'); await p.click('#adOk'); await p.waitForTimeout(1500);
    });
    await step('disk tab + details + menu', async () => {
      await p.click('[data-tab=disks]'); await p.waitForTimeout(800); await shot('05-disks');
      await p.click('tr[data-d="0"]'); await p.waitForTimeout(300); await p.keyboard.press('Escape');
      await p.click('[data-dm="1"]'); await p.waitForTimeout(200); await p.keyboard.press('Escape'); await p.mouse.click(5, 5);
    });
    await step('single disk ext4', async () => {
      const i = await p.evaluate(() => Pages.storage.disks.findIndex(d => d.usage === 'free'));
      await p.click(`[data-dm="${i}"]`); await p.click('.pop-menu button:has-text("losse schijf")');
      await p.fill('#sdName', 'backup'); await p.selectOption('#sdFs', 'ext4'); await p.click('#sdOk');
      await p.waitForTimeout(1000); await waitJobs();
    });
    await step('dataset create + edit', async () => {
      await go('datasets'); await p.click('#aDs'); await p.waitForTimeout(300);
      await p.fill('#dsName', 'media'); await p.selectOption('#dsPreset', 'media'); await p.fill('#dsQuota', '5G'); await p.click('#dsOk');
      await p.waitForTimeout(1500); await shot('06-datasets');
      await p.click('[data-m="1"]'); await p.click('.pop-menu button:has-text("Bewerken")'); await p.waitForTimeout(300);
      await p.fill('#dsQuota', ''); await p.click('#dsOk'); await p.waitForTimeout(1200);
    });
    await step('snapshot + schedule', async () => {
      await go('snapshots'); await p.click('#aSnap'); await p.waitForTimeout(600); await p.click('#tsOk'); await p.waitForTimeout(1500);
      await p.click('#tAdd'); await p.waitForTimeout(300); await p.click('#tkOk'); await p.waitForTimeout(1500); await shot('07-snapshots');
    });
  } else {
    await step('container storage page', async () => {
      await go('storage'); await shot('03-ct-storage');
      await p.click('#fHelp'); await p.waitForTimeout(300); await shot('04-ct-help'); await p.keyboard.press('Escape');
      await p.click('#fNew'); await p.fill('#nfPath', '/mnt/data/media'); await p.click('#nfOk'); await p.waitForTimeout(1000);
    });
  }
  const base = ct ? '/mnt/data' : '/mnt/tank';
  await step('add user', async () => {
    await go('users'); await p.click('#aUser'); await p.waitForTimeout(300);
    await p.fill('#uName', 'anna'); await p.fill('#uFull', 'Anna'); await p.fill('#uPw', 'annapass1'); await p.click('#uOk'); await p.waitForTimeout(1500);
    await shot('08-users');
  });
  await step('create share with folder picker', async () => {
    await go('shares'); await p.click('#aShare'); await p.waitForTimeout(400);
    await p.click('#shPick'); await p.waitForTimeout(600);
    await p.click(`.folder-list [data-p="${base}"]`); await p.waitForTimeout(500);
    await p.fill('#fpNew', 'Documenten'); await p.click('#fpMk'); await p.waitForTimeout(200);
    await p.click('[data-tb=extra]'); await p.click('[data-tb=access]');
    await shot('09-share-modal'); await p.click('#shOk'); await p.waitForTimeout(1500); await shot('10-shares');
    if (!(await p.textContent('#page')).includes('Documenten')) throw new Error('share not shown');
  });
  await step('share settings', async () => { await p.click('#aSet'); await p.waitForTimeout(300); await p.click('#ssOk'); await p.waitForTimeout(1500); });
  await step('app store install', async () => {
    await go('store'); await p.fill('#stQ', 'kuma'); await p.waitForTimeout(300); await shot('11-store');
    await p.click('[data-id=uptimekuma]'); await p.waitForTimeout(800);
    if (await p.$('#apOk')) { await p.click('#apOk'); await p.waitForTimeout(1500); }
    await p.click('#inOk'); await p.waitForTimeout(1500); await waitJobs(); await p.waitForTimeout(2000);
    await go('apps'); await shot('12-apps');
    if (!(await p.textContent('#page')).includes('Uptime Kuma')) throw new Error('app not shown');
  });
  await step('app logs + compose + containers', async () => {
    await p.click('[data-m="0"]'); await p.click('.pop-menu button:has-text("Logboek")'); await p.waitForTimeout(1500); await shot('13-logs'); await p.keyboard.press('Escape');
    await p.click('[data-m="0"]'); await p.click('.pop-menu button:has-text("compose")'); await p.waitForTimeout(800); await p.keyboard.press('Escape');
    await p.click('[data-tab=containers]'); await p.waitForTimeout(800); await shot('14-containers');
  });
  await step('tasks drawer', async () => { if (await p.isHidden('#drawer')) await p.click('#jobsBtn'); await p.waitForTimeout(500); await shot('15-tasks'); await p.click('#drawerClose'); });
  await step('settings page', async () => {
    await go('system'); await p.click('[data-acc=teal]'); await p.waitForTimeout(300); await shot('16-settings'); await p.click('[data-acc=violet]');
    await p.click('#syPw'); await p.waitForTimeout(200); await p.keyboard.press('Escape');
  });
  await step('network page', async () => {
    await go('network'); await shot('17-network');
    if (!ct) { await p.click('[data-e="0"]'); await p.waitForTimeout(300); await p.click('[data-m=static]'); await p.keyboard.press('Escape'); }
  });
  await step('updates & power page', async () => { await go('power'); await p.waitForTimeout(3000); await p.selectOption('#lgUnit', 'smbd'); await p.waitForTimeout(800); await shot('18-power'); });
  await step('overview after all', async () => { await go('overview'); await p.waitForTimeout(4000); await shot('19-overview'); });
  await step('english', async () => { await p.evaluate(() => { setLang('en'); App.showShell(); }); await p.waitForTimeout(1500); await shot('20-english'); });
  await step('mobile', async () => { await p.setViewportSize({ width: 390, height: 844 }); await go('overview'); await shot('21-mobile'); await p.click('#menuBtn'); await p.waitForTimeout(300); await shot('22-mobile-menu'); });
  await step('logout + wrong login', async () => {
    await p.setViewportSize({ width: 1400, height: 900 });
    await p.click('#logoutBtn'); await p.waitForTimeout(1500);
    await p.fill('#lu', 'admin'); await p.fill('#lp', 'fout'); await p.click('#loginForm button'); await p.waitForTimeout(800);
    if (!(await p.textContent('#lerr'))) throw new Error('no error shown');
    await p.click('.forgot summary'); await shot('23-login');
    await p.fill('#lp', 'secret1234'); await p.click('#loginForm button'); await p.waitForTimeout(1500);
    if (!(await p.$('#shell:not([hidden])'))) throw new Error('login failed');
  });
  console.log(steps.join('\n'));
  console.log(errs.length ? '\nERRORS:\n' + errs.join('\n') : '\nno errors');
  await b.close();
})();
