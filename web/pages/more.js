// Cards that are part of other pages: messages, accounts and phone (Settings), UPS (Updates & power),
// Tailscale (Network), activity (Services & logs), locks and disk history (Storage).

// a QR code as SVG, always dark on white so every phone reads it
function qrSVG(text) {
  try { const q = qrcode(0, 'M'); q.addData(text); q.make(); return q.createSvgTag({ cellSize: 5, margin: 3, scalable: true }); } catch (e) { return ''; }
}

// ---------- messages to your phone or mail ----------
const CHANNELS = [
  ['discord', 'Discord', 'In a channel of your own server.'],
  ['telegram', 'Telegram', 'A message from your own bot.'],
  ['mail', 'Mail', 'Through your own mail account.'],
  ['webhook', 'Webhook', 'For Home Assistant and other systems.'],
];
const NOTIFY_KINDS = { storage: 'Storage', disks: 'Disks', shares: 'Shared folders', backup: 'Backup', ups: 'UPS', login: 'Wrong passwords', updates: 'New Orbit version' };
const Notify = {
  async load(box) {
    let r; try { r = await api('notify'); } catch (e) { if (box.isConnected) box.textContent = e.message; return; }
    if (!box.isConnected) return;
    const sub = c => ({ mail: c.conf.to, telegram: c.conf.chat, webhook: (c.conf.url || '').replace(/\?.*/, '') })[c.kind] || '';
    render(box, `<p class="muted" style="margin-top:0">${t('Orbit tells you when something needs attention, for example a broken disk, a failed backup or a full pool. And again when it is solved.')}</p>
      ${r.channels.map((c, i) => `<div class="list-item"><div class="ic"><i data-i="bell"></i></div><div class="main"><b>${(CHANNELS.find(x => x[0] === c.kind) || [])[1] || esc(c.kind)}</b><small>${esc(sub(c))}</small></div>
        ${c.on ? '' : `<span class="pill">${t('Off')}</span>`}<button class="icon-btn" data-ne="${i}" title="${t('Edit')}"><i data-i="edit"></i></button></div>`).join('')}
      <div class="row wrap ${r.channels.length ? 'mt' : ''}"><button class="btn ${r.channels.length ? '' : 'primary'}" id="nfAdd"><i data-i="plus"></i>${r.channels.length ? t('Add') : t('Turn on messages')}</button></div>
      ${r.channels.length ? `<div class="sub-h">${t('Send a message about')}</div><div class="chips wrap" style="margin:0">${r.kinds.map(k => `<button class="chip ${r.off.includes(k) ? '' : 'on'}" data-nk="${k}">${t(NOTIFY_KINDS[k])}</button>`).join('')}</div>` : ''}`);
    $('#nfAdd', box).onclick = () => this.pick(box);
    $$('[data-ne]', box).forEach(b => b.onclick = () => this.edit(box, r.channels[b.dataset.ne]));
    $$('[data-nk]', box).forEach(b => b.onclick = async () => {
      b.classList.toggle('on');
      try { await api('notify/kinds', { off: $$('[data-nk]:not(.on)', box).map(x => x.dataset.nk) }); } catch (e) { b.classList.toggle('on'); toast(e.message, 'bad'); }
    });
  },
  pick(box) {
    const m = modal({ title: t('How do you want to get messages?'), icon: 'bell', foot: `<button class="btn" data-close>${t('Cancel')}</button>`,
      body: `<div class="disk-pick">${CHANNELS.map(([k, n, s]) => `<div class="disk-opt" data-k="${k}"><div class="ic"><i data-i="bell"></i></div><div><b>${n}</b><small>${t(s)}</small></div></div>`).join('')}</div>` });
    m.$$('[data-k]').forEach(o => o.onclick = () => { m.close(); this.edit(box, { id: '', kind: o.dataset.k, on: true, conf: {} }); });
  },
  edit(box, c) {
    const v = f => esc(c.conf[f] || ''), isNew = !c.id;
    const inp = (f, label, help, ph = '', type = 'text') => field(label, `<input type="${type}" data-f="${f}" value="${v(f)}" placeholder="${esc(ph)}" autocapitalize="off" autocomplete="${type === 'password' ? 'new-password' : 'off'}">`, help);
    const how = l => `<ol class="muted" style="margin:0 0 14px;padding-left:20px;line-height:1.7">${l.map(x => `<li>${x}</li>`).join('')}</ol>`;
    const forms = {
      discord: () => how([t('In Discord: open the settings of a channel of your server.'), t('Choose Integrations, Webhooks, New webhook.'), t('Press Copy webhook URL and paste it here.')]) + inp('url', t('Webhook address'), '', 'https://discord.com/api/webhooks/...'),
      telegram: () => how([t('In Telegram: open @BotFather, send /newbot and follow the steps. You get a token.'), t('Send any message to your new bot.'), t('Open @userinfobot to see your own chat number.')]) + inp('token', t('Token'), '', '123456789:ABC...') + inp('chat', t('Chat number'), '', '123456789'),
      mail: () => `<div class="grid g2">${inp('host', t('Mail server (SMTP)'), t('For Gmail: smtp.gmail.com'), 'smtp.example.com')}${field(t('Security'), `<select data-f="security"><option value="tls">SSL/TLS (465)</option><option value="starttls">STARTTLS (587)</option><option value="none">${t('None')} (25)</option></select>`)}
        ${inp('user', t('Username'), '')}${inp('password', t('Password'), t('For Gmail and Outlook: an app password.'), '', 'password')}${inp('from', t('From'), '', 'nas@example.com')}${inp('to', t('To'), t('More addresses: separate with a comma.'), 'you@example.com')}${inp('port', t('Port'), t('Empty = the usual one'), '')}</div>`,
      webhook: () => `<p class="muted" style="margin-top:0">${t('Orbit sends a POST with JSON: title, message, level and time.')}</p>` + inp('url', t('Address'), '', 'http://homeassistant.local:8123/api/webhook/...'),
    };
    const m = modal({ title: CHANNELS.find(x => x[0] === c.kind)[1], icon: 'bell', size: c.kind === 'mail' ? 'lg' : '',
      body: forms[c.kind]() + sw('ncOn', t('Send messages here'), '', c.on),
      foot: `${isNew ? '' : `<button class="btn danger left" id="ncDel">${t('Delete')}</button>`}<button class="btn" id="ncTest">${t('Send a test')}</button><button class="btn primary" id="ncOk">${t('Save')}</button>` });
    if (c.kind === 'mail') m.$('[data-f=security]').value = c.conf.security || 'tls';
    const body = () => { const conf = {}; m.$$('[data-f]').forEach(x => conf[x.dataset.f] = x.value.trim()); return { id: c.id, kind: c.kind, on: m.$('#ncOn').checked, conf }; };
    m.$('#ncTest').onclick = () => busy(m.$('#ncTest'), async () => { await api('notify/test', body()); toast(t('Test sent, look at your phone or mail')); });
    m.$('#ncOk').onclick = () => busy(m.$('#ncOk'), async () => { await api('notify', body()); m.close(); toast(t('Saved')); this.load(box); });
    if (m.$('#ncDel')) m.$('#ncDel').onclick = () => busy(m.$('#ncDel'), async () => { await api('notify/delete', { id: c.id }); m.close(); toast(t('Deleted')); this.load(box); });
  },
};

