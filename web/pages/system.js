Pages.system = {
  async show(el) {
    if (App.hello.viewer) return this.viewer(el);
    let s;
    try { s = await api('system'); } catch (e) { render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    const st = s.settings;
    render(el, `<div class="grid g2">
      <div class="card"><h3><i data-i="info"></i>${t('General')}</h3>
        ${field(t('NAS name'), `<input type="text" id="syHost" value="${esc(s.hostname)}">`, t('The name in the network. Letters, numbers and - only.'))}
        ${field(t('Time zone'), `<select id="syTz">${s.timezones.map(z => `<option ${z === s.timezone ? 'selected' : ''}>${esc(z)}</option>`).join('')}</select>`)}
        <div class="row wrap"><button class="btn primary" id="sySave">${t('Save')}</button>${App.hello.tourDone ? `<button class="btn ghost" id="syTour"><i data-i="sparkle"></i>${t('Show the first steps again')}</button>` : ''}</div>
      </div>
      <div class="card"><h3><i data-i="sparkle"></i>${t('Look')}</h3>
        ${field(t('Language'), `<select id="syLang">${Object.entries(LANGS).map(([k, v]) => `<option value="${k}">${v}</option>`).join('')}</select>`)}
        <label class="f"><span>${t('Theme')}</span><div class="seg" id="syTheme">${[['dark', 'Dark'], ['light', 'Light'], ['auto', 'Automatic']].map(([k, l]) => `<button data-th="${k}" class="${(st.theme || 'dark') === k ? 'on' : ''}">${t(l)}</button>`).join('')}</div><small>${t('Automatic follows the setting of your computer or phone.')}</small></label>
        <label class="f"><span>${t('Colour')}</span><div class="row wrap">${Object.keys(ACCENTS).map(a => `<button class="acc-dot ${a === (st.accent || 'violet') ? 'on' : ''}" data-acc="${a}" style="background:${ACCENTS[a][0]}" title="${a}"></button>`).join('')}</div></label>
      </div>
      <div class="card"><h3><i data-i="key"></i>${t('Login')}</h3>
        ${field(t('Stay logged in for'), `<select id="syDays">${[1, 7, 30, 90, 365, -1].map(d => `<option value="${d}" ${d === (st.sessionDays || 30) ? 'selected' : ''}>${d === -1 ? t('Always') : d + ' ' + t(d === 1 ? 'day' : 'days')}</option>`).join('')}</select>`)}
        ${sw('syHttps', t('Always use a secure connection (https)'), t('Your browser shows a warning the first time, because the certificate is made by the NAS itself. That is normal.'), st.forceHttps)}
        <div class="row wrap"><button class="btn" id="syPw"><i data-i="key"></i>${t('Change password')}</button><span id="sy2fa"></span></div>
        <p class="muted small">${t('After 3 wrong passwords, login is blocked for 5 minutes.')}</p>
      </div>
      <div class="card"><h3><i data-i="bell"></i>${t('Messages')}</h3><div id="syNotify"><div class="spinner sm"></div></div></div>
      <div class="card"><h3><i data-i="users"></i>${t('Accounts')}</h3><div id="syAcc"><div class="spinner sm"></div></div></div>
      <div class="card"><h3><i data-i="phone"></i>${t('On your phone')}</h3><div id="syPhone"><div class="spinner sm"></div></div></div>
      ${FEAT.network ? `<div class="card"><h3><i data-i="clock"></i>${t('Time')}</h3><div id="syTime"><div class="spinner sm"></div></div></div>
      <div class="card"><h3><i data-i="key"></i>${t('Remote access')}</h3><div id="syRemote"><div class="spinner sm"></div></div></div>` : ''}
      <div class="card"><h3><i data-i="linux"></i>${t('Linux login')}</h3><div id="syLinux"><div class="spinner sm"></div></div></div>
      ${FEAT.disks ? `<div class="card"><h3><i data-i="undo"></i>${t('Settings backup')}</h3><div id="syBackup"><div class="spinner sm"></div></div></div>` : ''}
      <div class="card"><h3><i data-i="shield"></i>${t('About')}</h3>
        <dl class="kv"><dt>${t('Version')}</dt><dd>${BRAND} ${esc(s.version)}</dd><dt>${t('Based on')}</dt><dd>${esc(s.os)}</dd><dt>Kernel</dt><dd>${esc(s.kernel)}</dd></dl>
      </div>
    </div>`);
    const style = document.createElement('style');
    style.textContent = '.acc-dot{width:30px;height:30px;border-radius:50%;border:2px solid transparent;cursor:pointer;outline:2px solid transparent;outline-offset:2px}.acc-dot.on{outline-color:var(--text)}';
    el.appendChild(style);
    Pages.system.linux();
    Pages.system.backup();
    Notify.load($('#syNotify')); Accounts.load($('#syAcc')); Phone.load($('#syPhone'));
    $('#syLang').value = LANG;
    $('#syLang').onchange = async e => { await api('system', { lang: e.target.value }); setLang(e.target.value); App.hello.lang = e.target.value; App.showShell(); };
    $$('[data-th]', el).forEach(b => b.onclick = async () => {
      $$('[data-th]', el).forEach(x => x.classList.toggle('on', x === b));
      applyLook(b.dataset.th);
      await api('system', { theme: b.dataset.th });
    });
    $$('[data-acc]', el).forEach(b => b.onclick = async () => {
      applyLook(null, b.dataset.acc);
      $$('[data-acc]', el).forEach(x => x.classList.toggle('on', x === b));
      await api('system', { accent: b.dataset.acc });
    });
    if (FEAT.network) this.machine();
    $('#syDays').onchange = async e => { await api('system', { sessionDays: +e.target.value }); toast(t('Saved')); };
    $('#syPw').onclick = () => changeAdminPassword();
    const gs = $('#syTour'); if (gs) gs.onclick = async () => { await api('system', { tourDone: false }); App.hello.tourDone = false; location.hash = 'overview'; };
    this.show2fa();
    $('#syHttps').onchange = async e => {
      const on = e.target.checked;
      await api('system', { forceHttps: on });
      toast(t('Saved'));
      if (on && location.protocol === 'http:') setTimeout(() => location.href = 'https://' + location.hostname + '/#system', 700);
    };
    $('#sySave').onclick = () => busy($('#sySave'), async () => {
      await api('system', { hostname: $('#syHost').value.trim(), timezone: $('#syTz').value });
      App.hello.hostname = $('#syHost').value.trim(); $('#hostName').textContent = App.hello.hostname;
      toast(t('Saved'));
    });
  }
};

Pages.system.machine = async function () {
  let m;
  try { m = await api('machine'); } catch (e) { return; }
  render($('#syTime'), `<div class="row wrap" style="margin-bottom:12px">${m.timeSynced ? `<span class="pill good"><span class="dot good"></span>${t('Clock is in sync')}</span>` : `<span class="pill warn"><span class="dot warn"></span>${t('Clock not in sync')}</span>`}
      <span class="spacer"></span><button class="btn sm ghost" id="ntpNow"><i data-i="refresh"></i>${t('Sync now')}</button></div>
    ${field(t('Time servers (NTP)'), `<input type="text" id="ntpList" value="${esc(m.ntp)}" placeholder="pool.ntp.org">`, t('Empty = standard servers. More servers: separate with a space.'))}
    <button class="btn" id="ntpSave">${t('Save')}</button>`);
  render($('#syRemote'), `${sw('sshOn', 'SSH', t('Log in with a terminal, for advanced users.'), m.sshActive)}
    <div class="grid g2">${field(t('SSH port'), `<input type="number" id="sshPort" value="${m.sshPort}">`)}<div>${sw('sshPw', t('Log in with password'), t('Off = only with a key'), m.sshPassword)}</div></div>
    <hr class="sep"><div class="grid g2">${field(t('Web port (http)'), `<input type="number" id="webHttp" value="${m.httpPort}">`)}${field(t('Web port (https)'), `<input type="number" id="webHttps" value="${m.httpsPort}">`)}</div>
    <button class="btn" id="remSave">${t('Save')}</button>`);
  $('#ntpNow').onclick = () => busy($('#ntpNow'), async () => { await api('machine', { syncNow: true }); toast(t('Done')); setTimeout(() => Pages.system.machine(), 3000); });
  $('#ntpSave').onclick = () => busy($('#ntpSave'), async () => { await api('machine', { ntp: $('#ntpList').value }); toast(t('Saved')); Pages.system.machine(); });
  $('#sshOn').onchange = async e => { try { await api('machine', { ssh: e.target.checked }); toast(t('Saved')); } catch (err) { toast(err.message, 'bad'); } };
  $('#remSave').onclick = () => busy($('#remSave'), async () => {
    const hp = +$('#webHttp').value, sp = +$('#webHttps').value;
    const body = { sshPort: +$('#sshPort').value, sshPassword: $('#sshPw').checked };
    const portsChanged = hp !== m.httpPort || sp !== m.httpsPort;
    if (portsChanged) { body.httpPort = hp; body.httpsPort = sp; }
    await api('machine', body);
    if (portsChanged) {
      toast(t('Saved. The page moves to the new port.'));
      const https = location.protocol === 'https:';
      setTimeout(() => location.href = `${location.protocol}//${location.hostname}:${https ? sp : hp}/#system`, 3000);
    } else toast(t('Saved'));
  });
};

// the Linux system under Orbit: password for SSH and the screen of the NAS
Pages.system.linux = async function () {
  const box = $('#syLinux'); if (!box) return;
  let r;
  try { r = await api('linux'); } catch (e) { if (box.isConnected) box.textContent = e.message; return; }
  if (!box.isConnected) return;
  const user = r.accounts[0], again = () => { if (box.isConnected) Pages.system.linux(); App.refreshNote(); };
  render(box, `${user === 'root' ? '' : `<div class="copy mono" style="margin-bottom:10px">ssh ${esc(user)}@${esc(location.hostname)}</div>`}
    ${sw('lxSync', t('Same password as this page'), esc(tf('The Linux accounts {x} always get the password of {y}.', r.accounts.join(', '), r.owner)), r.sync)}
    ${r.sync ? '' : `<div class="row" style="margin:4px 0 8px"><button class="btn" id="lxPw"><i data-i="key"></i>${t('Change Linux password')}</button></div>`}
    ${sw('lxScr', t('No login on the screen of the NAS'), t('After a restart the screen and keyboard on the NAS (or the console in Proxmox) work right away. Everyone who can reach them can then do everything.'), r.noLogin)}`);
  if ($('#lxPw')) $('#lxPw').onclick = () => Pages.system.linuxPassword();
  // turning something on asks for the password, turning it off does not
  const ask = (id, path, title, note) => $(id).onchange = async e => {
    if (!e.target.checked) { try { await api(path, { on: false }); toast(t('Saved')); } catch (err) { toast(err.message, 'bad'); } again(); return; }
    const m = modal({ title, icon: 'key', body: (note ? `<p class="muted" style="margin-top:0">${note}</p>` : '') + field(t('Your admin password'), '<input type="password" id="lsA" autocomplete="current-password">', t('To be sure it is you.')),
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="lsOk">${t('Turn on')}</button>`, onClose: again });
    m.$('#lsOk').onclick = () => busy(m.$('#lsOk'), async () => { await api(path, { on: true, password: m.$('#lsA').value }); toast(t('Saved')); m.close(); });
  };
  ask('#lxScr', 'linux/screen', t('No login on the screen of the NAS'));
  ask('#lxSync', 'linux/sync', t('Same password as this page'), esc(tf('The password of {x} changes to your admin password now.', r.accounts.join(', '))));
};
Pages.system.linuxPassword = async function () {
  const r = await api('linux');
  const m = modal({ title: t('Change Linux password'), icon: 'key',
    body: `${r.users.length > 1 ? field(t('Account'), `<select id="lpU">${r.users.map(u => `<option value="${esc(u)}">${esc(u)}${u === 'root' ? ' (' + t('not for SSH') + ')' : ''}</option>`).join('')}</select>`) : ''}
      <div class="grid g2">${field(t('New password'), '<input type="password" id="lpN" autocomplete="new-password">', t('At least 8 characters.'))}${field(t('New password again'), '<input type="password" id="lpN2" autocomplete="new-password">')}</div>
      ${field(t('Your admin password'), '<input type="password" id="lpA" autocomplete="current-password">', t('To be sure it is you.'))}`,
    foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="lpOk">${t('Save')}</button>` });
  m.$('#lpOk').onclick = () => busy(m.$('#lpOk'), async () => {
    if (m.$('#lpN').value !== m.$('#lpN2').value) throw new Error(t('The passwords are not the same'));
    await api('linux/password', { user: m.$('#lpU') ? m.$('#lpU').value : r.users[0], new: m.$('#lpN').value, password: m.$('#lpA').value });
    m.close(); toast(t('Password changed')); App.refreshNote(); if ($('#syLinux')) Pages.system.linux();
  });
};

// two-step login (code from an authenticator app)
Pages.system.show2fa = async function () {
  const box = $('#sy2fa'); if (!box) return;
  let st; try { st = await api('account/2fa'); } catch (e) { return; }
  if (!box.isConnected) return;
  render(box, st.on
    ? `<button class="btn ok" id="tfOff"><i data-i="shield"></i>${t('Two-step login')}: ${t('On')}</button>${st.recoveryLeft < 3 ? `<span class="warn-t small">${tf('{x} recovery codes left', st.recoveryLeft)}</span>` : ''}`
    : `<button class="btn ok" id="tfOn"><i data-i="shield"></i>${t('Turn on two-step login')}</button>`);
  const on = $('#tfOn'), off = $('#tfOff');
  if (on) on.onclick = () => twoFASetup();
  if (off) off.onclick = () => {
    const m = modal({ title: t('Turn off two-step login'), icon: 'shield',
      body: `<p class="muted" style="margin-top:0">${t('After this, your password alone is enough to log in.')}</p>${field(t('Current password'), '<input type="password" id="tfPw" autocomplete="current-password">')}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn danger solid" id="tfOk">${t('Turn off')}</button>` });
    m.$('#tfOk').onclick = () => busy(m.$('#tfOk'), async () => { await api('account/2fa/disable', { password: m.$('#tfPw').value }); m.close(); toast(t('Two-step login is off')); Pages.system.show2fa(); });
  };
};

async function twoFASetup() {
  const st = await api('account/2fa/start', {});
  let svg = '';
  try { const q = qrcode(0, 'M'); q.addData(st.uri); q.make(); svg = q.createSvgTag({ cellSize: 5, margin: 3, scalable: true }); } catch (e) { }
  const m = modal({ title: t('Turn on two-step login'), icon: 'shield', size: 'lg',
    body: `<p class="muted" style="margin-top:0">${t('After your password, Orbit also asks for a code from an app on your phone. Then a stolen password alone is not enough.')}</p>
      <div class="twofa"><div class="qr">${svg}</div><div>
        <b>1. ${t('Scan this code')}</b><p class="muted small">${t('Use an authenticator app, like Google Authenticator, Microsoft Authenticator, Bitwarden or 2FAS.')}</p>
        <p class="muted small">${t('Cannot scan? Type this key in the app:')}</p><div class="copy mono" style="word-break:break-all">${esc(st.secret.replace(/(.{4})/g, '$1 ').trim())}</div>
        <b style="display:block;margin-top:14px">2. ${t('Type the code the app shows')}</b>
        <input type="text" id="tfCode" inputmode="numeric" autocomplete="one-time-code" placeholder="123456" maxlength="6" style="margin-top:8px;max-width:180px;font-size:18px;letter-spacing:3px">
      </div></div><div id="tfOut"></div>`,
    foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="tfOk">${t('Turn on')}</button>` });
  m.$('#tfCode').focus();
  m.$('#tfCode').onkeydown = e => { if (e.key === 'Enter') m.$('#tfOk').click(); };
  m.$('#tfOk').onclick = () => busy(m.$('#tfOk'), async () => {
    const r = await api('account/2fa/enable', { code: m.$('#tfCode').value });
    const list = r.recovery.join('\n');
    render(m.$('.modal-body'), `<div class="alert good"><i data-i="check"></i><div>${t('Two-step login is on.')}</div></div>
      <p><b>${t('Save these recovery codes')}</b></p>
      <p class="muted small" style="margin-top:0">${t('Lost your phone? Each code lets you log in once. Keep them somewhere safe, for example in your password manager.')}</p>
      <pre class="log" style="font-size:15px;letter-spacing:1px">${esc(list)}</pre>
      <div class="row"><button class="btn" id="tfCopy"><i data-i="copy"></i>${t('Copy')}</button><button class="btn" id="tfDl"><i data-i="download"></i>${t('Download')}</button></div>`);
    m.$('#tfCopy').onclick = () => copyText(list);
    m.$('#tfDl').onclick = () => { const a = document.createElement('a'); a.href = URL.createObjectURL(new Blob(['Orbit recovery codes (' + (App.hello.hostname || '') + ')\n\n' + list + '\n'], { type: 'text/plain' })); a.download = 'orbit-recovery-codes.txt'; a.click(); };
    render(m.$('.modal-foot'), `<button class="btn primary" data-close2>${t('I saved them')}</button>`);
    m.$('[data-close2]').onclick = () => m.close();
    Pages.system.show2fa();
  });
}

Pages.network = {
  async show(el) {
    let n;
    try { n = await api('network'); } catch (e) { render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    render(el, `${!FEAT.network ? `<div class="alert info"><i data-i="info"></i><div>${t('This NAS runs in a container. The network is set on the host (for example in Proxmox).')}</div></div>` : ''}${n.pending ? `<div class="alert warn"><i data-i="clock"></i><div class="grow">${t('A network change is waiting for your OK. Without OK it is undone automatically.')}</div><button class="btn sm primary" id="nfOk">${t('Keep')}</button><button class="btn sm" id="nfUndo">${t('Undo')}</button></div>` : ''}
      <div class="stack">${!n.ifs.length ? emptyState('network', t('No network cards found'), '') : ''}${n.ifs.map((i, k) => `<div class="card"><div class="pool-head"><div class="ic"><i data-i="network"></i></div>
        <div style="flex:1"><div class="row"><h3>${esc(i.name)}</h3>${i.up ? `<span class="pill good"><span class="dot good"></span>${t('Connected')}</span>` : `<span class="pill bad">${t('No cable')}</span>`}${i.speed > 0 ? `<span class="pill">${i.speed >= 1000 ? i.speed / 1000 + ' Gbit/s' : i.speed + ' Mbit/s'}</span>` : ''}</div>
        <div class="muted small mono">${esc(i.mac)}</div></div>${FEAT.network ? `<button class="btn sm" data-e="${k}"><i data-i="edit"></i>${t('Change')}</button>` : ''}</div>
        <dl class="kv mt"><dt>${t('Address')}</dt><dd>${(i.addrs || []).map(a => esc(a)).join('<br>') || '-'}</dd>
        <dt>${t('Type')}</dt><dd>${i.dhcp ? t('Automatic (DHCP)') : t('Fixed address')}</dd>
        <dt>${t('Gateway')}</dt><dd>${esc(i.gateway || '-')}</dd><dt>DNS</dt><dd>${esc((i.dns || []).join(', ') || '-')}</dd></dl></div>`).join('')}${App.hello.viewer ? '' : '<div class="card" id="tsCard"><div class="spinner sm"></div></div>'}</div>`);
    if ($('#tsCard')) Tailscale.load($('#tsCard'));
    if (n.pending) {
      $('#nfOk').onclick = () => busy($('#nfOk'), async () => { await api('network', { action: 'confirm' }); App.reload(); });
      $('#nfUndo').onclick = () => busy($('#nfUndo'), async () => { await api('network', { action: 'revert' }); toast(t('Undone')); setTimeout(() => App.reload(), 3000); });
    }
    $$('[data-e]', el).forEach(b => b.onclick = () => this.edit(n.ifs[b.dataset.e]));
  },
  edit(i) {
    const v4 = (i.addrs || []).find(a => a.includes('.')) || '';
    const m = modal({
      title: t('Network') + ' ' + i.name, icon: 'network',
      body: `<div class="seg" style="margin-bottom:16px"><button data-m="dhcp" class="${i.dhcp ? 'on' : ''}">${t('Automatic (DHCP)')}</button><button data-m="static" class="${i.dhcp ? '' : 'on'}">${t('Fixed address')}</button></div>
        <div id="neStatic">${field(t('Address'), `<input type="text" id="neAddr" value="${esc(v4)}" placeholder="192.168.1.50/24">`, t('IP address with /24 at the end (normal home network)'))}
        ${field(t('Gateway'), `<input type="text" id="neGw" value="${esc(i.gateway || '')}" placeholder="192.168.1.1">`, t('Usually your router'))}</div>
        ${field('MTU', `<input type="number" id="neMtu" value="${i.mtu || 1500}">`, t('Leave on 1500 unless your network uses jumbo frames (9000).'))}
        ${field('DNS', `<input type="text" id="neDns" value="${esc((i.dns || []).join(', '))}" placeholder="1.1.1.1, 9.9.9.9">`, t('Empty = automatic'))}
        <div class="alert info"><i data-i="info"></i><div>${t('If the NAS cannot be reached after the change, it goes back to the old settings by itself after 90 seconds.')}</div></div>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="neOk">${t('Apply')}</button>`
    });
    let mode = i.dhcp ? 'dhcp' : 'static';
    const upd = () => { m.$$('[data-m]').forEach(b => b.classList.toggle('on', b.dataset.m === mode)); m.$('#neStatic').hidden = mode === 'dhcp'; };
    m.$$('[data-m]').forEach(b => b.onclick = () => { mode = b.dataset.m; upd(); }); upd();
    m.$('#neOk').onclick = () => busy(m.$('#neOk'), async () => {
      const dns = m.$('#neDns').value.split(/[\s,]+/).filter(Boolean);
      const r = await api('network', { action: 'apply', iface: i.name, dhcp: mode === 'dhcp', address: m.$('#neAddr').value.trim(), gateway: m.$('#neGw').value.trim(), dns, mtu: +m.$('#neMtu').value || 0 });
      m.close();
      this.waitConfirm(r);
    });
  },
  waitConfirm(p) {
    const newIp = p.newIp;
    const sameHost = !newIp || newIp === location.hostname;
    const url = newIp ? `${location.protocol}//${newIp}${location.port ? ':' + location.port : ''}/#network` : '';
    const m = modal({
      title: t('Check the connection'), icon: 'clock',
      body: `<p class="muted" style="margin-top:0">${sameHost ? t('Applying the new settings...') : t('Open the NAS on its new address and press Keep there.')}</p>
        ${!sameHost ? `<p><a href="${esc(url)}" target="_blank" class="btn primary"><i data-i="external"></i>${esc(newIp)}</a></p>` : ''}
        <div class="row"><span class="spinner sm"></span><span id="ncLeft"></span></div>`,
      foot: `<button class="btn" id="ncUndo">${t('Undo')}</button><button class="btn primary" id="ncOk" ${sameHost ? '' : 'hidden'}>${t('Keep')}</button>`
    });
    const tick = setInterval(async () => {
      const left = Math.max(0, p.deadline - Math.floor(Date.now() / 1000));
      const el = m.$('#ncLeft'); if (!el) { clearInterval(tick); return; }
      el.textContent = left + ' ' + t('seconds until undo');
      if (left <= 0) { clearInterval(tick); m.close(); setTimeout(() => App.reload(), 4000); }
    }, 1000);
    m.$('#ncUndo').onclick = () => busy(m.$('#ncUndo'), async () => { clearInterval(tick); try { await api('network', { action: 'revert' }); } catch (e) { } m.close(); setTimeout(() => App.reload(), 3000); });
    m.$('#ncOk').onclick = () => busy(m.$('#ncOk'), async () => { await api('network', { action: 'confirm' }); clearInterval(tick); m.close(); toast(t('Network saved')); App.reload(); });
  }
};

Pages.power = {
  async show(el) {
    const look = App.hello.viewer;
    render(el, `<div class="grid g2">
      <div class="stack">
        <div class="card"><h3>${logoSVG(20)}${BRAND}<span class="right"><button class="btn sm ghost" id="selfCheck"><i data-i="refresh"></i>${t('Check now')}</button></span></h3><div id="selfBody"><div class="spinner sm"></div></div></div>
        <div class="card"><h3><i data-i="download"></i>${t('System updates')}<span class="right"><button class="btn sm ghost" id="upCheck"><i data-i="refresh"></i>${t('Check now')}</button></span></h3>
          <p class="muted small" style="margin-top:-6px">${t('Security and bug fixes for Debian, the operating system that runs under the NAS. Install them now and then.')}</p><div id="upBody"><div class="spinner sm"></div></div></div>
      </div>
      <div class="card" ${look ? 'hidden' : ''}><h3><i data-i="power"></i>${t('Power')}</h3>
        <p class="muted" style="margin-top:0">${t('Apps and file copies stop while the NAS restarts or is off.')}</p>
        <div class="row"><button class="btn" id="pwReboot"><i data-i="restart"></i>${t('Restart')}</button><button class="btn danger" id="pwOff"><i data-i="power"></i>${t('Shut down')}</button></div></div>
    </div>
    <div class="grid g2 mt"><div class="card" id="ppCard" ${look ? 'hidden' : ''}><div class="spinner sm"></div></div><div class="card" id="wolCard" ${look ? 'hidden' : ''}><div class="spinner sm"></div></div><div class="card" id="upsCard"><div class="spinner sm"></div></div></div>`);
    const loadUp = async refresh => {
      try {
        const u = await api('system/updates' + (refresh ? '?refresh=1' : ''));
        if (!el.isConnected) return; // you went to another page meanwhile
        render($('#upBody'), `${u.reboot ? `<div class="alert warn"><i data-i="restart"></i><div>${t('Restart needed to finish an update.')}</div></div>` : ''}
          ${u.packages && u.packages.length ? `<p style="margin-top:0"><b>${u.packages.length}</b> ${t(u.packages.length === 1 ? 'update available' : 'updates available')}</p>
            <div class="small muted" style="max-height:160px;overflow:auto;margin-bottom:12px">${u.packages.map(p => `<div>${esc(p.Name)} <span class="dim">${esc(p.From)} → ${esc(p.To)}</span></div>`).join('')}</div>
            <button class="btn primary" id="upRun"><i data-i="download"></i>${t('Install updates')}</button>`
            : `<div class="row"><i data-i="check" class="ok-t"></i>${t('Your system is up to date.')}</div>`}`);
        const b = $('#upRun'); if (b) b.onclick = () => busy(b, async () => { if (await runJob(api('system/updates', {}), t('Updates installed'))) loadUp(false); });
      } catch (e) { if (el.isConnected) $('#upBody').textContent = e.message; }
    };
    $('#upCheck').onclick = () => busy($('#upCheck'), () => loadUp(true));
    const loadSelf = async check => {
      try {
        const u = await api('self/update' + (check ? '?check=1' : ''));
        if (!el.isConnected) return;
        const notes = LANG === 'nl' && u.notesNL ? u.notesNL : u.notes;
        render($('#selfBody'), u.newer ? `<div class="alert good"><i data-i="sparkle"></i><div class="grow"><b>${BRAND} ${esc(u.latest)} ${t('is available')}</b><div class="small muted">${t('You have')} ${esc(u.current)}</div>${notes ? `<div class="small" style="margin-top:6px;white-space:pre-line">${esc(notes)}</div>` : ''}</div></div>
            <button class="btn primary" id="selfRun"><i data-i="download"></i>${t('Install')} ${esc(u.latest)}</button>
            <p class="muted small">${t('Your settings, shares and apps stay. The page reloads by itself.')}</p>`
          : `<div class="row"><i data-i="check" class="ok-t"></i><div>${t('You have the newest version')} <b>${esc(u.current)}</b>${u.error ? `<div class="dim small">${esc(tErr(u.error))}</div>` : ''}</div></div>`);
        const b = $('#selfRun');
        if (b) b.onclick = () => busy(b, async () => {
          const job = await api('self/update', {});
          const res = await Jobs.watch(job);
          if (res.status !== 'done') { toast(t('Update failed'), 'bad'); return; }
          App.authCard(`<h2>${t('Updating...')}</h2><p class="sub">${t('This page reconnects by itself.')}</p><div class="spinner"></div>`);
          const want = u.latest.replace(/^v/, '');
          const wait = setInterval(async () => { try { const h = await api('hello', undefined, { noAuth: true }); if (h.version === want) { clearInterval(wait); location.reload(); } } catch (e) { } }, 2000);
        });
      } catch (e) { if (el.isConnected) $('#selfBody').textContent = e.message; }
    };
    $('#selfCheck').onclick = () => busy($('#selfCheck'), () => loadSelf(true));
    loadSelf(false);
    loadUp(false);
    this.plan(); this.wol(); UPS.load($('#upsCard'));
    $('#pwReboot').onclick = async () => { if (await confirmBox({ title: t('Restart'), text: t('The NAS restarts. This takes about a minute.'), ok: t('Restart') })) { await api('system/power', { action: 'reboot' }); this.down(t('Restarting...')); } };
    $('#pwOff').onclick = async () => { if (await confirmBox({ title: t('Shut down'), text: t('The NAS turns off. Turn it on again with the power button.'), ok: t('Shut down'), danger: true })) { await api('system/power', { action: 'shutdown' }); this.down(t('The NAS is turned off.')); } };
  },
  // turn off at night and on again in the morning
  async plan() {
    const box = $('#ppCard'); if (!box) return;
    const r = await api('power/schedule');
    if (!box.isConnected) return; // you went to another page meanwhile
    const p = r.plan, days = [1, 2, 3, 4, 5, 6, 0];
    const names = { 0: t('Sun'), 1: t('Mon'), 2: t('Tue'), 3: t('Wed'), 4: t('Thu'), 5: t('Fri'), 6: t('Sat') };
    if (r.mode === 'container') { render(box, `<h3><i data-i="clock"></i>${t('Schedule')}</h3><p class="muted" style="margin:0">${t('This NAS runs in a container. Turning it on and off is done by the host (for example Proxmox).')}</p>`); return; }
    render(box, `<h3><i data-i="clock"></i>${t('Schedule')}</h3>
      <p class="muted" style="margin-top:0">${t('Turn the NAS off at night to save power, and on again in the morning.')}</p>
      ${sw('ppOn', t('Use the schedule'), '', p.on)}
      <div id="ppBox"><div class="grid g2">${field(t('Turn off at'), `<input type="time" id="ppOff" value="${esc(p.off)}">`, t('Waits until running tasks are done.'))}
        ${field(t('Turn on at'), `<input type="time" id="ppWake" value="${esc(p.wake || '')}" ${r.canWake ? '' : 'disabled'}>`, r.canWake ? t('Empty = stays off until you press the power button.') : (r.mode === 'vm' ? t('A VM is started by its host, not by itself.') : t('This computer cannot wake up by itself (no RTC wake support).')))}</div>
        <div class="chips" id="ppDays">${days.map(d => `<button class="chip ${p.days.includes(d) ? 'on' : ''}" data-d="${d}">${names[d]}</button>`).join('')}</div>
        ${r.canWake ? `<p class="muted small">${t('Waking up uses the clock of the motherboard. On some computers this has to be allowed in the BIOS (often called RTC wake or Resume by alarm).')}</p>` : ''}
      </div>
      <button class="btn primary mt" id="ppSave">${t('Save')}</button>`);
    const upd = () => { $('#ppBox').style.opacity = $('#ppOn').checked ? 1 : .45; };
    $('#ppOn').onchange = upd; upd();
    $$('#ppDays [data-d]').forEach(b => b.onclick = () => b.classList.toggle('on'));
    $('#ppSave').onclick = () => busy($('#ppSave'), async () => {
      await api('power/schedule', { on: $('#ppOn').checked, off: $('#ppOff').value, wake: r.canWake ? $('#ppWake').value : '', days: $$('#ppDays .on').map(b => +b.dataset.d) });
      toast(t('Saved'));
    });
  },
  // Wake-on-LAN: turn on other computers through the network
  async wol() {
    const box = $('#wolCard'); if (!box) return;
    const r = await api('wol');
    if (!box.isConnected) return;
    render(box, `<h3><i data-i="power"></i>${t('Wake other computers')}</h3>
      <p class="muted" style="margin-top:0">${t('Turn on a computer in your network from here (Wake-on-LAN). It must be allowed in that computer\'s BIOS and network settings.')}</p>
      ${r.devices.length ? r.devices.map(d => `<div class="list-item"><div class="ic"><i data-i="monitor"></i></div><div class="main"><b>${esc(d.name)}</b><small class="mono">${esc(d.mac)}</small></div>
        <button class="btn sm primary" data-wake="${esc(d.mac)}"><i data-i="power"></i>${t('Turn on')}</button><button class="icon-btn" data-del="${esc(d.mac)}" title="${t('Delete')}"><i data-i="trash"></i></button></div>`).join('') : `<div class="muted small">${t('No computers yet.')}</div>`}
      <button class="btn mt" id="wolAdd"><i data-i="plus"></i>${t('Add computer')}</button>`);
    $$('[data-wake]', box).forEach(b => b.onclick = () => busy(b, async () => { await api('wol', { action: 'wake', mac: b.dataset.wake }); toast(t('Wake signal sent')); }));
    $$('[data-del]', box).forEach(b => b.onclick = () => busy(b, async () => { await api('wol', { action: 'delete', mac: b.dataset.del }); this.wol(); }));
    $('#wolAdd').onclick = () => {
      const m = modal({ title: t('Add computer'), icon: 'monitor',
        body: `${field(t('Name'), '<input type="text" id="wName" placeholder="Gaming pc">')}${field(t('MAC address'), '<input type="text" id="wMac" placeholder="aa:bb:cc:dd:ee:ff" autocapitalize="off">', t('On Windows: run ipconfig /all and look for Physical Address.'))}
          ${r.seen.length ? `<p class="muted small" style="margin-bottom:6px">${t('Or pick one the NAS sees in the network:')}</p><div class="stack" style="gap:4px;max-height:220px;overflow:auto">${r.seen.map(s => `<button class="btn sm ghost" style="justify-content:flex-start" data-pick="${esc(s.mac)}" data-n="${esc(s.name || s.ip)}"><span class="mono">${esc(s.ip)}</span> <span class="dim">${esc(s.name || '')} ${esc(s.mac)}</span></button>`).join('')}</div>` : ''}`,
        foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="wOk">${t('Add')}</button>` });
      m.$$('[data-pick]').forEach(b => b.onclick = () => { m.$('#wMac').value = b.dataset.pick; if (!m.$('#wName').value) m.$('#wName').value = b.dataset.n.split('.')[0]; });
      m.$('#wOk').onclick = () => busy(m.$('#wOk'), async () => { await api('wol', { action: 'add', name: m.$('#wName').value, mac: m.$('#wMac').value }); m.close(); this.wol(); });
    };
  },
  down(msg) {
    App.authCard(`<h2>${msg}</h2><p class="sub">${t('This page reconnects by itself.')}</p><div class="spinner"></div>`);
    let sawDown = false;
    const wait = setInterval(async () => {
      try { await api('hello', undefined, { noAuth: true }); if (sawDown) { clearInterval(wait); location.reload(); } }
      catch (e) { sawDown = true; }
    }, 3000);
  }
};

Pages.logs = {
  async show(el) {
    render(el, `<div class="card" style="margin-bottom:16px"><h3><i data-i="clock"></i>${t('Activity')}<small>${t('who changed what')}</small></h3><div id="actBody"><div class="spinner sm"></div></div></div>
    <div class="card"><h3><i data-i="activity"></i>${t('Services')}</h3><div id="svBody"><div class="spinner sm"></div></div></div>
    <div class="card mt"><h3><i data-i="logs"></i>${t('Logs')}<span class="right"><select id="lgUnit" style="height:32px;width:auto"><option value="">${t('Warnings and errors')}</option><option value="nasos">${BRAND}</option><option value="smbd">SMB</option><option value="nfs-server">NFS</option><option value="docker">Docker</option><option value="zfs-zed">ZFS</option><option value="smartmontools">${t('Disk health')}</option></select></span></h3><pre class="log" id="lgBody" style="max-height:420px"></pre></div>`);
    ActivityLog.load($('#actBody'));
    const loadSv = async () => {
      const sv = await api('services');
      if (!el.isConnected) return;
      render($('#svBody'), sv.map(s => `<div class="list-item"><span class="dot ${s.active ? 'good' : ''}"></span><div class="main"><b>${esc(t(s.name))}</b><small class="mono">${esc(s.unit)}</small></div>
        <span class="pill ${s.active ? 'good' : ''}">${s.active ? t('Running') : t('Stopped')}</span>
        <button class="btn sm" data-sv="${s.id}" data-a="${s.active ? 'stop' : 'start'}">${s.active ? t('Stop') : t('Start')}</button>
        <button class="icon-btn" data-sv="${s.id}" data-a="restart" title="${t('Restart')}"><i data-i="restart"></i></button></div>`).join(''));
      $$('[data-sv]').forEach(b => b.onclick = () => busy(b, async () => {
        if (b.dataset.sv === 'ssh' && b.dataset.a === 'stop' && !(await confirmBox({ title: t('Stop SSH'), text: t('You can then only reach the system through this page or a screen.'), ok: t('Stop') }))) return;
        await api('services', { id: b.dataset.sv, action: b.dataset.a }); await loadSv();
      }));
    };
    loadSv().catch(e => { const b = $('#svBody', el); if (b) b.textContent = e.message; });
    const loadLog = async () => { const l = await api('logs?unit=' + encodeURIComponent($('#lgUnit').value)); if (!el.isConnected) return; const p = $('#lgBody'); p.textContent = l.join('\n') || t('(empty)'); p.scrollTop = p.scrollHeight; };
    $('#lgUnit').onchange = loadLog; loadLog().catch(() => { });
  }
};

// ---------- settings backup: a copy of all settings ----------
Pages.system.backup = async function () {
  const box = $('#syBackup');
  if (!box) return;
  let r;
  try { r = await api('settings/backups'); } catch (e) { box.textContent = e.message; return; }
  if (!box.isConnected) return;
  const last = r.copies[0];
  render(box, `<p class="muted" style="margin-top:0">${t('Every night Orbit keeps a copy of all settings on your pool: shares, people, apps, VMs and more. After a new install Orbit finds it and puts everything back. Your files are not in it, they stay on the pool.')}</p>
    <div class="row wrap" style="margin-bottom:10px">${last ? `<span class="pill good"><span class="dot good"></span>${t('Last copy')}: ${fmtDate(last.created)}</span>` : `<span class="pill warn"><span class="dot warn"></span>${t('No copy yet, the first one is made in a few minutes')}</span>`}</div>
    <div class="row wrap"><button class="btn" id="bkDown"><i data-i="download"></i>${t('Download a copy')}</button><button class="btn" id="bkRest"><i data-i="undo"></i>${t('Put settings back')}</button></div>`);
  $('#bkDown').onclick = () => {
    const m = modal({ title: t('Download a copy'), icon: 'download',
      body: `<p class="muted" style="margin-top:0">${t('The file holds the passwords of your people, so it is locked. Choose a password, you need it to put the settings back.')}</p>
        ${field(t('Password'), '<input type="password" id="bkPw" autocomplete="new-password">', t('At least 8 characters.'))}${field(t('Password again'), '<input type="password" id="bkPw2" autocomplete="new-password">')}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="bkOk">${t('Download')}</button>` });
    m.$('#bkOk').onclick = () => busy(m.$('#bkOk'), async () => {
      if (m.$('#bkPw').value !== m.$('#bkPw2').value) throw new Error(t('The passwords are not the same'));
      const res = await fetch('/api/settings/backups/download', { method: 'POST', headers: { 'X-Nas': '1', 'Content-Type': 'application/json' }, body: JSON.stringify({ password: m.$('#bkPw').value }) });
      if (!res.ok) { let e = res.statusText; try { e = (await res.json()).error; } catch (x) { } throw new Error(tErr(e)); }
      const blob = await res.blob(), a = document.createElement('a');
      a.href = URL.createObjectURL(blob); a.download = (res.headers.get('Content-Disposition') || '').split('filename="')[1]?.replace('"', '') || 'orbit-settings.orbit';
      document.body.appendChild(a); a.click(); a.remove(); setTimeout(() => URL.revokeObjectURL(a.href), 5000);
      m.close(); toast(t('Downloaded'));
    });
  };
  $('#bkRest').onclick = () => restoreSettings(r.copies, false);
};

// choose a copy (from the pools or a file) and put it back; also used by the first setup
function restoreSettings(copies, setup) {
  const m = modal({ title: t('Put settings back'), icon: 'undo', size: 'lg',
    body: `${copies.length ? `<div class="sub-h">${t('Copies on your disks')}</div><div class="people">${copies.map((c, i) => `<label class="row" style="cursor:pointer"><input type="radio" name="bkC" value="${i}" ${i ? '' : 'checked'}><b>${esc(c.hostname)}</b><span class="muted small">${fmtDate(c.created)} · ${esc(c.pool)} · Orbit ${esc(c.version)}</span></label>`).join('')}
        <label class="row" style="cursor:pointer"><input type="radio" name="bkC" value="file"><b>${t('A downloaded file')}</b></label></div>`
      : `<p class="muted" style="margin-top:0">${t('No copies were found on the disks. Choose a downloaded file.')}</p><input type="radio" name="bkC" value="file" checked hidden>`}
      <div id="bkFile" class="mt" ${copies.length ? 'hidden' : ''}>${field(t('Settings file'), '<input type="file" id="bkF" accept=".orbit">')}${field(t('Password of the file'), '<input type="password" id="bkFp" autocomplete="off">')}</div>
      <div class="alert warn mt"><i data-i="alert"></i><div>${t('Shares, people, apps, VMs and the admin account become as they were in the copy. Afterwards you log in with the name and password of that time.')}</div></div>`,
    foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="bkGo">${t('Put back')}</button>` });
  const pick = () => (m.$('input[name=bkC]:checked') || {}).value;
  m.$$('input[name=bkC]').forEach(x => x.onchange = () => { m.$('#bkFile').hidden = pick() !== 'file'; });
  m.$('#bkGo').onclick = () => busy(m.$('#bkGo'), async () => {
    let job;
    if (pick() === 'file') {
      const f = m.$('#bkF').files[0];
      if (!f) throw new Error(t('Choose a settings file'));
      const fd = new FormData(); fd.append('file', f); fd.append('password', m.$('#bkFp').value);
      const res = await fetch('/api/settings/restore', { method: 'POST', headers: { 'X-Nas': '1' }, body: fd });
      const d = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(tErr(d.error || res.statusText));
      job = d;
    } else job = await api('settings/restore', { file: copies[+pick()].file }, { noAuth: setup });
    m.close();
    if (setup) { App.restoreWait(); return; }
    if (await runJob(Promise.resolve(job), t('Settings are back'))) { toast(t('Log in again')); setTimeout(() => location.reload(), 2500); }
  });
}
