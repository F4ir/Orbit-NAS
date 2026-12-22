// Sharing: shared folders, people and share links together on one page.
const ACCESS = [['none', 'None'], ['read', 'Read'], ['write', 'Change']];
const accessSeg = (key, val) => `<div class="seg sm" data-acc="${esc(key)}" data-val="${val}">${ACCESS.map(([v, l]) => `<button type="button" data-v="${v}" class="${v === val ? 'on' : ''}">${t(l)}</button>`).join('')}</div>`;
const accessOf = (s, u) => s.writeUsers.includes(u) ? 'write' : s.readUsers.includes(u) ? 'read' : 'none';
function wireSegs(root) {
  $$('.seg[data-acc]', root).forEach(g => $$('button', g).forEach(b => b.onclick = () => { g.dataset.val = b.dataset.v; $$('button', g).forEach(x => x.classList.toggle('on', x === b)); }));
}

Pages.shares = {
  async show(el) {
    App.actions(`<button class="btn" id="aSet"><i data-i="settings"></i>${t('Settings')}</button><button class="btn primary" id="aShare"><i data-i="plus"></i>${t('New shared folder')}</button>`);
    const [r, users, links, o] = await Promise.all([api('shares'), api('users'), App.hello.viewer ? [] : api('files/links').catch(() => []), Pages.files.online()]);
    const quota = FEAT.zfs ? (await api('quota').catch(() => ({}))).users || {} : {};
    this.data = r; this.users = users.filter(u => !u.admin);
    const F = Pages.files, s = r.settings, me = App.hello.ownerName, admin = users.find(u => u.admin && u.name === me);
    $('#aShare').onclick = () => this.edit(null);
    $('#aSet').onclick = () => this.settings();
    const off = [];
    if (!s.smbEnabled && r.shares.some(x => x.smb)) off.push('SMB');
    if (!s.nfsEnabled && FEAT.nfs && r.shares.some(x => x.nfs)) off.push('NFS');
    const who = x => {
      if (x.smb && x.guest && x.guestWrite) return t('Everyone can read and change');
      const p = [...x.writeUsers, ...x.readUsers.map(u => `${u} (${t('read')})`)];
      if (x.smb && x.guest) return t('Everyone can read') + (x.writeUsers.length ? ', ' + t('change:') + ' ' + x.writeUsers.join(', ') : '');
      if (!x.smb) return t('Linux computers in the network (NFS)');
      return p.length ? p.join(', ') : t('Only the admin');
    };
    const canOpen = u => r.shares.filter(x => x.smb && (x.guest || accessOf(x, u) !== 'none')).map(x => x.name);
    render(el, `${off.length ? `<div class="alert warn"><i data-i="alert"></i><div class="grow">${off.join(' + ')} ${t('is turned off. Shares of this type are not reachable.')}</div><button class="btn sm" id="sOn">${t('Turn on')}</button></div>` : ''}
      <div class="card tight" id="sec-shares"><div class="card-h"><h3><i data-i="share"></i>${t('Shared folders')}</h3></div>
        ${r.shares.map((x, i) => `<div class="list-item click" data-e="${i}"><div class="ic"><i data-i="folder"></i></div>
          <div class="main"><b>${esc(x.name)}${x.nfs ? ' <span class="pill">NFS</span>' : ''}${x.timeMachine ? ' <span class="pill">Time Machine</span>' : ''}${x.hidden ? ` <span class="pill">${t('Hidden')}</span>` : ''}${!x.exists ? ` <span class="pill bad">${t('Folder missing')}</span>` : ''}</b>
            <small>${esc(who(x))}</small><small class="dim">${esc(x.path.replace(/^\/mnt\//, ''))}${x.used ? ' · ' + fmtBytes(x.used) : ''}</small></div>
          ${x.exists && !x.rights ? `<button class="btn sm warn" data-r="${i}"><i data-i="alert"></i>${t('Fix rights')}</button>` : ''}
          <button class="btn sm" data-c="${i}"><i data-i="monitor"></i><span class="hide-s">${t('Connect')}</span></button><button class="icon-btn" data-m="${i}" title="${t('More')}"><i data-i="more"></i></button></div>`).join('')
        || emptyState('share', t('No shared folders yet'), t('A shared folder shows up on your Windows, Mac or Linux computer, like a USB stick in the network.'), `<button class="btn primary" id="eShare"><i data-i="plus"></i>${t('New shared folder')}</button>`)}
      </div>
      <div class="grid g2 mt">
        <div class="card tight" id="sec-users"><div class="card-h"><h3><i data-i="users"></i>${t('People')}</h3><button class="btn sm" id="aUser"><i data-i="plus"></i>${t('Add')}</button></div>
          <div class="list-item"><div class="ic"><i data-i="shield"></i></div><div class="main"><b>${esc(me)} <span class="pill acc">${t('Admin')}</span></b><small>${admin ? t('All shared folders, with the password of this page') : t('Cannot open shared folders yet')}</small></div>
            ${admin ? `<button class="icon-btn" id="adM" title="${t('More')}"><i data-i="more"></i></button>` : `<button class="btn sm" id="adOn">${t('Turn on')}</button>`}</div>
          ${this.users.map((u, i) => `<div class="list-item click" data-ue="${i}"><div class="ic"><i data-i="user"></i></div>
            <div class="main"><b>${esc(u.fullName || u.name)}</b><small>${esc(u.fullName ? u.name + ' · ' : '')}${esc(canOpen(u.name).join(', ') || t('no shared folders'))}</small>${(quota[u.name] || {}).limit ? `<small>${tf('Uses {x} of {y}', fmtBytes(quota[u.name].used), fmtBytes(quota[u.name].limit))}</small>` : ''}</div>
            ${u.smb ? '' : `<span class="pill warn">${t('No password')}</span>`}<button class="icon-btn" data-um="${i}" title="${t('More')}"><i data-i="more"></i></button></div>`).join('')}
          ${this.users.length ? '' : `<p class="muted small" style="margin:12px 4px 4px">${t('Add a person for everyone who should open the folders with their own name and password.')}</p>`}
        </div>
        <div class="card tight" id="sec-links"><div class="card-h"><h3><i data-i="external"></i>${t('Share links')}</h3><button class="btn sm" id="lkNet"><i data-i="globe"></i>${t('Internet')}${o.status === 'online' ? ' <span class="dot good"></span>' : ''}</button></div>
          ${links.map((l, i) => `<div class="list-item"><div class="ic"><i data-i="${l.path.endsWith('/') ? 'folder' : 'logs'}"></i></div><div class="main"><b>${esc(l.path.split('/').filter(Boolean).pop())}</b><small>${l.expires ? t('Valid until') + ' ' + fmtDate(l.expires) : t('Always valid')} · ${t(o.status === 'online' ? 'works everywhere' : 'only in your own network')}</small></div>
            <button class="icon-btn" data-lc="${i}" title="${t('Copy')}"><i data-i="copy"></i></button><button class="icon-btn" data-lx="${i}" title="${t('Delete')}"><i data-i="trash"></i></button></div>`).join('')
          || `<p class="muted small" style="margin:12px 4px 4px">${t('Send a file to someone without an account. Make a link in Files, in the menu of a file or folder.')} <a href="#files">${t('Open Files')}</a></p>`}
        </div>
      </div>`);
    if (FEAT.disks) { const ib = document.createElement('div'); ib.className = 'card tight mt'; ib.id = 'sec-iscsi'; el.appendChild(ib); ISCSI.load(ib); }
    const stop = (b, f) => b.onclick = e => { e.stopPropagation(); f(e); };
    $$('[data-e]', el).forEach(b => b.onclick = () => this.edit(r.shares[b.dataset.e]));
    $$('[data-c]', el).forEach(b => stop(b, () => this.connect(r.shares[b.dataset.c])));
    $$('[data-r]', el).forEach(b => stop(b, () => this.rights(r.shares[b.dataset.r])));
    $$('[data-m]', el).forEach(b => stop(b, () => {
      const x = r.shares[b.dataset.m];
      popMenu(b, [{ icon: 'edit', label: t('Edit'), run: () => this.edit(x) },
        { icon: 'folder', label: t('Open in Files'), run: () => { Pages.files.path = x.path; location.hash = 'files/' + encodeURIComponent(x.path); } },
        { icon: 'key', label: t('Fix rights'), run: () => this.rights(x) }, '-',
        { icon: 'trash', label: t('Stop sharing'), danger: true, run: () => this.remove(x) }]);
    }));
    const U = People;
    $('#aUser').onclick = () => U.edit(null, r.shares);
    $$('[data-ue]', el).forEach(b => b.onclick = () => U.edit(this.users[b.dataset.ue], r.shares));
    $$('[data-um]', el).forEach(b => stop(b, () => {
      const u = this.users[b.dataset.um];
      popMenu(b, [{ icon: 'edit', label: t('Edit'), run: () => U.edit(u, r.shares) }, { icon: 'trash', label: t('Delete'), danger: true, run: () => U.remove(u) }]);
    }));
    const on = $('#adOn'); if (on) on.onclick = () => this.adminOn();
    const am = $('#adM'); if (am) am.onclick = () => popMenu(am, [{ icon: 'key', label: t('Change password'), run: () => changeAdminPassword() },
      { icon: 'x', label: t('Turn off shared folders for the admin'), danger: true, run: async () => { try { await api('account/smb', { on: false }); toast(t('Saved')); App.reload(); } catch (e) { toast(e.message, 'bad'); } } }]);
    $('#lkNet').onclick = () => F.netSettings(() => { if (App.page === 'shares') App.reload(); });
    $$('[data-lc]', el).forEach(b => b.onclick = () => copyText(F.linkFor(o, links[b.dataset.lc].token)));
    $$('[data-lx]', el).forEach(b => b.onclick = () => busy(b, async () => { await api('files/links/delete', { token: links[b.dataset.lx].token }); toast(t('Deleted')); App.reload(); }));
    const e = $('#eShare'); if (e) e.onclick = () => this.edit(null);
    const so = $('#sOn'); if (so) so.onclick = () => busy(so, async () => { await api('shares/settings', { ...s, smbEnabled: s.smbEnabled || off.includes('SMB'), nfsEnabled: s.nfsEnabled || off.includes('NFS') }); App.reload(); });
  },

  adminOn() {
    const m = modal({ title: t('Shared folders for the admin'), icon: 'shield',
      body: `<p class="muted" style="margin-top:0">${t('You can then open all shared folders on your computer with your admin name and password. Two-step login codes are not asked there.')}</p>${field(t('Your password'), '<input type="password" id="adPw" autocomplete="current-password">')}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="adOk">${t('Turn on')}</button>` });
    const go = () => busy(m.$('#adOk'), async () => { await api('account/smb', { on: true, password: m.$('#adPw').value }); m.close(); toast(t('Saved')); App.reload(); });
    m.$('#adOk').onclick = go; m.$('#adPw').onkeydown = e => { if (e.key === 'Enter') go(); };
  },

  async rights(x) {
    if (!(await confirmBox({ title: t('Fix rights'), text: t('Orbit makes sure that the people you chose can really read and change everything in {name}. Files stay as they are. App data and private files are left alone.').replace('{name}', () => '<b>' + esc(x.name) + '</b>'), ok: t('Fix rights') }))) return;
    await runJob(api('shares/rights', { name: x.name }), t('Done')); App.reload();
  },

  async remove(x) {
    if (!(await confirmBox({ title: t('Stop sharing'), text: t('The share {name} is removed. The files in the folder stay where they are.').replace('{name}', () => '<b>' + esc(x.name) + '</b>'), ok: t('Stop sharing'), danger: true }))) return;
    try { await api('shares/delete', { name: x.name }); toast(t('Share removed')); App.reload(); } catch (e) { toast(e.message, 'bad'); }
  },

  connect(x) {
    const ip = (this.data.ips || [])[0] || this.data.hostname, enc = encodeURIComponent(x.name);
    const row = (ic, name, addr, how) => `<div class="conn"><div class="row"><i data-i="${ic}"></i><b>${name}</b></div><div class="copy mono">${esc(addr)}</div><small class="muted">${how}</small></div>`;
    modal({ title: t('Connect to {name}').replace('{name}', () => x.name), icon: 'monitor', body: `<div class="stack">
      ${x.smb ? row('windows', 'Windows', `\\\\${ip}\\${x.name}`, t('Open File Explorer, paste this in the address bar and press Enter.')) + row('apple', 'macOS', `smb://${ip}/${enc}`, t('In Finder: Go, Connect to Server.')) + row('linux', 'Linux', `smb://${ip}/${enc}`, t('Paste this in the address bar of your file manager.')) : ''}
      ${x.nfs ? row('linux', 'Linux (NFS)', `${ip}:${x.path}`, t('For servers and media players. NFS asks no password.')) : ''}</div>
      ${x.smb && !(x.guest && x.guestWrite) ? `<p class="muted small" style="margin-bottom:0">${t('Log in with the name and password of a person in Orbit, or of the admin.')} ${t('Windows can use only one name at a time for a NAS. To use another name, first disconnect the old one: open Command Prompt and run')} <span class="copy mono" data-copy="net use &quot;\\\\${esc(ip)}\\${esc(x.name)}&quot; /delete">net use "\\\\${esc(ip)}\\${esc(x.name)}" /delete</span></p>` : ''}`,
      foot: `<button class="btn primary" data-close>${t('Close')}</button>` });
  },

  async edit(x, path) {
    if (!this.users) try { this.users = (await api('users')).filter(u => !u.admin); } catch (e) { this.users = []; }
    const isNew = !x;
    x = x || { name: path ? path.split('/').pop() : '', path: path || '', smb: true, nfs: false, guest: false, guestWrite: false, readUsers: [], writeUsers: this.users.map(u => u.name), recycleBin: true, timeMachine: false, hidden: false, nfsNetwork: '*', nfsReadOnly: false, comment: '' };
    const mode0 = x.guest ? (x.guestWrite ? 'all' : 'read') : 'people';
    const m = modal({
      title: isNew ? t('New shared folder') : t('Edit shared folder'), icon: 'share', size: 'lg',
      body: `<div class="grid g2">${field(t('Name'), `<input type="text" id="shName" value="${esc(x.name)}">`)}
        ${field(t('Folder'), `<div class="input-row"><input type="text" id="shPath" value="${esc(x.path)}" placeholder="/mnt/data/files"><button class="btn" id="shPick"><i data-i="folder"></i></button></div>`)}</div>
        <div id="shAcc"><div class="sub-h">${t('Who may open it')}</div>
          <select id="shMode"><option value="people">${t('Only people I choose')}</option><option value="read">${t('Everyone in the network may look, chosen people may change')}</option><option value="all">${t('Everyone in the network may look and change, no password')}</option></select>
          <div id="shPeople"></div></div>
        <details class="more"><summary>${t('More options')}</summary>
          ${sw('shBin', t('Recycle bin'), t('Files deleted from your computer go to the Recycle bin page first, so you can put them back.'), x.recycleBin)}
          ${sw('shTm', t('Time Machine'), t('Mac computers can back up to this share.'), x.timeMachine)}
          ${sw('shHid', t('Hidden'), t('Not shown in the network list, open it by name.'), x.hidden)}
          ${sw('shSmb', 'SMB', t('For Windows, macOS and Linux. Use this in most cases.'), x.smb)}
          ${FEAT.nfs ? sw('shNfs', 'NFS', t('For Linux servers and media players. No password: every computer in the allowed network can open it.'), x.nfs) : `<input type="checkbox" id="shNfs" hidden ${x.nfs ? 'checked' : ''}>`}
          <div id="shNfsBox" class="grid g2" style="padding-left:50px">
            ${field(t('Allowed network'), `<input type="text" id="shNet" value="${esc(x.nfsNetwork || '*')}">`, t('* = everyone, or for example 192.168.1.0/24'))}
            <div>${sw('shNfsRo', t('Read only'), '', x.nfsReadOnly)}</div>
          </div>
          ${field(t('Description'), `<input type="text" id="shCom" value="${esc(x.comment || '')}">`)}
        </details>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="shOk">${isNew ? t('Share folder') : t('Save')}</button>`
    });
    const acc = {}; this.users.forEach(u => acc[u.name] = accessOf(x, u.name));
    const keep = () => m.$$('.seg[data-acc]').forEach(g => acc[g.dataset.acc] = g.dataset.val);
    m.$('#shMode').value = mode0;
    const people = () => {
      const md = m.$('#shMode').value;
      render(m.$('#shPeople'), md === 'all' ? '' : `<div class="people">${this.users.map(u => `<div class="row"><i data-i="user"></i><b>${esc(u.fullName || u.name)}</b><span class="spacer"></span>${accessSeg(u.name, acc[u.name] || 'none')}</div>`).join('')}
        <div class="row"><i data-i="shield"></i><span class="muted">${esc(App.hello.user)} (${t('Admin')})</span><span class="spacer"></span><span class="muted small">${t('Always')}</span></div>
        <button class="btn sm ghost" id="shAddUser"><i data-i="plus"></i>${t('Add a person')}</button></div>`);
      wireSegs(m.el);
      const au = m.$('#shAddUser');
      if (au) au.onclick = () => { keep(); People.edit(null, null, async name => { const us = (await api('users')).filter(u => !u.admin); keep(); this.users = us; acc[name] = 'write'; people(); }); };
    };
    m.$('#shMode').onchange = () => { keep(); people(); }; people();
    const upd = () => { m.$('#shNfsBox').hidden = !m.$('#shNfs').checked || !FEAT.nfs; m.$('#shAcc').hidden = !m.$('#shSmb').checked; };
    ['#shNfs', '#shSmb'].forEach(s => m.$(s).onchange = upd); upd();
    let autoName = isNew && !x.name, autoPath = isNew && !x.path, base = '';
    // a new share gets a folder with its own name on the biggest storage, unless you pick one
    if (autoPath) (FEAT.disks ? api('pools').then(r => { const p = (r.pools || []).slice().sort((a, b) => b.avail - a.avail)[0]; if (p) base = p.mount || '/mnt/' + p.name; })
      : api('volumes').then(r => { const v = (r.volumes || []).find(x => !x.root && x.writable); if (v) base = v.path; })).then(() => { if (base) { m.$('#shPath').placeholder = base + '/' + t('name'); if (autoPath) m.$('#shName').oninput(); } }).catch(() => { });
    m.$('#shName').oninput = () => { const n = m.$('#shName').value.trim().replace(/[\\/:*?"<>|]/g, ''); autoName = !n && isNew; if (autoPath && base) m.$('#shPath').value = n ? base + '/' + n : ''; };
    m.$('#shPath').oninput = () => autoPath = false;
    m.$('#shPick').onclick = () => pickFolder(m.$('#shPath').value || base, p => { autoPath = false; m.$('#shPath').value = p; if (autoName || !m.$('#shName').value) m.$('#shName').value = p.split('/').pop(); });
    m.$('#shOk').onclick = () => busy(m.$('#shOk'), async () => {
      keep();
      const md = m.$('#shMode').value, names = v => this.users.map(u => u.name).filter(u => acc[u] === v);
      const r = await api('shares', {
        old: isNew ? '' : x.name, name: m.$('#shName').value.trim(), path: m.$('#shPath').value.trim(), comment: m.$('#shCom').value,
        smb: m.$('#shSmb').checked, nfs: m.$('#shNfs').checked, guest: md !== 'people', guestWrite: md === 'all',
        writeUsers: names('write'), readUsers: names('read'), recycleBin: m.$('#shBin').checked, timeMachine: m.$('#shTm').checked, hidden: m.$('#shHid').checked,
        nfsNetwork: m.$('#shNet').value.trim(), nfsReadOnly: m.$('#shNfsRo').checked
      });
      m.close(); toast(isNew ? t('Folder is shared') : t('Saved'));
      if (r && r.job) runJob(Promise.resolve(r.job), t('Done'));
      if (App.page === 'shares') App.reload(); else location.hash = 'shares';
    });
  },

  settings() {
    const s = this.data.settings;
    const m = modal({
      title: t('Sharing settings'), icon: 'settings',
      body: `${sw('ssSmb', 'SMB', t('Windows, macOS and Linux file sharing'), s.smbEnabled)}
        ${FEAT.nfs ? sw('ssNfs', 'NFS', t('Linux and macOS file sharing'), s.nfsEnabled) : `<input type="checkbox" id="ssNfs" hidden ${s.nfsEnabled ? 'checked' : ''}>`}
        ${sw('ssDisc', t('Show in the network'), t('Your NAS shows up in Windows Explorer and the macOS Finder by itself.'), s.discovery)}
        <hr class="sep">${field(t('Workgroup'), `<input type="text" id="ssWg" value="${esc(s.workgroup)}">`, t('Leave on WORKGROUP unless you know you need something else.'))}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="ssOk">${t('Save')}</button>`
    });
    m.$('#ssOk').onclick = () => busy(m.$('#ssOk'), async () => {
      await api('shares/settings', { workgroup: m.$('#ssWg').value.trim(), smbEnabled: m.$('#ssSmb').checked, nfsEnabled: m.$('#ssNfs').checked, discovery: m.$('#ssDisc').checked });
      m.close(); toast(t('Saved')); App.reload();
    });
  }
};

// ---------- iSCSI: a disk over the network ----------
const ISCSI = {
  async load(box) {
    let r;
    try { r = await api('iscsi'); } catch (e) { box.remove(); return; }
    if (!r.available || !box.isConnected) { box.remove(); return; }
    this.data = r;
    const head = `<div class="card-h"><h3><i data-i="disk"></i>${t('Disks over the network (iSCSI)')}</h3>${r.installed ? `<button class="btn sm" id="isNew"><i data-i="plus"></i>${t('New disk')}</button>` : ''}</div>`;
    if (!r.installed) {
      render(box, head + `<div class="list-item"><div class="ic"><i data-i="disk"></i></div><div class="main"><b>${t('A disk for one computer')}</b><small>${t('Windows sees it as its own disk, for example for games or programs that do not work on a shared folder.')}</small></div><button class="btn sm" id="isOn"><i data-i="power"></i>${t('Turn on')}</button></div>`);
      $('#isOn', box).onclick = () => busy($('#isOn', box), async () => { if (await runJob(api('iscsi/enable', {}), t('iSCSI is on'))) App.reload(); });
      return;
    }
    render(box, head + (r.disks.map((d, i) => `<div class="list-item click" data-ie="${i}"><div class="ic"><i data-i="disk"></i></div>
        <div class="main"><b>${esc(d.name)} <span class="dim small">${d.sizeGB} GB</span>${d.password ? ` <span class="pill">${t('Password')}</span>` : ''}</b>
          <small>${d.sessions.length ? `<span class="ok-t">${t('In use by')} ${esc(d.sessions.map(x => x.split(':').pop()).join(', '))}</span>` : t('Not connected')}${d.comment ? ' · ' + esc(d.comment) : ''}</small>
          <small class="dim">${esc(d.pool)} · ${fmtBytes(d.used)} ${t('used')}${d.shared ? '' : ` · <span class="bad-t">${t('not shared, is the pool connected?')}</span>`}</small></div>
        <button class="btn sm" data-ic="${i}"><i data-i="monitor"></i><span class="hide-s">${t('Connect')}</span></button><button class="icon-btn" data-im="${i}" title="${t('More')}"><i data-i="more"></i></button></div>`).join('')
      || `<p class="muted small" style="margin:12px 4px 4px">${t('Windows sees it as its own disk, for example for games or programs that do not work on a shared folder.')}</p>`));
    $('#isNew', box).onclick = () => this.edit(null);
    const stop = (b, f) => b.onclick = e => { e.stopPropagation(); f(); };
    $$('[data-ie]', box).forEach(b => b.onclick = () => this.edit(r.disks[b.dataset.ie]));
    $$('[data-ic]', box).forEach(b => stop(b, () => this.connect(r.disks[b.dataset.ic])));
    $$('[data-im]', box).forEach(b => stop(b, () => { const d = r.disks[b.dataset.im]; popMenu(b, [{ icon: 'edit', label: t('Edit'), run: () => this.edit(d) }, '-', { icon: 'trash', label: t('Delete'), danger: true, run: () => this.remove(d) }]); }));
  },
  async edit(d) {
    const isNew = !d;
    let pools = [];
    if (isNew) { try { pools = (await api('pools')).pools; } catch (e) { } if (!pools.length) { toast(t('Make a pool first'), 'bad'); return; } }
    const m = modal({
      title: isNew ? t('New disk over the network') : t('Edit') + ' ' + d.name, icon: 'disk',
      body: `<div class="grid g2">${field(t('Name'), `<input type="text" id="isName" value="${esc(d ? d.name : '')}" ${isNew ? '' : 'readonly'} autocapitalize="off" placeholder="games">`, isNew ? t('Lowercase letters, numbers and -') : '')}
          ${field(t('Size (GB)'), `<input type="number" id="isSize" min="${d ? d.sizeGB : 1}" value="${d ? d.sizeGB : 100}">`, isNew ? '' : t('Can only get bigger.'))}</div>
        ${isNew ? field(t('Pool'), `<select id="isPool">${pools.map(p => `<option value="${esc(p.name)}">${esc(p.name)} · ${fmtBytes(p.avail)} ${t('free')}</option>`).join('')}</select>`) : ''}
        ${isNew ? sw('isThin', t('Use space only when needed'), t('Off: the whole size is kept free on the pool right away, so it can never be full.'), false) : ''}
        ${sw('isPw', t('Password'), t('Only computers with this password can connect.'), d ? d.password : false)}
        <div id="isPwBox" class="grid g2">${field(t('User name'), `<input type="text" id="isUser" value="${esc(d && d.user ? d.user : 'orbit')}" autocapitalize="off">`)}
          ${field(t('Password'), `<input type="password" id="isSecret" autocomplete="new-password" placeholder="${d && d.password ? t('leave empty to keep') : ''}">`, t('12 to 16 characters, Windows asks this.'))}</div>
        ${field(t('Description'), `<input type="text" id="isCom" value="${esc(d ? d.comment || '' : '')}">`, t('Optional'))}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="isOk">${isNew ? t('Make disk') : t('Save')}</button>`
    });
    const upd = () => { m.$('#isPwBox').hidden = !m.$('#isPw').checked; };
    m.$('#isPw').onchange = upd; upd();
    m.$('#isOk').onclick = () => busy(m.$('#isOk'), async () => {
      await api('iscsi', { name: m.$('#isName').value.trim(), new: isNew, pool: isNew ? m.$('#isPool').value : '', sizeGB: +m.$('#isSize').value, thin: isNew ? m.$('#isThin').checked : false,
        user: m.$('#isPw').checked ? m.$('#isUser').value.trim() : '', password: m.$('#isSecret').value, comment: m.$('#isCom').value });
      m.close(); toast(isNew ? t('Disk made') : t('Saved')); App.reload();
    });
  },
  async remove(d) {
    const c = await confirmBox({ title: t('Delete disk'), text: t('Everything on this disk is deleted for good. This cannot be undone.'), ok: t('Delete forever'), danger: true, typeName: d.name });
    if (!c) return;
    try { await api('iscsi/delete', { name: d.name, confirm: c }); toast(t('Deleted')); App.reload(); } catch (e) { toast(e.message, 'bad'); }
  },
  connect(d) {
    const ip = (this.data.ips || [])[0] || location.hostname;
    const step = (n, html) => `<div class="row" style="align-items:flex-start;margin-bottom:12px"><span class="pill acc" style="min-width:26px;justify-content:center">${n}</span><div>${html}</div></div>`;
    modal({ title: t('Connect to {name}').replace('{name}', () => d.name), icon: 'monitor', size: 'lg', body: `
      <div class="sub-h">Windows</div>
      ${step(1, t('Press Start, type iSCSI and open iSCSI Initiator. Answer Yes if Windows asks to start the service.'))}
      ${step(2, `${t('At Target, type this address and press Quick Connect:')}<div class="copy mono">${esc(ip)}</div>`)}
      ${step(3, d.password ? `${t('Choose this disk, press Connect, then Advanced. Turn on CHAP log on and type the user name and password of the disk.')}<div class="copy mono">${esc(d.iqn || ('iqn.2025-01.nas.orbit:' + d.name))}</div>` : `${t('Choose this disk and press Connect:')}<div class="copy mono">iqn.2025-01.nas.orbit:${esc(d.name)}</div>`)}
      ${step(4, t('The first time only: open Disk Management, Windows asks to set up the new disk. Then make a volume on it, it gets a drive letter.'))}
      <div class="alert warn"><i data-i="alert"></i><div>${t('Use a disk on one computer at a time. Two computers at once damage the files on it.')}</div></div>
      <p class="muted small">Linux: <span class="copy mono">iscsiadm -m discovery -t st -p ${esc(ip)}</span></p>`,
      foot: `<button class="btn primary" data-close>${t('Close')}</button>` });
  },
};

// people who can open the shared folders (the list is on the Sharing page)
const People = {
  async remove(u) {
    if (!(await confirmBox({ title: t('Delete user'), text: t('{name} can no longer open the shares. Files stay where they are.').replace('{name}', () => '<b>' + esc(u.name) + '</b>'), ok: t('Delete'), danger: true }))) return;
    try { await api('users/delete', { name: u.name }); toast(t('User deleted')); App.reload(); } catch (err) { toast(err.message, 'bad'); }
  },
  // shares: also choose the access here; done: called with the name instead of a reload
  async edit(u, shares, done) {
    let q = {}; try { q = await api('quota'); } catch (e) { }
    const mine = (u && q.users && q.users[u.name]) || { used: 0, limit: 0 };
    const isNew = !u, list = (shares || []).filter(s => s.smb && !(s.guest && s.guestWrite));
    const m = modal({
      title: isNew ? t('Add a person') : t('Edit {name}').replace('{name}', () => u.fullName || u.name), icon: 'user',
      body: `<div class="grid g2">${field(t('Username'), `<input type="text" id="uName" value="${esc(u ? u.name : '')}" ${isNew ? '' : 'readonly'} autocapitalize="off" autocomplete="off">`, isNew ? t('Lowercase letters and numbers, for example: anna') : '')}
        ${field(t('Full name'), `<input type="text" id="uFull" value="${esc(u ? u.fullName : '')}">`, t('Optional'))}</div>
        ${field(isNew ? t('Password') : t('New password'), `<input type="password" id="uPw" autocomplete="new-password" placeholder="${isNew ? '' : t('leave empty to keep')}">`, t('At least 8 characters.'))}
        ${list.length ? `<div class="sub-h">${t('Shared folders')}</div><div class="people">${list.map(s => `<div class="row"><i data-i="folder"></i><b>${esc(s.name)}</b>${s.guest ? `<span class="pill">${t('Everyone can read')}</span>` : ''}<span class="spacer"></span>${accessSeg(s.name, isNew ? 'none' : accessOf(s, u.name))}</div>`).join('')}</div>` : ''}
        ${q.supported ? `<div class="mt">${field(t('Most space for this person'), `<input type="text" id="uLim" placeholder="${t('no limit')}" value="${mine.limit ? fmtBytes(mine.limit).replace(' ', '') : ''}">`, (isNew ? '' : tf('Uses {x} now.', fmtBytes(mine.used)) + ' ') + t('For example 500G or 2T. Empty = no limit.'))}</div>` : ''}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="uOk">${isNew ? t('Add') : t('Save')}</button>`
    });
    wireSegs(m.el);
    m.$('#uOk').onclick = () => busy(m.$('#uOk'), async () => {
      const access = {}, name = m.$('#uName').value.trim().toLowerCase();
      m.$$('.seg[data-acc]').forEach(g => access[g.dataset.acc] = g.dataset.val);
      const lim = m.$('#uLim') ? parseSize(m.$('#uLim').value) : undefined;
      if (lim !== undefined && isNaN(lim)) throw new Error(t('Size: use a number like 500G or 2T'));
      const limit = lim === undefined || (mine.limit && fmtBytes(mine.limit).replace(' ', '') === m.$('#uLim').value.trim()) ? undefined : lim;
      await api('users', { limit, name, fullName: m.$('#uFull').value.trim(), password: m.$('#uPw').value, new: isNew, access });
      m.close(); toast(isNew ? t('User added') : t('Saved'));
      if (done) done(name); else App.reload();
    });
  }
};
async function changeAdminPassword() {
  let l = {};
  try { l = await api('linux'); } catch (e) { }
  const m = modal({
    title: t('Change password'), icon: 'key',
    body: `<p class="muted" style="margin-top:0">${App.hello.viewer ? t('You use this to log in to this page.') : l.sync && App.hello.owner ? t('One password for everything: this page, network drives and Linux (SSH). They always stay the same.') + ' ' + t('Linux accounts:') + ' ' + esc(l.accounts.join(', ')) + '.' : t('For this page and for network drives.')}</p>
      ${field(t('Current password'), '<input type="password" id="cpOld" autocomplete="current-password">')}
      ${field(t('New password'), '<input type="password" id="cpNew" autocomplete="new-password">', t('At least 8 characters.'))}
      ${field(t('New password again'), '<input type="password" id="cpNew2" autocomplete="new-password">')}`,
    foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="cpOk2">${t('Save')}</button>`
  });
  m.$('#cpOk2').onclick = () => busy(m.$('#cpOk2'), async () => {
    if (m.$('#cpNew').value !== m.$('#cpNew2').value) throw new Error(t('The passwords are not the same'));
    await api('account/password', { old: m.$('#cpOld').value, new: m.$('#cpNew').value });
    m.close(); toast(t('Password changed')); App.refreshNote();
  });
}
