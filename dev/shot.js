// Screenshots of every page. Usage: node dev/shot.js <url> <outdir> <user> <pass>
const { chromium } = require('playwright');
const fs = require('fs');
(async () => {
  const [url, out, user, pass] = process.argv.slice(2);
  fs.mkdirSync(out, { recursive: true });
  const b = await chromium.launch();
  const ctx = await b.newContext({ viewport: { width: 1400, height: 900 }, deviceScaleFactor: 1 });
  const p = await ctx.newPage();
  const errs = [];
  p.on('pageerror', e => errs.push('pageerror: ' + e.message));
  p.on('console', m => { if (m.type() === 'error') errs.push('console: ' + m.text()); });
  await p.goto(url);
  await p.waitForTimeout(800);
  if (await p.$('#lu')) {
    await p.screenshot({ path: `${out}/login.png` });
    await p.fill('#lu', user); await p.fill('#lp', pass); await p.click('#loginForm button');
    await p.waitForTimeout(1200);
  }
  for (const pg of (process.env.PAGES || 'overview,storage,datasets,snapshots,shares,users,apps,store,system,network,power').split(',')) {
    await p.goto(url + '#' + pg); await p.waitForTimeout(pg === 'overview' ? 5000 : 1800);
    await p.screenshot({ path: `${out}/${pg}.png`, fullPage: true });
  }
  if (process.env.EXTRA) await eval(process.env.EXTRA);
  console.log(errs.join('\n') || 'no errors');
  await b.close();
})();