// ---------- accounts for this page ----------
const Accounts = {
  async load(box) {
    let l; try { l = await api('accounts'); } catch (e) { if (box.isConnected) box.textContent = e.message; return; }
    if (!box.isConnected) return;
    render(box, `<p class="muted" style="margin-top:0">${t('Who may log in on this page. People for the shared folders are on the Sharing page.')}</p>
      ${l.map((a, i) => `<div class="list-item"><div class="ic"><i data-i="${a.role === 'viewer' ? 'eye' : 'shield'}"></i></div><div class="main"><b>${esc(a.name)}${a.me ? ` <span class="pill">${t('You')}</span>` : ''}</b>
        <small>${a.role === 'viewer' ? t('May only look') : t('May do everything')}${a.twoFA ? ' · ' + t('two-step login') : ''}</small></div>
        ${a.me || a.owner ? '' : `<button class="icon-btn" data-ae="${i}" title="${t('Edit')}"><i data-i="edit"></i></button>`}</div>`).join('')}
      <button class="btn mt" id="acAdd"><i data-i="plus"></i>${t('Add account')}</button>`);
    $('#acAdd', box).onclick = () => this.edit(box, null);
    $$('[data-ae]', box).forEach(b => b.onclick = () => this.edit(box, l[b.dataset.ae]));
  },
  edit(box, a) {
    const isNew = !a;
    const m = modal({ title: isNew ? t('Add account') : a.name, icon: 'users',
      body: `${isNew ? field(t('Username'), '<input type="text" id="acName" autocapitalize="off" autocomplete="off">', t('Another name than the people of the shared folders.')) : ''}
        ${field(t('This account'), `<select id="acRole"><option value="viewer">${t('May only look')}</option><option value="admin">${t('May do everything')}</option></select>`, t('Who may only look sees storage, disks, apps and warnings. No files, passwords or logs, and no buttons to change something.'))}
        ${field(isNew ? t('Password') : t('New password'), `<input type="password" id="acPw" autocomplete="new-password" placeholder="${isNew ? '' : t('leave empty to keep')}">`, isNew ? t('At least 8 characters.') : t('Lost their phone? A new password also turns off two-step login.'))}
        <hr class="sep">${field(t('Your own password'), '<input type="password" id="acMine" autocomplete="current-password">', t('To be sure it is you.'))}`,
      foot: `${isNew ? '' : `<button class="btn danger left" id="acDel">${t('Delete')}</button>`}<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="acOk">${isNew ? t('Add') : t('Save')}</button>` });
    if (a) m.$('#acRole').value = a.role;
    m.$('#acOk').onclick = () => busy(m.$('#acOk'), async () => {
      await api('accounts', { new: isNew, name: isNew ? m.$('#acName').value.trim() : a.name, role: m.$('#acRole').value, password: m.$('#acPw').value, mine: m.$('#acMine').value });
      m.close(); toast(t('Saved')); this.load(box);
    });
    if (m.$('#acDel')) m.$('#acDel').onclick = async () => {
      if (!(await confirmBox({ title: t('Delete account'), text: t('{name} can no longer log in here.').replace('{name}', () => '<b>' + esc(a.name) + '</b>'), ok: t('Delete'), danger: true }))) return;
      try { await api('accounts/delete', { name: a.name }); m.close(); toast(t('Deleted')); this.load(box); } catch (e) { toast(e.message, 'bad'); }
    };
  },
};

