Pages.shares = {
  async show(el) {
    App.actions(`<button class="btn" id="aSet"><i data-i="settings"></i>${t('Sharing settings')}</button><button class="btn primary" id="aShare"><i data-i="plus"></i>${t('New share')}</button>`);
    let r;
    try { r = await api('shares'); this.users = await api('users'); } catch (e) { render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    this.data = r;
    $('#aShare').onclick = () => this.edit(null);
    $('#aSet').onclick = () => this.settings();
    const ip = (r.ips || [])[0] || r.hostname;
    const s = r.settings;
    const off = [];
    if (!s.smbEnabled) off.push('SMB');
    if (!s.nfsEnabled && FEAT.nfs) off.push('NFS');
    render(el, `${off.length ? `<div class="alert warn"><i data-i="alert"></i><div class="grow">${off.join(' + ')} ${t('is turned off. Shares of this type are not reachable.')}</div><button class="btn sm" id="sOn">${t('Turn on')}</button></div>` : ''}
      ${r.shares.length ? `<div class="stack">${r.shares.map((x, i) => {
        const who = x.guest ? (x.guestWrite ? t('Everyone can read and write') : t('Everyone can read')) :
          (x.writeUsers.length + x.readUsers.length ? [...x.writeUsers.map(u => u + ' (' + t('write') + ')'), ...x.readUsers.map(u => u + ' (' + t('read') + ')')].join(', ') : t('All users can read'));
        return `<div class="card"><div class="pool-head"><div class="ic"><i data-i="share"></i></div>
          <div style="flex:1;min-width:0"><div class="row wrap"><h3>${esc(x.name)}</h3>${x.smb ? '<span class="pill acc">SMB</span>' : ''}${x.nfs ? '<span class="pill acc">NFS</span>' : ''}${x.timeMachine ? '<span class="pill">Time Machine</span>' : ''}${x.recycleBin ? `<span class="pill">${t('Recycle bin')}</span>` : ''}${x.hidden ? `<span class="pill">${t('Hidden')}</span>` : ''}${!x.exists ? `<span class="pill bad">${t('Folder missing')}</span>` : ''}</div>
          <div class="muted small mono">${esc(x.path)}${x.used ? ' · ' + fmtBytes(x.used) : ''}</div></div>
          <button class="btn sm" data-e="${i}"><i data-i="edit"></i>${t('Edit')}</button><button class="icon-btn" data-d="${i}"><i data-i="trash"></i></button></div>
          <div class="muted small" style="margin:14px 0 12px"><i data-i="users" style="width:14px;height:14px;vertical-align:-2px"></i> ${esc(who)}</div>
          <div class="connect">
            ${x.smb ? `<div><span><i data-i="windows" style="width:13px;height:13px"></i> Windows</span><div class="copy">\\\\${esc(ip)}\\${esc(x.name)}</div></div>
            <div><span><i data-i="apple" style="width:13px;height:13px"></i> macOS</span><div class="copy">smb://${esc(ip)}/${esc(encodeURIComponent(x.name))}</div></div>` : ''}
            ${x.nfs ? `<div><span><i data-i="linux" style="width:13px;height:13px"></i> Linux (NFS)</span><div class="copy">${esc(ip)}:${esc(x.path)}</div></div>`
            : x.smb ? `<div><span><i data-i="linux" style="width:13px;height:13px"></i> Linux</span><div class="copy">smb://${esc(ip)}/${esc(encodeURIComponent(x.name))}</div></div>` : ''}
          </div></div>`;
      }).join('')}</div>`
      : emptyState('share', t('No shares yet'), t('A share is a folder you can open on your Windows, macOS or Linux computer.'), `<button class="btn primary" id="eShare"><i data-i="plus"></i>${t('New share')}</button>`)}`);
    $$('[data-e]', el).forEach(b => b.onclick = () => this.edit(r.shares[b.dataset.e]));
    $$('[data-d]', el).forEach(b => b.onclick = async () => {
      const x = r.shares[b.dataset.d];
      if (!(await confirmBox({ title: t('Remove share'), text: t('The share {name} is removed. The files in the folder stay where they are.').replace('{name}', '<b>' + esc(x.name) + '</b>'), ok: t('Remove'), danger: true }))) return;
      try { await api('shares/delete', { name: x.name }); toast(t('Share removed')); App.reload(); } catch (e) { toast(e.message, 'bad'); }
    });
    const e = $('#eShare'); if (e) e.onclick = () => this.edit(null);
    const on = $('#sOn'); if (on) on.onclick = () => busy(on, async () => { await api('shares/settings', { ...s, smbEnabled: true, nfsEnabled: true }); App.reload(); });
  },

  async edit(x, path) {
    if (!this.users) try { this.users = await api('users'); } catch (e) { this.users = []; }
    const isNew = !x;
    x = x || { name: path ? path.split('/').pop() : '', path: path || '', smb: true, nfs: false, guest: false, guestWrite: false, readUsers: [], writeUsers: [], recycleBin: true, timeMachine: false, hidden: false, nfsNetwork: '*', nfsReadOnly: false, comment: '' };
    const access = {};
    this.users.forEach(u => access[u.name] = x.writeUsers.includes(u.name) ? 'write' : x.readUsers.includes(u.name) ? 'read' : 'none');
    if (isNew) this.users.forEach(u => access[u.name] = 'write');
    const m = modal({
      title: isNew ? t('New share') : t('Edit share'), icon: 'share', size: 'lg',
      body: `<div class="grid g2">${field(t('Name'), `<input type="text" id="shName" value="${esc(x.name)}">`, t('How the share is called on your computer'))}
        ${field(t('Folder'), `<div class="input-row"><input type="text" id="shPath" value="${esc(x.path)}" placeholder="/mnt/data/files"><button class="btn" id="shPick"><i data-i="folder"></i></button></div>`)}</div>
        <div class="tabs" style="margin-bottom:12px"><button class="on" data-tb="access">${t('Who has access')}</button><button data-tb="proto">${t('Computers')}</button><button data-tb="extra">${t('Extra')}</button></div>
        <div data-pane="access">
          ${sw('shGuest', t('Everyone in the network'), t('No password needed. Handy for media, not for private files.'), x.guest)}
          <div id="shGW" style="padding-left:50px">${sw('shGuestW', t('Everyone may also change and delete files'), '', x.guestWrite)}</div>
          <div id="shUsers">
            <hr class="sep"><div class="row" style="margin-bottom:10px"><b>${t('Users')}</b><span class="spacer"></span><a href="#users" class="small">${t('Manage users')}</a></div>
            ${this.users.length ? `<div class="user-chips">${this.users.map(u => `<div class="user-chip"><i data-i="user" style="width:15px"></i>${esc(u.name)}<select data-u="${esc(u.name)}"><option value="write">${t('Read & write')}</option><option value="read">${t('Read only')}</option><option value="none">${t('No access')}</option></select></div>`).join('')}</div>`
              : `<div class="alert info"><i data-i="info"></i><div class="grow">${t('You have no users yet. Add a user so people can log in to this share.')}</div><button class="btn sm" id="shAddUser">${t('Add user')}</button></div>`}
          </div>
        </div>
        <div data-pane="proto" hidden>
          ${sw('shSmb', 'SMB', t('For Windows, macOS and Linux. Use this in most cases.'), x.smb)}
          ${FEAT.nfs ? sw('shNfs', 'NFS', t('For Linux and macOS, often used by servers and media players.'), x.nfs) : `<input type="checkbox" id="shNfs" hidden>`}
          <div id="shNfsBox" class="grid g2" style="padding-left:50px">
            ${field(t('Allowed network'), `<input type="text" id="shNet" value="${esc(x.nfsNetwork || '*')}">`, t('* = everyone, or for example 192.168.1.0/24'))}
            <div>${sw('shNfsRo', t('Read only'), '', x.nfsReadOnly)}</div>
          </div>
        </div>
        <div data-pane="extra" hidden>
          ${sw('shBin', t('Recycle bin'), t('Files deleted from your computer go to the Recycle bin page first, so you can put them back.'), x.recycleBin)}
          ${sw('shTm', t('Time Machine'), t('Mac computers can back up to this share.'), x.timeMachine)}
          ${sw('shHid', t('Hidden'), t('Not shown in the network list, open it by name.'), x.hidden)}
          ${field(t('Description'), `<input type="text" id="shCom" value="${esc(x.comment || '')}">`)}
        </div>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="shOk">${isNew ? t('Create share') : t('Save')}</button>`
    });
    m.$$('[data-u]').forEach(s => s.value = access[s.dataset.u]);
    m.$$('[data-tb]').forEach(b => b.onclick = () => { m.$$('[data-tb]').forEach(x => x.classList.toggle('on', x === b)); m.$$('[data-pane]').forEach(p => p.hidden = p.dataset.pane !== b.dataset.tb); });
    const upd = () => {
      m.$('#shGW').hidden = !m.$('#shGuest').checked;
      m.$('#shUsers').style.opacity = m.$('#shGuest').checked && m.$('#shGuestW').checked ? .4 : 1;
      m.$('#shNfsBox').hidden = !m.$('#shNfs').checked;
    };
    ['#shGuest', '#shGuestW', '#shNfs'].forEach(s => m.$(s).onchange = upd); upd();
    let autoName = isNew && !x.name, autoPath = isNew && !x.path, base = '';
    // a new share gets a folder with its own name on the biggest storage, unless you pick one
    if (autoPath) (FEAT.disks ? api('pools').then(r => { const p = (r.pools || []).slice().sort((a, b) => b.avail - a.avail)[0]; if (p) base = p.mount || '/mnt/' + p.name; })
      : api('volumes').then(r => { const v = (r.volumes || []).find(x => !x.root && x.writable); if (v) base = v.path; })).then(() => { if (base) m.$('#shPath').placeholder = base + '/' + t('name'); }).catch(() => { });
    m.$('#shName').oninput = () => { autoName = false; const n = m.$('#shName').value.trim().replace(/[\\/:*?"<>|]/g, ''); if (autoPath && base) m.$('#shPath').value = n ? base + '/' + n : ''; };
    m.$('#shPath').oninput = () => autoPath = false;
    m.$('#shPick').onclick = () => pickFolder(m.$('#shPath').value || base, p => { autoPath = false; m.$('#shPath').value = p; if (autoName || !m.$('#shName').value) m.$('#shName').value = p.split('/').pop(); });
    const au = m.$('#shAddUser'); if (au) au.onclick = () => { m.close(); location.hash = 'users'; };
    m.$('#shOk').onclick = () => busy(m.$('#shOk'), async () => {
      const w = [], r = [];
      m.$$('[data-u]').forEach(s => { if (s.value === 'write') w.push(s.dataset.u); else if (s.value === 'read') r.push(s.dataset.u); });
      await api('shares', {
        old: isNew ? '' : x.name, name: m.$('#shName').value.trim(), path: m.$('#shPath').value.trim(), comment: m.$('#shCom').value,
        smb: m.$('#shSmb').checked, nfs: m.$('#shNfs').checked, guest: m.$('#shGuest').checked, guestWrite: m.$('#shGuestW').checked,
        writeUsers: w, readUsers: r, recycleBin: m.$('#shBin').checked, timeMachine: m.$('#shTm').checked, hidden: m.$('#shHid').checked,
        nfsNetwork: m.$('#shNet').value.trim(), nfsReadOnly: m.$('#shNfsRo').checked
      });
      m.close(); toast(isNew ? t('Share created') : t('Saved'));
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

Pages.users = {
  async show(el) {
    App.actions(`<button class="btn primary" id="aUser"><i data-i="plus"></i>${t('Add user')}</button>`);
    let users, shares;
    try { [users, shares] = await Promise.all([api('users'), api('shares')]); } catch (e) { render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    $('#aUser').onclick = () => this.edit(null);
    const accessOf = u => shares.shares.filter(s => s.writeUsers.includes(u) || s.readUsers.includes(u) || (!s.guest && !s.writeUsers.length && !s.readUsers.length)).map(s => s.name);
    render(el, `<p class="muted" style="margin-top:0">${t('Users can open shares from their computer with their name and password. They cannot log in to this page.')}</p>
      ${users.length ? `<div class="card" style="padding:6px 20px">${users.map((u, i) => `<div class="list-item"><div class="ic"><i data-i="user"></i></div>
        <div class="main"><b>${esc(u.fullName || u.name)}</b><small>${esc(u.name)}${accessOf(u.name).length ? ' · ' + t('access to') + ' ' + esc(accessOf(u.name).join(', ')) : ''}</small></div>
        ${u.smb ? '' : `<span class="pill warn">${t('No password')}</span>`}
        <button class="btn sm" data-e="${i}"><i data-i="edit"></i>${t('Edit')}</button><button class="icon-btn" data-d="${i}"><i data-i="trash"></i></button></div>`).join('')}</div>`
      : emptyState('users', t('No users yet'), t('Add a user for every person who should open the shares, for example yourself and your family.'), `<button class="btn primary" id="eUser"><i data-i="plus"></i>${t('Add user')}</button>`)}
      <div class="card mt"><h3><i data-i="key"></i>${t('Your admin account')}</h3><div class="row"><div class="muted grow" style="flex:1">${t('Logged in as')} <b>${esc(App.hello.user)}</b></div><button class="btn sm" id="pwBtn">${t('Change password')}</button></div></div>`);
    const e = $('#eUser'); if (e) e.onclick = () => this.edit(null);
    $$('[data-e]', el).forEach(b => b.onclick = () => this.edit(users[b.dataset.e]));
    $$('[data-d]', el).forEach(b => b.onclick = async () => {
      const u = users[b.dataset.d];
      if (!(await confirmBox({ title: t('Delete user'), text: t('{name} can no longer open the shares. Files stay where they are.').replace('{name}', '<b>' + esc(u.name) + '</b>'), ok: t('Delete'), danger: true }))) return;
      try { await api('users/delete', { name: u.name }); toast(t('User deleted')); App.reload(); } catch (err) { toast(err.message, 'bad'); }
    });
    $('#pwBtn').onclick = () => changeAdminPassword();
  },
  edit(u) {
    const isNew = !u;
    const m = modal({
      title: isNew ? t('Add user') : t('Edit user'), icon: 'user',
      body: `${field(t('Username'), `<input type="text" id="uName" value="${esc(u ? u.name : '')}" ${isNew ? '' : 'readonly'} autocapitalize="off">`, isNew ? t('Lowercase letters and numbers, for example: anna') : '')}
        ${field(t('Full name'), `<input type="text" id="uFull" value="${esc(u ? u.fullName : '')}">`, t('Optional'))}
        ${field(isNew ? t('Password') : t('New password'), `<input type="password" id="uPw" autocomplete="new-password" placeholder="${isNew ? '' : t('leave empty to keep')}">`, t('At least 8 characters.'))}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="uOk">${isNew ? t('Add user') : t('Save')}</button>`
    });
    m.$('#uOk').onclick = () => busy(m.$('#uOk'), async () => {
      await api('users', { name: m.$('#uName').value.trim(), fullName: m.$('#uFull').value.trim(), password: m.$('#uPw').value, new: isNew });
      m.close(); toast(isNew ? t('User added') : t('Saved')); App.reload();
    });
  }
};

function changeAdminPassword() {
  const m = modal({
    title: t('Change password'), icon: 'key',
    body: `${field(t('Current password'), '<input type="password" id="cpOld" autocomplete="current-password">')}
      ${field(t('New password'), '<input type="password" id="cpNew" autocomplete="new-password">', t('At least 8 characters.'))}
      ${field(t('New password again'), '<input type="password" id="cpNew2" autocomplete="new-password">')}`,
    foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="cpOk2">${t('Save')}</button>`
  });
  m.$('#cpOk2').onclick = () => busy(m.$('#cpOk2'), async () => {
    if (m.$('#cpNew').value !== m.$('#cpNew2').value) throw new Error(t('The passwords are not the same'));
    await api('account/password', { old: m.$('#cpOld').value, new: m.$('#cpNew').value });
    m.close(); toast(t('Password changed'));
  });
}
