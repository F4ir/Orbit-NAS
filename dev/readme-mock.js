// README screenshots with example data, against a local dev server:
//   ./build/nasos -dev -addr 127.0.0.1:8799 -tls "" -data /tmp/nasdemo   (fresh data dir)
//   node dev/readme-mock.js http://127.0.0.1:8799 docs/screenshots
// No real disks, addresses or names end up in the pictures.
const { chromium } = require('playwright');
(async () => {
  const [url, out] = process.argv.slice(2);
  const b = await chromium.launch();
  const ctx = await b.newContext({ viewport: { width: 1360, height: 860 }, deviceScaleFactor: 2 });
  const p = await ctx.newPage();
  const now = Math.floor(Date.now() / 1000);
  const disk = (i, n) => ({ name: 'sd' + 'abcde'[i], path: '/dev/sd' + 'abcde'[i], id: '/dev/disk/by-id/ata-WDC_WD80EFZZ_' + (1000 + i), size: 8e12, model: 'WDC WD80EFZZ', serial: 'WD' + (1000 + i), type: 'hdd', usage: 'pool', pool: 'tank', parts: [], smart: { passed: true, temp: 33 + i, hours: 9000 + i * 300, supported: true } });
  const pools = { zfs: true, pools: [{ name: 'tank', size: 32e12, alloc: 9.6e12, free: 22.4e12, frag: 2, health: 'ONLINE', used: 7.1e12, avail: 16.2e12, mount: '/mnt/tank', scan: 'scrub repaired 0B in 05:12:03 with 0 errors on Sun Nov 29 03:12:03 2026', errors: 'No known data errors', status: '', action: '', layout: 'raidz1 (4)', compress: 'lz4', ratio: '1.18x',
    tree: [{ name: 'raidz1-0', state: 'ONLINE', read: '0', write: '0', cksum: '0', note: '', children: [0, 1, 2, 3].map(i => ({ name: 'ata-WDC_WD80EFZZ_' + (1000 + i), path: '/dev/disk/by-id/x' + i, disk: 'sd' + 'abcd'[i], state: 'ONLINE', read: '0', write: '0', cksum: '0', note: '', children: null })) }] }] };
  const disks = [0, 1, 2, 3].map(disk).concat([{ name: 'sde', path: '/dev/sde', id: 'usb', size: 2e12, model: 'Samsung T7', serial: 'S7', type: 'ssd', usage: 'mounted', mount: '/mnt/backup', fs: 'ext4', pool: '', parts: [], smart: { passed: true, temp: 31, hours: 400, supported: true } }]);
  const share = (name, path, used, extra) => ({ name, path, comment: '', smb: true, nfs: false, guest: false, guestWrite: false, readUsers: [], writeUsers: ['emma', 'noah'], timeMachine: false, recycleBin: true, hidden: false, nfsNetwork: '*', nfsReadOnly: false, exists: true, rights: true, used, ...extra });
  const shares = { shares: [share('Media', '/mnt/tank/media', 5.2e12, { nfs: true, guest: true, writeUsers: ['emma'] }), share('Documents', '/mnt/tank/documents', 84e9), share('Photos', '/mnt/tank/photos', 1.4e12), share('Time Machine', '/mnt/tank/timemachine', 410e9, { timeMachine: true, recycleBin: false, writeUsers: ['emma'] })], ips: ['192.168.1.20'], hostname: 'orbit', settings: { smbEnabled: true, nfsEnabled: true } };
  const users = [{ name: 'admin', fullName: '', smb: true, admin: true }, { name: 'emma', fullName: 'Emma', smb: true }, { name: 'noah', fullName: 'Noah', smb: true }];
  const app = (name, title, port, scheme) => ({ name, template: name, title, icon: name, state: 'running', containers: [{ name, state: 'running', status: 'Up 3 days', ports: [port + ':' + port + '/tcp'], project: name }], webPort: port, scheme: scheme || '', dir: '/mnt/tank/apps/' + name });
  const apps = [app('jellyfin', 'Jellyfin', 8096), app('immich', 'Immich', 2283), app('nextcloud', 'Nextcloud', 8443, 'https'), app('homeassistant', 'Home Assistant', 8123)];
  const colors = { jellyfin: '#00a4dc', immich: '#4250af', nextcloud: '#0082c9', homeassistant: '#18bcf2' };
  apps.forEach(a => a.color = colors[a.name]);
  const fj = j => ({ json: j });
  await p.route('**/api/hello', async r => { const j = await (await r.fetch()).json(); j.features = { ...j.features, mode: 'machine', vms: true, disks: true, zfs: true, nfs: true, network: true, docker: true }; j.hostname = 'orbit'; j.tourDone = true; j.update = false; j.appUpdates = 0; r.fulfill(fj(j)); });
  await p.route('**/api/overview', async r => { const j = await (await r.fetch()).json(); Object.assign(j, { hostname: 'orbit', ips: ['192.168.1.20'], pools: pools.pools, shares: 4, containers: 6, running: 6, disks: 5, cpu: 'Intel Core i5-12400', os: 'Debian GNU/Linux 13 (trixie)', alerts: [], uptime: 864000 * 2.3, cores: 12, memTotal: 32e9, temps: [{ c: 41 }] }); r.fulfill(fj(j)); });
  await p.route('**/api/pools', r => r.fulfill(fj(pools)));
  await p.route('**/api/disks*', r => r.fulfill(fj(disks)));
  await p.route('**/api/volumes', r => r.fulfill(fj({ volumes: [{ path: '/mnt/backup', size: 2e12, used: 0.6e12, writable: true }] })));
  await p.route('**/api/shares', r => r.request().method() === 'GET' ? r.fulfill(fj(shares)) : r.continue());
  await p.route('**/api/users', r => r.request().method() === 'GET' ? r.fulfill(fj(users)) : r.continue());
  await p.route('**/api/apps', r => r.fulfill(fj(apps)));
  await p.route('**/api/docker', r => r.fulfill(fj({ running: true, version: '29.1.2', appsPath: '/mnt/tank/apps' })));
  await p.route('**/api/containers', r => r.fulfill(fj(apps.flatMap(a => a.containers))));
  await p.route('**/api/account/2fa', r => r.fulfill(fj({ on: true, recoveryLeft: 8 })));
  await p.route('**/api/system', async r => { if (r.request().method() !== 'GET') return r.continue(); const j = await (await r.fetch()).json(); j.hostname = 'orbit'; j.os = 'Debian GNU/Linux 13 (trixie)'; j.kernel = '6.12.57-amd64'; r.fulfill(fj(j)); });
  const mask = () => p.evaluate(() => { const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT); while (w.nextNode()) w.currentNode.nodeValue = w.currentNode.nodeValue.replace(/\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b/g, '192.168.1.20'); });
  const shot = async (name, full) => { await mask(); await p.screenshot({ path: `${out}/${name}.png`, fullPage: !!full }); console.log('saved', name); };
  const go = async (h, ms = 2200) => { await p.goto(url + '#' + h); await p.reload(); await p.waitForTimeout(ms); };

  await p.goto(url); await p.waitForTimeout(1000);
  if (await p.$('#sNext')) {
    await p.selectOption('#sLang', 'en'); await p.click('#sNext'); await p.fill('#sHost', 'orbit'); await p.click('#sNext');
    await p.fill('#sUser', 'admin'); await p.fill('#sPw', 'demo12345'); await p.fill('#sPw2', 'demo12345');
    await shot('setup'); await p.click('#sNext'); await p.waitForTimeout(2500);
  } else { await p.fill('#lu', 'admin'); await p.fill('#lp', 'demo12345'); await p.click('#loginForm button'); await p.waitForTimeout(1500); }
  await go('overview', 6000); await shot('overview');
  await go('storage', 3000); await shot('pools');
  await go('shares', 2500); await shot('shares');
  await go('store', 3500); await shot('app-store');
  await go('system', 2500); await p.locator('button', { hasText: 'Light' }).first().click(); await p.waitForTimeout(800); await shot('settings-light');
  await p.locator('button', { hasText: 'Dark' }).first().click(); await p.waitForTimeout(500);
  await b.close();
})();