// ---------- Orbit on your phone ----------
const Phone = {
  async load(box) {
    const url = location.origin + '/';
    let ts = {}; if (!App.hello.viewer) try { ts = await api('tailscale'); } catch (e) { }
    if (!box.isConnected) return;
    render(box, `<div class="twofa"><div class="qr" style="width:150px">${qrSVG(url)}</div><div style="flex:1;min-width:0">
      <p class="muted" style="margin-top:0">${t('Scan this code with the camera of your phone, at home on your wifi.')}</p>
      <p class="muted small"><b>iPhone</b>: ${t('Share, then Add to Home Screen.')}<br><b>Android</b>: ${t('The three dots, then Add to Home screen.')}</p>
      <p class="muted small" style="margin-bottom:0">${t('Orbit then has its own icon and opens like an app.')}${App.hello.viewer || ts.state === 'Running' ? '' : ' ' + t('Also when you are not at home? Turn on Tailscale on the Network page.')}</p></div></div>`);
  },
};

// the settings of an account that may only look
Pages.system.viewer = function (el) {
  render(el, `<div class="grid g2"><div class="card"><h3><i data-i="key"></i>${t('Login')}</h3><p class="muted" style="margin-top:0">${t('You can look, but not change anything.')}</p><div class="row wrap"><button class="btn ok" id="syPw"><i data-i="key"></i>${t('Change password')}</button><span id="sy2fa"></span></div></div>
    <div class="card"><h3><i data-i="phone"></i>${t('On your phone')}</h3><div id="syPhone"></div></div></div>`);
  $('#syPw').onclick = () => changeAdminPassword();
  this.show2fa(); Phone.load($('#syPhone'));
};

