// Storage > Backup: copies of folders on another disk, another NAS or in the cloud.
const PLACE_KINDS = [
  ['local', 'disk', 'Disk in or on this NAS', 'Another pool or a USB disk.'],
  ['smb', 'share', 'Another NAS or computer', 'A shared folder (SMB), for example on a Synology or a Windows computer.'],
  ['sftp', 'linux', 'Linux server', 'Any computer with SSH, also a rented storage box.'],
  ['webdav', 'globe', 'Nextcloud / WebDAV', 'Your own cloud or the one of a friend.'],
  ['b2', 'layers', 'Backblaze B2', 'Cheap cloud storage made for backups.'],
  ['s3', 'layers', 'S3 storage', 'Amazon, Wasabi, Hetzner, Cloudflare, MinIO and others.'],
  ['drive', 'globe', 'Google Drive', ''],
  ['onedrive', 'globe', 'OneDrive', ''],
  ['dropbox', 'globe', 'Dropbox', ''],
];
const CLOUD_LOGIN = ['drive', 'onedrive', 'dropbox'];
const placeKind = k => PLACE_KINDS.find(x => x[0] === k) || [k, 'globe', k, ''];

Pages.backup = {
  async show(el) {
    const viewer = App.hello.viewer;
    App.actions(`<button class="btn" id="bkPlace"><i data-i="plus"></i>${t('Add a place')}</button><button class="btn primary" id="bkNew"><i data-i="plus"></i>${t('New backup')}</button>`);
    const r = this.d = await api('backup');
    const place = id => r.places.find(p => p.id === id) || { name: '?', kind: 'local' };
    const when = x => !x.on || x.every === 'manual' ? t('Only by hand') : x.every === 'hourly' ? t('Every hour') : t(x.every === 'daily' ? 'Every day at' : 'Every Sunday at') + ' ' + String(x.hour).padStart(2, '0') + ':00';
    const state = x => x.running ? `<span class="pill acc"><span class="spinner sm"></span>${t('Busy')}</span>` : x.lastErr ? `<span class="pill bad"><span class="dot bad"></span>${t('Failed')}</span>`
      : x.lastGood ? `<span class="pill good"><span class="dot good"></span>${t('Good')}</span>` : `<span class="pill">${t('not run yet')}</span>`;
    render(el, `<p class="muted" style="margin-top:0">${t('Snapshots and mirrors do not help when the NAS is stolen or burns down. Keep a copy of your important folders somewhere else.')}</p>
      ${r.tasks.length ? `<div class="stack">${r.tasks.map((x, i) => { const p = place(x.place); return `<div class="card"><div class="pool-head"><div class="ic"><i data-i="undo"></i></div>
        <div style="flex:1;min-width:0"><div class="row wrap"><h3>${esc(x.name)}</h3>${state(x)}</div>
          <div class="muted small ov">${x.folders.map(f => esc(f.replace(/^\/mnt\//, ''))).join(', ')} → ${esc(p.name)}${p.crypt ? ' (' + t('encrypted') + ')' : ''}</div></div>
        ${x.running ? `<button class="btn sm" data-stop="${i}"><i data-i="stop"></i>${t('Stop')}</button>` : `<button class="btn sm primary" data-run="${i}"><i data-i="play"></i>${t('Back up now')}</button>`}
        ${viewer ? '' : `<button class="icon-btn" data-more="${i}" title="${t('More')}"><i data-i="more"></i></button>`}</div>
        ${x.running ? `<div class="muted small mt mono">${esc(x.progress || t('Comparing files...'))}</div>` : ''}
        ${x.lastErr ? `<div class="alert bad mt" style="margin-bottom:0"><i data-i="alert"></i><div class="grow">${esc(tErr(x.lastErr))}<div class="dim small">${t('Last try')}: ${ago(x.lastRun)}</div></div></div>` : ''}
        <div class="muted small mt">${when(x)} · ${x.lastGood ? t('last good copy') + ' ' + ago(x.lastGood) + ' · ' + x.files.toLocaleString() + ' ' + t('files') + ' · ' + fmtBytes(x.bytes) : t('no copy yet')}</div></div>`; }).join('')}</div>`
      : `<div class="card">${emptyState('undo', t('No backups yet'), r.places.length ? t('Choose which folders to copy, and how often.') : t('First add a place for the copies: a USB disk, another NAS or the cloud.'), `<button class="btn primary" id="bkFirst"><i data-i="plus"></i>${r.places.length ? t('New backup') : t('Add a place')}</button>`)}</div>`}
      ${r.places.length ? `<div class="card tight mt"><div class="card-h"><h3><i data-i="globe"></i>${t('Places for the copies')}</h3></div>
        ${r.places.map((p, i) => `<div class="list-item"><div class="ic"><i data-i="${placeKind(p.kind)[1]}"></i></div><div class="main"><b>${esc(p.name)}${p.crypt ? ` <span class="pill"><i data-i="lock" style="width:11px;height:11px"></i>${t('Encrypted')}</span>` : ''}</b><small>${t(placeKind(p.kind)[2])}${p.path ? ' · ' + esc(p.path) : ''}</small></div>
          <button class="icon-btn" data-pe="${i}" title="${t('Edit')}"><i data-i="edit"></i></button><button class="icon-btn" data-px="${i}" title="${t('Delete')}"><i data-i="trash"></i></button></div>`).join('')}</div>` : ''}`);
    const add = () => this.placeNew(), nw = () => r.places.length ? this.task(null) : this.placeNew(() => this.task(null));
    $('#bkPlace').onclick = add; $('#bkNew').onclick = nw; if ($('#bkFirst')) $('#bkFirst').onclick = nw;
    $$('[data-run]', el).forEach(b => b.onclick = () => busy(b, async () => { await api('backup/action', { id: r.tasks[b.dataset.run].id, action: 'run' }); toast(t('Backup started')); Jobs.poll(); App.reload(); }));
    $$('[data-stop]', el).forEach(b => b.onclick = () => busy(b, async () => { await api('backup/action', { id: r.tasks[b.dataset.stop].id, action: 'stop' }); setTimeout(() => App.page === 'backup' && App.reload(), 1200); }));
    $$('[data-more]', el).forEach(b => b.onclick = () => { const x = r.tasks[b.dataset.more]; popMenu(b, [
      { icon: 'edit', label: t('Edit'), disabled: x.running, run: () => this.task(x) },
      { icon: 'undo', label: t('Put files back'), disabled: x.running || !x.lastGood, run: () => this.restore(x) }, '-',
      { icon: 'trash', label: t('Delete'), danger: true, disabled: x.running, run: async () => {
        if (!(await confirmBox({ title: t('Delete backup'), text: t('This backup no longer runs. The copies that were made stay where they are.'), ok: t('Delete'), danger: true }))) return;
        await api('backup/action', { id: x.id, action: 'delete' }); toast(t('Deleted')); App.reload();
      } }]); });
    $$('[data-pe]', el).forEach(b => b.onclick = () => this.place(r.places[b.dataset.pe].kind, r.places[b.dataset.pe]));
    $$('[data-px]', el).forEach(b => b.onclick = async () => {
      const p = r.places[b.dataset.px];
      if (!(await confirmBox({ title: t('Delete place'), text: t('Orbit forgets how to reach {name}. The files on it stay.').replace('{name}', () => '<b>' + esc(p.name) + '</b>'), ok: t('Delete'), danger: true }))) return;
      try { await api('backup/place/delete', { id: p.id }); toast(t('Deleted')); App.reload(); } catch (e) { toast(e.message, 'bad'); }
    });
    App.every(3000, async () => {
      if ($('#modalRoot').children.length || $('.pop-menu')) return;
      const n = await api('backup').catch(() => null);
      if (n && JSON.stringify(n) !== JSON.stringify(this.d)) this.show(el);
    });
  },

  placeNew(done) {
    const m = modal({ title: t('Where do the copies go?'), icon: 'globe', size: 'lg', foot: `<button class="btn" data-close>${t('Cancel')}</button>`,
      body: `<div class="disk-pick">${PLACE_KINDS.map(([k, ic, name, text]) => `<div class="disk-opt" data-k="${k}"><div class="ic"><i data-i="${ic}"></i></div><div><b>${t(name)}</b>${text ? `<small>${t(text)}</small>` : ''}</div></div>`).join('')}</div>` });
    m.$$('[data-k]').forEach(o => o.onclick = () => { m.close(); this.place(o.dataset.k, null, done); });
  },

  place(kind, p, done) {
    const isNew = !p, c = (p && p.conf) || {}, set = isNew ? '' : t('leave empty to keep');
    p = p || { name: t(placeKind(kind)[2]), path: '', crypt: !['local', 'smb'].includes(kind) };
    const inp = (f, label, help, o = {}) => field(label, `<input type="${o.secret ? 'password' : 'text'}" data-f="${f}" value="${esc(o.secret ? '' : c[f] || '')}" placeholder="${esc(o.secret && !isNew ? set : o.ph || '')}" autocapitalize="off" autocomplete="${o.secret ? 'new-password' : 'off'}">`, help);
    const rows = {
      local: () => '',
      smb: () => `<div class="grid g2">${inp('host', t('Address'), t('Name or IP address of the other NAS or computer.'), { ph: '192.168.1.20' })}${inp('share', t('Shared folder'), t('Only its name, for example backup.'), { ph: 'backup' })}${inp('user', t('Username'), '')}${inp('pass', t('Password'), '', { secret: 1 })}</div>`,
      sftp: () => `<div class="grid g2">${inp('host', t('Address'), '', { ph: 'backup.example.com' })}${inp('port', t('SSH port'), t('Empty = 22'), { ph: '22' })}${inp('user', t('Username'), '')}${inp('pass', t('Password'), '', { secret: 1 })}</div>`,
      webdav: () => `${inp('url', t('WebDAV address'), t('In Nextcloud: Files, Settings at the bottom left, copy the WebDAV address.'), { ph: 'https://cloud.example.com/remote.php/dav/files/name' })}<div class="grid g2">${inp('user', t('Username'), '')}${inp('pass', t('Password'), t('With two-step login: make an app password there.'), { secret: 1 })}</div>`,
      b2: () => `${inp('bucket', t('Bucket'), t('Make a private bucket on the site of Backblaze first.'))}<div class="grid g2">${inp('account', 'keyID', '')}${inp('key', 'applicationKey', t('Made at Application Keys on the site.'), { secret: 1 })}</div>`,
      s3: () => `<div class="grid g2">${inp('endpoint', t('Server (endpoint)'), t('Empty = Amazon'), { ph: 's3.eu-central-1.wasabisys.com' })}${inp('region', t('Region'), t('Only when your provider asks for it.'), { ph: 'eu-central-1' })}${inp('access_key_id', 'Access key', '')}${inp('secret_access_key', 'Secret key', '', { secret: 1 })}</div>${inp('bucket', t('Bucket'), t('Make it on the site of your provider first.'))}`,
    };
    const cloud = () => `<div class="alert info"><i data-i="info"></i><div>${t('These clouds only let you log in on a computer with a browser. You do this once:')}
        <ol style="margin:8px 0 0;padding-left:20px;line-height:1.7"><li>${t('Download rclone on your computer from')} <a href="https://rclone.org/downloads/" target="_blank" rel="noopener">rclone.org/downloads</a></li>
        <li>${t('Open a terminal in that folder and run:')} <span class="copy mono" style="color:var(--acc2)">rclone authorize "${kind}"</span></li><li>${t('Log in on the page that opens.')}</li><li>${t('Copy the code from the terminal, everything between { and }, and paste it here.')}</li></ol></div></div>
      ${field(t('Code'), `<textarea data-f="token" style="min-height:90px" class="mono" spellcheck="false" placeholder="${isNew ? '{&quot;access_token&quot;: ...}' : esc(set)}"></textarea>`)}`;
    const m = modal({ title: isNew ? t('Add a place') : t('Edit') + ' ' + p.name, icon: placeKind(kind)[1], size: 'lg',
      body: `${field(t('Name'), `<input type="text" id="plName" value="${esc(p.name)}">`)}${CLOUD_LOGIN.includes(kind) ? cloud() : (rows[kind] || rows.local)()}
        ${kind === 'local' ? field(t('Folder'), `<div class="input-row"><input type="text" id="plPath" value="${esc(p.path)}" placeholder="/mnt/usb/backup"><button class="btn" id="plPick"><i data-i="folder"></i></button></div>`, t('On another pool or disk than the files you copy.'))
        : field(t('Folder there'), `<input type="text" id="plPath" value="${esc(p.path)}" placeholder="orbit">`, t('Is made when it does not exist. Empty = the main folder.'))}
        ${sw('plCrypt', t('Encrypt the copies with a password'), t('Nobody can read the files or their names without it, also not the cloud company. Only for a new place.'), p.crypt)}
        <div id="plPwBox">${isNew ? `<div class="grid g2">${field(t('Password for the copies'), '<input type="password" id="plPw" autocomplete="new-password">', t('At least 8 characters.'))}${field(t('Password again'), '<input type="password" id="plPw2" autocomplete="new-password">')}</div>
          <div class="alert warn"><i data-i="alert"></i><div>${t('Write this password down and keep it outside the NAS. Without it the copies are lost.')}</div></div>` : ''}</div>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="plOk">${t('Test and save')}</button>` });
    const cr = m.$('#plCrypt'); cr.disabled = !isNew;
    const upd = () => { m.$('#plPwBox').hidden = !cr.checked; }; cr.onchange = upd; upd();
    if (m.$('#plPick')) m.$('#plPick').onclick = () => pickFolder(m.$('#plPath').value, f => m.$('#plPath').value = f);
    m.$('#plOk').onclick = () => busy(m.$('#plOk'), async () => {
      const conf = {}; m.$$('[data-f]').forEach(x => conf[x.dataset.f] = x.value.trim());
      if (isNew && cr.checked && m.$('#plPw').value !== m.$('#plPw2').value) throw new Error(t('The passwords are not the same'));
      await api('backup/place', { id: isNew ? '' : p.id, name: m.$('#plName').value.trim(), kind, path: m.$('#plPath').value.trim(), crypt: cr.checked, cryptPassword: isNew && cr.checked ? m.$('#plPw').value : '', conf });
      m.close(); toast(t('It works, the place is saved'));
      if (done) { this.d = await api('backup'); done(); } App.reload();
    });
  },

  task(x) {
    const isNew = !x, r = this.d;
    x = x || { name: '', place: r.places[r.places.length - 1].id, folders: [], every: 'daily', hour: 3, keepOld: 30, limitMB: 0, on: true };
    const st = { folders: [...x.folders] };
    const m = modal({ title: isNew ? t('New backup') : t('Edit') + ' ' + x.name, icon: 'undo', size: 'lg',
      body: `<div class="grid g2">${field(t('Name'), `<input type="text" id="btName" value="${esc(x.name)}" placeholder="${t('Photos')}" ${isNew ? '' : 'readonly'}>`)}
          ${field(t('Place'), `<select id="btPlace" ${isNew ? '' : 'disabled'}>${r.places.map(p => `<option value="${p.id}" ${p.id === x.place ? 'selected' : ''}>${esc(p.name)}</option>`).join('')}</select>`)}</div>
        <div class="sub-h">${t('Folders to copy')}</div><div class="people" id="btFolders"></div>
        <div class="grid g2 mt">${field(t('How often'), `<select id="btEvery"><option value="daily">${t('Every day')}</option><option value="hourly">${t('Every hour')}</option><option value="weekly">${t('Every Sunday')}</option><option value="manual">${t('Only by hand')}</option></select>`)}
          <div id="btHourBox">${field(t('Time'), `<select id="btHour">${[...Array(24).keys()].map(h => `<option value="${h}" ${h === x.hour ? 'selected' : ''}>${String(h).padStart(2, '0')}:00</option>`).join('')}</select>`)}</div></div>
        ${field(t('Keep deleted and changed files'), `<select id="btKeep">${[[7, '7'], [30, '30'], [90, '90'], [365, '365'], [0, '']].map(([n, l]) => `<option value="${n}" ${n === x.keepOld ? 'selected' : ''}>${n ? tf('{x} days', l) : t('Do not keep them')}</option>`).join('')}</select>`, t('Deleted something by accident, or ransomware changed your files? The old version is still at the other side for this long.'))}
        <details class="more"><summary>${t('More options')}</summary>${field(t('Speed limit (MB per second)'), `<input type="number" id="btLimit" min="0" step="0.5" value="${x.limitMB || ''}" placeholder="${t('none')}">`, t('So your internet stays usable during the backup.'))}
          ${sw('btOn', t('Run on schedule'), '', x.on)}</details>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="btOk">${isNew ? t('Create') : t('Save')}</button>` });
    m.$('#btEvery').value = x.every;
    const upd = () => { m.$('#btHourBox').hidden = !['daily', 'weekly'].includes(m.$('#btEvery').value); }; m.$('#btEvery').onchange = upd; upd();
    const draw = () => {
      render(m.$('#btFolders'), st.folders.map((f, i) => `<div class="row"><i data-i="folder"></i><b title="${esc(f)}">${esc(f.replace(/^\/mnt\//, ''))}</b><span class="spacer"></span><button class="icon-btn" data-fx="${i}" title="${t('Remove')}"><i data-i="x"></i></button></div>`).join('') + `<button class="btn sm ghost" id="btAdd"><i data-i="plus"></i>${t('Add a folder')}</button>`);
      m.$$('[data-fx]').forEach(b => b.onclick = () => { st.folders.splice(+b.dataset.fx, 1); draw(); });
      m.$('#btAdd').onclick = () => pickFolder(st.folders[0] || '/mnt', f => { if (!st.folders.includes(f)) st.folders.push(f); if (!m.$('#btName').value) m.$('#btName').value = f.split('/').pop(); draw(); });
    };
    draw();
    m.$('#btOk').onclick = () => busy(m.$('#btOk'), async () => {
      const s = await api('backup/task', { id: x.id || '', name: m.$('#btName').value.trim(), place: m.$('#btPlace').value, folders: st.folders, every: m.$('#btEvery').value, hour: +m.$('#btHour').value, keepOld: +m.$('#btKeep').value, limitMB: +m.$('#btLimit').value || 0, on: m.$('#btOn').checked });
      m.close(); toast(t('Saved')); App.reload();
      if (isNew && await confirmBox({ title: t('Back up now?'), text: t('The first copy can take long, everything has to go over. You can keep using the NAS.'), ok: t('Back up now') })) { await api('backup/action', { id: s.id, action: 'run' }); Jobs.poll(); App.reload(); }
    });
  },

  restore(x) {
    const names = x.folders.map(f => f.split('/').pop());
    const m = modal({ title: t('Put files back') + ' · ' + x.name, icon: 'undo',
      body: `<p class="muted" style="margin-top:0">${t('The files are copied from the backup to a new folder. Nothing you have now is overwritten.')}</p>
        ${names.length > 1 ? field(t('What'), `<select id="rsWhat"><option value="">${t('Everything')}</option>${names.map(n => `<option>${esc(n)}</option>`).join('')}</select>`) : ''}
        ${field(t('To this folder'), `<div class="input-row"><input type="text" id="rsTo" value="${esc(x.folders[0].split('/').slice(0, 3).join('/'))}/${esc(x.name)} ${t('put back')}"><button class="btn" id="rsPick"><i data-i="folder"></i></button></div>`, t('A new or empty folder.'))}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="rsOk">${t('Put back')}</button>` });
    m.$('#rsPick').onclick = () => pickFolder('/mnt', f => m.$('#rsTo').value = f);
    m.$('#rsOk').onclick = () => busy(m.$('#rsOk'), async () => {
      const job = await api('backup/action', { id: x.id, action: 'restore', folder: m.$('#rsWhat') ? m.$('#rsWhat').value : '', to: m.$('#rsTo').value.trim() });
      m.close(); await runJob(Promise.resolve(job), t('The files are back'));
    });
  },
};