// ---------- UPS ----------
const UPS = {
  async load(box) {
    let r; try { r = await api('ups'); } catch (e) { if (box.isConnected) box.textContent = e.message; return; }
    if (!box.isConnected) return;
    const c = r.conf, s = r.status, on = c.mode !== 'off';
    const mins = Math.round(s.runtime / 60);
    render(box, `<h3><i data-i="battery"></i>UPS${on && s.ok ? `<span class="right">${s.battery ? `<span class="pill bad"><span class="dot bad"></span>${t('No power, on battery')}</span>` : `<span class="pill good"><span class="dot good"></span>${t('Power is on')}</span>`}</span>` : ''}</h3>
      ${!on ? `<p class="muted" style="margin-top:0">${t('A UPS is a battery between the wall and your NAS. With its USB cable in the NAS, Orbit turns the NAS off safely before the battery is empty.')}</p><button class="btn" id="upOn"><i data-i="plus"></i>${t('Set up a UPS')}</button>`
      : s.ok ? `<dl class="kv"><dt>${t('Type')}</dt><dd>${esc(s.model || '-')}</dd>${s.charge >= 0 ? `<dt>${t('Battery')}</dt><dd>${s.charge}%${mins ? ' · ' + tf('about {x} minutes', mins) : ''}</dd>` : ''}${s.load ? `<dt>${t('Used power')}</dt><dd>${s.load}%</dd>` : ''}
        <dt>${t('Without power')}</dt><dd>${c.offAfter ? tf('Off after {x} minutes, or sooner when the battery is low', c.offAfter) : t('Off when the battery is almost empty')}</dd></dl>`
      : `<div class="alert warn"><i data-i="alert"></i><div>${t('The UPS does not answer. Check the cable, or choose another driver.')}${s.error ? `<div class="dim small mono">${esc(s.error)}</div>` : ''}</div></div>`}
      ${on ? `<button class="btn mt" id="upOn"><i data-i="edit"></i>${t('Change')}</button>` : ''}`);
    $('#upOn', box).onclick = () => this.edit(box, r);
  },
  async edit(box, r) {
    const c = r.conf; let found = [];
    if (r.mode !== 'container') try { found = await api('ups/find', {}); } catch (e) { }
    const st = { mode: c.mode === 'off' ? (r.mode === 'container' ? 'net' : 'usb') : c.mode };
    const drivers = [['usbhid-ups', 'APC, Eaton, CyberPower, ...'], ['nutdrv_qx', 'PowerWalker, Salicru, Mustek, ...'], ['blazer_usb', 'Megatec'], ['tripplite_usb', 'Tripp Lite'], ['bcmxcp_usb', 'Powerware']];
    if (c.driver && !drivers.some(d => d[0] === c.driver)) drivers.push([c.driver, '']);
    const drv = c.driver || (found[0] && found[0].driver) || 'usbhid-ups';
    const m = modal({ title: 'UPS', icon: 'battery',
      body: `${r.mode === 'container' ? '' : `<div class="seg" style="margin-bottom:16px"><button data-m="usb">${t('USB cable in this NAS')}</button><button data-m="net">${t('On another NAS')}</button></div>`}
        <div id="upUsb">${found.length ? `<div class="alert good"><i data-i="check"></i><div>${t('Found')}: <b>${found.map(f => esc(f.name)).join(', ')}</b></div></div>` : `<div class="alert info"><i data-i="info"></i><div>${t('No known UPS was seen on USB yet. Connect the USB cable, or choose the type yourself.')}</div></div>`}
          ${field(t('Type (driver)'), `<select id="upDrv">${drivers.map(d => `<option value="${esc(d[0])}" ${d[0] === drv ? 'selected' : ''}>${esc(d[0])}${d[1] ? ' (' + d[1] + ')' : ''}</option>`).join('')}</select>`)}</div>
        <div id="upNet"><p class="muted" style="margin-top:0">${t('The UPS is connected to another NAS or computer that shares it (NUT, also on Synology).')}</p>
          <div class="grid g2">${field(t('Address'), `<input type="text" id="upHost" value="${esc(c.host || '')}" placeholder="192.168.1.20">`)}${field(t('Name of the UPS there'), `<input type="text" id="upName" value="${esc(c.name || 'ups')}">`)}${field(t('Username'), `<input type="text" id="upUser" value="${esc(c.user || 'monuser')}" autocomplete="off">`)}${field(t('Password'), `<input type="password" id="upPw" value="${esc(c.password || '')}" autocomplete="new-password">`)}</div></div>
        ${field(t('Turn the NAS off'), `<select id="upAfter">${[0, 2, 5, 10, 20, 30].concat([0, 2, 5, 10, 20, 30].includes(c.offAfter) ? [] : [c.offAfter]).map(n => `<option value="${n}" ${n === c.offAfter ? 'selected' : ''}>${n ? tf('After {x} minutes without power', n) : t('When the battery is almost empty')}</option>`).join('')}</select>`, t('A short cut then does nothing, a long one turns the NAS off safely.'))}`,
      foot: `${c.mode === 'off' ? '' : `<button class="btn danger left" id="upStop">${t('Turn off')}</button>`}<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="upOk">${t('Save')}</button>` });
    const upd = () => { m.$$('[data-m]').forEach(b => b.classList.toggle('on', b.dataset.m === st.mode)); m.$('#upUsb').hidden = st.mode !== 'usb'; m.$('#upNet').hidden = st.mode !== 'net'; };
    m.$$('[data-m]').forEach(b => b.onclick = () => { st.mode = b.dataset.m; upd(); }); upd();
    const save = async body => { const job = await api('ups', body); m.close(); await runJob(Promise.resolve(job), t('Saved')); if (box.isConnected) this.load(box); };
    m.$('#upOk').onclick = () => busy(m.$('#upOk'), () => save(st.mode === 'usb' ? { mode: 'usb', driver: m.$('#upDrv').value, port: c.driver === m.$('#upDrv').value ? c.port : '', offAfter: +m.$('#upAfter').value }
      : { mode: 'net', host: m.$('#upHost').value.trim(), name: m.$('#upName').value.trim(), user: m.$('#upUser').value.trim(), password: m.$('#upPw').value, offAfter: +m.$('#upAfter').value }));
    if (m.$('#upStop')) m.$('#upStop').onclick = () => busy(m.$('#upStop'), () => save({ mode: 'off', offAfter: 0 }));
  },
};

// ---------- Tailscale ----------
const Tailscale = {
  async load(box) {
    let s; try { s = await api('tailscale'); } catch (e) { if (box.isConnected) box.textContent = e.message; return; }
    if (!box.isConnected) return;
    this.draw(box, s);
  },
  draw(box, s) {
    const run = s.state === 'Running', host = s.name || s.ips[0];
    render(box, `<h3><i data-i="globe"></i>${t('Reach the NAS from everywhere')}<span class="right">${run ? `<span class="pill good"><span class="dot good"></span>${t('Connected')}</span>` : ''}</span></h3>
      <p class="muted" style="margin-top:0">${t('Tailscale makes a private network between your NAS, phone and laptop. It is free for home use and you do not have to change your router. Nobody else can reach it.')}</p>
      ${run ? `<dl class="kv"><dt>${t('Address')}</dt><dd>${[s.name, ...s.ips.slice(0, 1)].filter(Boolean).map(a => `<span class="copy">${esc(a)}</span>`).join('<br>')}</dd>${s.account ? `<dt>${t('Account')}</dt><dd>${esc(s.account)}</dd>` : ''}${s.expires ? `<dt>${t('Log in again before')}</dt><dd>${new Date(s.expires * 1000).toLocaleDateString()}</dd>` : ''}</dl>
          <p class="muted small">${t('Install Tailscale on your phone or laptop with the same account. Then open')} <span class="copy mono">http://${esc(host)}${location.protocol === 'http:' && location.port ? ':' + esc(location.port) : ''}</span></p>
          <div class="row wrap"><button class="btn" data-ta="off">${t('Disconnect')}</button><button class="btn ghost" data-ta="logout">${t('Log out')}</button></div>`
      : !s.installed ? `<button class="btn primary" data-ta="install"><i data-i="download"></i>${t('Install Tailscale')}</button>`
      : `<button class="btn primary" data-ta="login"><i data-i="globe"></i>${t('Connect')}</button>`}`);
    $$('[data-ta]', box).forEach(b => b.onclick = () => busy(b, async () => {
      const a = b.dataset.ta;
      if (a === 'install') { if (await runJob(api('tailscale', { action: a }), t('Tailscale is installed')) && box.isConnected) this.load(box); return; }
      if (a === 'logout' && !(await confirmBox({ title: t('Log out'), text: t('The NAS is removed from your Tailscale network.'), ok: t('Log out'), danger: true }))) return;
      const r = await api('tailscale', { action: a });
      if (a === 'login' && r.url) return this.login(box, r.url);
      if (box.isConnected) this.draw(box, r);
    }));
  },
  login(box, url) {
    const m = modal({ title: t('Connect'), icon: 'globe', onClose: () => { clearInterval(timer); if (box.isConnected) this.load(box); },
      body: `<div class="twofa"><div class="qr">${qrSVG(url)}</div><div><p style="margin-top:0">${t('Scan this code, or open the page on this computer. Log in or make a free account and allow the NAS.')}</p>
        <a class="btn primary" href="${esc(url)}" target="_blank" rel="noopener"><i data-i="external"></i>${t('Open the page')}</a><div class="row mt muted small"><span class="spinner sm"></span>${t('Waiting until you are done...')}</div></div></div>`,
      foot: `<button class="btn" data-close>${t('Close')}</button>` });
    const timer = setInterval(async () => { const s = await api('tailscale').catch(() => ({})); if (s.state === 'Running') { toast(t('Connected')); m.close(); } }, 3000);
  },
};

// ---------- activity ----------
const ACT = {
  login: 'Logged in', 'login-failed': 'Wrong password', alert: 'Warning', solved: 'Solved', disktest: 'Monthly health test of the disks',
  shares: 'Shared folder saved', 'shares/delete': 'Shared folder removed', 'shares/rights': 'Rights fixed', 'shares/settings': 'Sharing settings changed',
  users: 'Person saved', 'users/delete': 'Person deleted', accounts: 'Account saved', 'accounts/delete': 'Account deleted', 'account/password': 'Password changed', 'account/smb': 'Shared folders for the admin',
  'account/2fa/enable': 'Two-step login turned on', 'account/2fa/disable': 'Two-step login turned off', pools: 'Pool created', 'pools/import': 'Pool imported', 'pools/action': 'Pool', 'pools/replace': 'Disk of a pool changed', 'pools/vdev': 'Disks added to a pool',
  datasets: 'Dataset created', 'datasets/edit': 'Dataset changed', 'datasets/delete': 'Dataset deleted', snapshots: 'Snapshot taken', 'snapshots/action': 'Snapshot', snaptasks: 'Automatic snapshots changed', 'snaptasks/delete': 'Automatic snapshots changed',
  'crypt/unlock': 'Storage opened', 'crypt/lock': 'Storage locked', 'crypt/password': 'Password of storage changed', 'disks/format': 'Disk formatted', 'disks/wipe': 'Disk wiped', 'disks/unmount': 'Disk disconnected', 'disks/smarttest': 'Health test started', 'disks/autotest': 'Disk settings changed',
  'files/upload': 'Files uploaded', 'files/delete': 'Files deleted', 'files/move': 'Files moved or copied', 'files/rename': 'File renamed', 'files/mkdir': 'Folder created', folders: 'Folder created', 'files/save': 'File changed', 'files/links': 'Share link made', 'files/links/delete': 'Share link removed', 'files/online': 'Share links on the internet',
  'recycle/restore': 'Files put back', 'recycle/delete': 'Recycle bin emptied', 'recycle/settings': 'Recycle bin settings changed', 'dups/delete': 'Files deleted',
  'apps/install': 'App installed', 'apps/action': 'App', 'apps/compose': 'App changed', 'apps/updates': 'Apps updated', 'apps/autoupdate': 'App changed', 'containers/action': 'Container', 'docker/settings': 'App settings changed',
  vms: 'VM created', 'vms/action': 'VM', 'vms/clone': 'VM cloned', 'vms/devices': 'VM changed', 'vms/snapshots': 'VM snapshot', 'vms/enable': 'Virtual machines turned on', iscsi: 'iSCSI disk saved', 'iscsi/delete': 'iSCSI disk deleted', 'iscsi/enable': 'iSCSI turned on',
  system: 'Settings changed', machine: 'Settings changed', network: 'Network changed', services: 'Service', 'system/power': 'Restart or shut down', 'system/updates': 'System updates installed', 'self/update': 'Orbit updated', 'power/schedule': 'Schedule changed', wol: 'Wake other computers', ups: 'UPS changed', tailscale: 'Tailscale',
  'linux/password': 'Linux password changed', 'linux/screen': 'Linux settings changed', 'linux/sync': 'Linux settings changed', 'settings/backups/download': 'Settings downloaded', 'settings/restore': 'Settings put back',
  notify: 'Messages changed', 'notify/delete': 'Messages changed', 'notify/kinds': 'Messages changed', 'backup/place': 'Backup place saved', 'backup/place/delete': 'Backup place deleted', 'backup/task': 'Backup saved', 'backup/action': 'Backup',
};
const ACT_DO = { run: 'Back up now', stop: 'Stop', start: 'Start', restart: 'Restart', reboot: 'Restart', shutdown: 'Shut down', poweroff: 'Shut down', delete: 'Delete', remove: 'Delete', restore: 'Put files back', install: 'Install', login: 'Connect', off: 'Disconnect', logout: 'Log out', update: 'Update', export: 'Export', scrub: 'Check data' };
const actItem = s => (s || '').replace(/\(([a-z]+)\)$/, (m, a) => ACT_DO[a] ? '(' + t(ACT_DO[a]) + ')' : m);
const ActivityLog = {
  async load(box) {
    let l; try { l = await api('activity'); } catch (e) { if (box.isConnected) box.textContent = e.message; return; }
    if (!box.isConnected) return;
    let max = 12, q = '';
    render(box, `${l.length > 12 ? `<div class="search" style="margin-bottom:8px"><i data-i="search"></i><input type="text" id="alQ" placeholder="${t('Search')}"></div>` : ''}<div id="alList"></div>`);
    const draw = () => {
      const hit = l.filter(a => !q || [a.user, a.ip, a.item, t(ACT[a.what] || a.what)].join(' ').toLowerCase().includes(q));
      const kind = a => a.what === 'alert' || a.what === 'login-failed' ? 'warn' : a.what === 'solved' ? 'good' : '';
      render($('#alList', box), hit.slice(0, max).map(a => `<div class="act"><span class="dot ${kind(a)}"></span><div class="grow"><b>${esc(t(ACT[a.what] || a.what))}</b> <span class="muted">${esc(actItem(a.item))}</span></div><span class="dim small">${a.user ? esc(a.user) + ' · ' : ''}${a.ip ? esc(a.ip) + ' · ' : ''}${fmtDate(a.t)}</span></div>`).join('')
        + (hit.length > max ? `<button class="btn sm ghost mt" id="alMore">${t('Show more')}</button>` : '') || `<div class="muted">${t('Nothing yet')}</div>`);
      const mo = $('#alMore', box); if (mo) mo.onclick = () => { max += 50; draw(); };
    };
    if ($('#alQ', box)) $('#alQ', box).oninput = e => { q = e.target.value.trim().toLowerCase(); max = 12; draw(); };
    draw();
  },
};

// ---------- locked storage ----------
const Locks = {
  list: [],
  async load() { try { this.list = FEAT.disks ? await api('crypt') : []; } catch (e) { this.list = []; } },
  of(name) { return this.list.find(l => l.name === name); },
  pill(l) { return !l ? '' : l.locked ? `<span class="pill warn"><i data-i="lock" style="width:12px;height:12px"></i>${t('Locked')}</span>` : `<span class="pill"><i data-i="lock" style="width:12px;height:12px"></i>${t('Encrypted')}</span>`; },
  // the fields for a new encrypted pool or dataset
  fields(id) {
    return `${sw(id, t('Encrypt with a password'), t('Nobody can read the files without it, for example when the NAS or a disk is stolen. This cannot be turned on later.'), false)}
      <div id="${id}Box" hidden><div class="grid g2">${field(t('Password'), `<input type="password" id="${id}Pw" autocomplete="new-password">`, t('At least 8 characters.'))}${field(t('Password again'), `<input type="password" id="${id}Pw2" autocomplete="new-password">`)}</div>
        ${this.keep(id + 'Keep', true)}
        <div class="alert warn"><i data-i="alert"></i><div>${t('Write this password down and keep it outside the NAS. Without it the files are lost, nobody can get them back.')}</div></div></div>`;
  },
  keep(id, on) { return sw(id, t('Open by itself after a restart'), t('Handy, and safe when a disk is stolen or sold. Off = safest: after every restart you type the password here first.'), on); },
  wire(m, id) { m.$('#' + id).onchange = e => { m.$('#' + id + 'Box').hidden = !e.target.checked; }; },
  read(m, id) {
    if (!m.$('#' + id).checked) return {};
    const pw = m.$('#' + id + 'Pw').value;
    if (pw.length < 8) throw new Error(t('Password must be at least 8 characters'));
    if (pw !== m.$('#' + id + 'Pw2').value) throw new Error(t('The passwords are not the same'));
    return { password: pw, keepKey: m.$('#' + id + 'Keep').checked };
  },
  menu(l) {
    if (!l) return [];
    if (l.locked) return [{ icon: 'key', label: t('Open'), run: () => this.open(l) }];
    return [{ icon: 'lock', label: t('Lock now'), run: () => this.lock(l) },
      { icon: 'key', label: t('Change password'), run: () => this.password(l) },
      { icon: 'restart', label: l.auto ? t('Ask the password after a restart') : t('Open by itself after a restart'), run: () => l.auto ? this.auto(l) : this.open(l, true) }];
  },
  open(l, only) {
    const m = modal({ title: only ? t('Open by itself after a restart') : t('Open {name}').replace('{name}', () => l.name), icon: 'key',
      body: field(t('Password'), '<input type="password" id="luPw" autocomplete="off">') + (only ? '' : this.keep('luKeep', l.auto)),
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="luOk">${only ? t('Save') : t('Open')}</button>` });
    m.$('#luOk').onclick = () => busy(m.$('#luOk'), async () => {
      const job = await api('crypt/unlock', { name: l.name, password: m.$('#luPw').value, keep: only || m.$('#luKeep').checked });
      m.close();
      if (await runJob(Promise.resolve(job), only ? t('Saved') : t('The storage is open'))) App.reload();
    });
  },
  async auto(l) { try { await api('crypt/unlock', { name: l.name, keep: false }); toast(t('Saved')); App.reload(); } catch (e) { toast(e.message, 'bad'); } },
  async lock(l) {
    if (!(await confirmBox({ title: t('Lock now'), text: t('Shared folders and apps on {name} stop until you open it again.').replace('{name}', () => '<b>' + esc(l.name) + '</b>'), ok: t('Lock now') }))) return;
    await runJob(api('crypt/lock', { name: l.name }), t('Locked')); App.reload();
  },
  password(l) {
    const m = modal({ title: t('Change password') + ' · ' + l.name, icon: 'key',
      body: `${field(t('Current password'), '<input type="password" id="lcOld" autocomplete="off">')}<div class="grid g2">${field(t('New password'), '<input type="password" id="lcNew" autocomplete="new-password">', t('At least 8 characters.'))}${field(t('New password again'), '<input type="password" id="lcNew2" autocomplete="new-password">')}</div>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="lcOk">${t('Save')}</button>` });
    m.$('#lcOk').onclick = () => busy(m.$('#lcOk'), async () => {
      if (m.$('#lcNew').value !== m.$('#lcNew2').value) throw new Error(t('The passwords are not the same'));
      await api('crypt/password', { name: l.name, old: m.$('#lcOld').value, new: m.$('#lcNew').value }); m.close(); toast(t('Password changed'));
    });
  },
};

// ---------- history of a disk ----------
const DiskHistory = {
  async load(box, d) {
    let h; try { h = await api('disks/history?disk=' + encodeURIComponent(d.id)); } catch (e) { return; }
    if (!box.isConnected) return;
    const hours = h.hours || [], days = h.days || [];
    if (hours.length < 3) { render(box, `<hr class="sep"><b>${t('History')}</b><p class="muted small">${t('Orbit writes down the temperature and health every hour. The graph appears here after a few hours.')}</p>`); return; }
    const first = days[0], last = days[days.length - 1], more = last && first ? last.bad - first.bad : 0;
    render(box, `<hr class="sep"><div class="row wrap"><b>${t('Temperature')}</b><span class="spacer"></span>${days.length > 7 ? `<div class="seg sm"><button data-r="w" class="on">${t('Week')}</button><button data-r="y">${t('Year')}</button></div>` : `<span class="dim small">${t('last 7 days')}</span>`}</div><div class="dh"></div>
      ${days.length > 1 ? `<div class="small ${more > 0 ? 'warn-t' : 'muted'}" style="margin-top:8px">${more > 0 ? tf('{x} new bad spots since {y}', more, new Date(first.d).toLocaleDateString()) : tf('No new bad spots since {x}', new Date(first.d).toLocaleDateString())}</div>` : ''}`);
    const draw = r => this.chart($('.dh', box), r === 'y' ? days.filter(x => x.max).slice(-365).map(x => ({ t: new Date(x.d).getTime(), v: x.max, lo: x.min, day: 1 })) : hours.map(x => ({ t: x.t * 1000, v: x.c })));
    $$('[data-r]', box).forEach(b => b.onclick = () => { $$('[data-r]', box).forEach(x => x.classList.toggle('on', x === b)); draw(b.dataset.r); });
    draw('w');
  },
  // one line with a quiet grid; move over it to read a value
  chart(el, pts) {
    const W = Math.max(280, el.clientWidth || 460), H = 150, L = 34, R = 10, T = 10, B = 22;
    const vals = pts.flatMap(p => p.lo ? [p.v, p.lo] : [p.v]);
    let lo = Math.floor((Math.min(...vals) - 2) / 5) * 5, hi = Math.ceil((Math.max(...vals) + 2) / 5) * 5; if (hi - lo < 10) hi = lo + 10;
    const t0 = pts[0].t, t1 = Math.max(pts[pts.length - 1].t, t0 + 1);
    const x = v => L + (v - t0) / (t1 - t0) * (W - L - R), y = v => T + (hi - v) / (hi - lo) * (H - T - B);
    const gap = pts[0].day ? 3 * 864e5 : 3 * 36e5; // the NAS was off or the disk slept: no line there
    const path = pts.map((p, i) => (i && p.t - pts[i - 1].t < gap ? 'L' : 'M') + x(p.t).toFixed(1) + ' ' + y(p.v).toFixed(1)).join('');
    const loc = { nl: 'nl-NL', de: 'de-DE', fr: 'fr-FR', es: 'es-ES' }[LANG] || undefined;
    const lab = v => new Date(v).toLocaleDateString(loc, pts[0].day ? { month: 'short', day: 'numeric' } : { weekday: 'short', day: 'numeric' });
    const step = hi - lo > 25 ? 10 : 5, grid = []; for (let v = Math.ceil(lo / step) * step; v <= hi; v += step) grid.push(v);
    const ticks = t1 - t0 < 2 * 864e5 ? [t0, t1] : [0, 1, 2, 3].map(i => t0 + (t1 - t0) * i / 3);
    el.innerHTML = `<svg viewBox="0 0 ${W} ${H}" width="100%" height="${H}" role="img" aria-label="${t('Temperature')}" style="display:block;touch-action:pan-y">
      ${grid.map(v => `<line x1="${L}" x2="${W - R}" y1="${y(v)}" y2="${y(v)}" stroke="var(--line)"/><text x="${L - 6}" y="${y(v) + 4}" text-anchor="end">${v}°</text>`).join('')}
      ${ticks.map((v, i) => `<text x="${x(v)}" y="${H - 5}" text-anchor="${i === 0 ? 'start' : i === ticks.length - 1 ? 'end' : 'middle'}">${lab(v)}</text>`).join('')}
      <path d="${path}" fill="none" stroke="var(--acc)" stroke-width="2" stroke-linejoin="round" stroke-linecap="round"/>
      <g class="cur" visibility="hidden"><line y1="${T}" y2="${H - B}" stroke="var(--dim)"/><circle r="4.5" fill="var(--acc)" stroke="var(--panel)" stroke-width="2"/></g></svg><div class="tip" hidden></div>`;
    const svg = $('svg', el), cur = $('.cur', el), tip = $('.tip', el);
    svg.onpointermove = e => {
      const r = svg.getBoundingClientRect(), at = t0 + ((e.clientX - r.left) / r.width * W - L) / (W - L - R) * (t1 - t0);
      const p = pts.reduce((a, b) => Math.abs(b.t - at) < Math.abs(a.t - at) ? b : a), px = x(p.t);
      cur.setAttribute('visibility', 'visible'); $('line', cur).setAttribute('x1', px); $('line', cur).setAttribute('x2', px); $('circle', cur).setAttribute('cx', px); $('circle', cur).setAttribute('cy', y(p.v));
      tip.hidden = false; tip.innerHTML = `<b>${p.day ? p.lo + ' - ' + p.v : p.v}°C</b> <span class="muted">${p.day ? lab(p.t) : fmtDate(p.t / 1000)}</span>`;
      const w = tip.offsetWidth; tip.style.left = Math.min(r.width - w, Math.max(0, px / W * r.width - w / 2)) + 'px';
    };
    svg.onpointerleave = () => { cur.setAttribute('visibility', 'hidden'); tip.hidden = true; };
  },
};
