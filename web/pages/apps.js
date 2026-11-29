function appIcon(a, size) {
  const color = a.color || '#3a3a4a';
  const letter = esc((a.title || a.name || '?').charAt(0).toUpperCase()).replace(/'/g, '');
  const img = a.icon ? `<img src="https://cdn.simpleicons.org/${esc(a.icon)}/white" alt="" onerror="this.replaceWith(document.createTextNode('${letter}'))" loading="lazy">` : '';
  return `<div class="app-ic" style="background:${esc(color)};${size ? `width:${size}px;height:${size}px` : ''}">${img || letter}</div>`;
}
const appUrl = (a) => a.webPort ? `${location.protocol}//${location.hostname}:${a.webPort}${a.webPath || ''}` : '';

async function needAppsPath() {
  const info = await api('docker');
  if (info.appsPath) return info.appsPath;
  return new Promise(res => {
    const m = modal({
      title: t('Where should apps live?'), icon: 'box',
      body: `<p class="muted" style="margin-top:0">${t('Apps keep their settings and data in one folder. Choose a pool, then all apps go there. A separate dataset "apps" is made for it.')}</p>
        ${field(t('Folder'), `<div class="input-row"><input type="text" id="apPath" placeholder="/mnt/data"><button class="btn" id="apPick"><i data-i="folder"></i></button></div>`)}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="apOk">${t('Save')}</button>`,
      onClose: () => res(null)
    });
    if (FEAT.disks) api('pools').then(p => { if (p.pools[0]) m.$('#apPath').value = '/mnt/' + p.pools[0].name; });
    else api('volumes').then(r => { const v = r.volumes.find(x => !x.root && x.writable); m.$('#apPath').value = (v ? v.path : '/mnt') + '/apps'; });
    m.$('#apPick').onclick = () => pickFolder(m.$('#apPath').value, p => m.$('#apPath').value = p);
    m.$('#apOk').onclick = () => busy(m.$('#apOk'), async () => {
      const r = await api('docker/settings', { appsPath: m.$('#apPath').value.trim() });
      toast(t('Saved')); const done = res; res = () => { }; m.close(); done(r.appsPath);
    });
  });
}

Pages.apps = {
  tab: 'apps',
  async show(el) {
    App.actions(`<button class="btn" id="aUpd"><i data-i="refresh"></i>${t('Check for updates')}</button><button class="btn" id="aCustom"><i data-i="code"></i>${t('Custom app')}</button><a class="btn primary" href="#store"><i data-i="store"></i>${t('App store')}</a>`);
    $('#aCustom').onclick = () => customApp();
    $('#aUpd').onclick = () => busy($('#aUpd'), async () => { const u = await api('apps/updates?check=1'); toast(u.apps.length ? u.apps.length + ' ' + t('updates available') : t('All apps are up to date')); this.show(el); });
    let info, apps, cs;
    try { [info, apps, cs] = await Promise.all([api('docker'), api('apps'), api('containers')]); } catch (e) { render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    this.apps = apps; this.cs = cs;
    const own = new Set(apps.map(a => a.name));
    const other = cs.filter(c => !own.has(c.project));
    const nUpd = apps.filter(a => a.update).length;
    render(el, `${nUpd ? `<div class="alert good"><i data-i="sparkle"></i><div class="grow"><b>${nUpd} ${t(nUpd === 1 ? 'app has an update' : 'apps have an update')}</b></div><button class="btn sm primary" id="updAll"><i data-i="download"></i>${t('Update all')}</button></div>` : ''}${!info.running ? `<div class="alert bad"><i data-i="alert"></i><div class="grow">${t('Docker is not running.')}</div><a class="btn sm" href="#power">${t('Services')}</a></div>` : ''}
      <div class="tabs"><button data-tab="apps" class="${this.tab === 'apps' ? 'on' : ''}"><i data-i="box"></i>${t('Apps')}<em>${apps.length}</em></button>
      <button data-tab="containers" class="${this.tab === 'containers' ? 'on' : ''}"><i data-i="layers"></i>${t('All containers')}<em>${cs.length}</em></button></div>
      <div id="apBody"></div>
      <div class="muted small mt">${t('Apps folder')}: <span class="mono">${esc(info.appsPath || t('not set'))}</span> <a id="apChange" style="cursor:pointer;margin-left:6px">${t('change')}</a> · Docker ${esc(info.version || '')}</div>`);
    $$('.tabs button', el).forEach(b => b.onclick = () => { this.tab = b.dataset.tab; this.show(el); });
    $('#apChange').onclick = () => {
      const m = modal({ title: t('Apps folder'), icon: 'folder', body: `<p class="muted" style="margin-top:0">${t('Apps that are already installed stay in the old folder.')}</p>${field(t('Folder'), `<div class="input-row"><input type="text" id="apPath" value="${esc(info.appsPath || '')}"><button class="btn" id="apPick"><i data-i="folder"></i></button></div>`)}`, foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="apOk">${t('Save')}</button>` });
      m.$('#apPick').onclick = () => pickFolder(m.$('#apPath').value, p => m.$('#apPath').value = p);
      m.$('#apOk').onclick = () => busy(m.$('#apOk'), async () => { await api('docker/settings', { appsPath: m.$('#apPath').value.trim() }); m.close(); App.reload(); });
    };
    const body = $('#apBody');
    if (this.tab === 'apps') {
      if (!apps.length) render(body, emptyState('box', t('No apps yet'), t('Install apps like Jellyfin, Immich or Home Assistant with one click from the app store.'), `<a class="btn primary" href="#store"><i data-i="store"></i>${t('Open app store')}</a>`));
      else {
        render(body, `<div class="apps-grid">${apps.map((a, i) => {
          const st = a.state === 'running' ? `<span class="pill good"><span class="dot good"></span>${t('Running')}</span>` : a.state === 'partial' ? `<span class="pill warn"><span class="dot warn"></span>${t('Partly running')}</span>` : `<span class="pill"><span class="dot"></span>${t('Stopped')}</span>`;
          const url = appUrl(a);
          return `<div class="app-card"><div class="app-top">${appIcon(a)}<div style="min-width:0;flex:1"><b>${esc(a.title)}</b><small>${a.containers ? a.containers.length : 0} ${t('containers')}${a.webPort ? ' · ' + t('port') + ' ' + a.webPort : ''}${a.autoUpdate ? ' · ' + t('auto update') : ''}</small></div>${a.update ? `<span class="pill acc">${t('Update')}</span>` : st}</div>
            <div class="app-actions">
              ${url && a.state !== 'stopped' ? `<a class="btn sm primary" href="${esc(url)}" target="_blank" rel="noopener"><i data-i="external"></i>${t('Open')}</a>` : ''}
              ${a.state === 'stopped' ? `<button class="btn sm" data-a="start" data-n="${i}"><i data-i="play"></i>${t('Start')}</button>` : `<button class="btn sm" data-a="stop" data-n="${i}"><i data-i="stop"></i>${t('Stop')}</button>`}
              <button class="btn sm" data-a="restart" data-n="${i}" ${a.state === 'stopped' ? 'disabled' : ''}><i data-i="restart"></i></button>
              ${a.update ? `<button class="btn sm" data-a="update" data-n="${i}"><i data-i="download"></i>${t('Update')}</button>` : ''}
              <span class="spacer"></span><button class="icon-btn" data-m="${i}"><i data-i="more"></i></button>
            </div></div>`;
        }).join('')}</div>`);
        $$('[data-a]', body).forEach(b => b.onclick = () => busy(b, async () => {
          const a = apps[b.dataset.n];
          if (await runJob(api('apps/action', { name: a.name, action: b.dataset.a }))) App.reload();
        }));
        $$('[data-m]', body).forEach(b => b.onclick = () => this.appMenu(b, apps[b.dataset.m]));
        const ua = $('#updAll'); if (ua) ua.onclick = () => busy(ua, async () => { const js = await api('apps/updates', {}); Jobs.show(); for (const j of js) await Jobs.watch(j); toast(t('Apps updated')); App.reload(); });
      }
    } else {
      render(body, cs.length ? `<div class="card" style="padding:8px 20px"><div class="table-wrap"><table class="table"><thead><tr><th>${t('Container')}</th><th>${t('Image')}</th><th>${t('Status')}</th><th>${t('Ports')}</th><th></th></tr></thead><tbody>
        ${cs.map((c, i) => `<tr><td><div class="row"><span class="dot ${c.state === 'running' ? 'good' : c.state === 'restarting' ? 'warn' : ''}"></span><b>${esc(c.name)}</b></div>${c.project && !own.has(c.project) ? `<div class="dim small">${t('not made here')}: ${esc(c.project)}</div>` : ''}</td>
        <td class="muted small mono">${esc(c.image)}</td><td class="small">${esc(c.status)}</td>
        <td class="small">${(c.ports || []).map(p => { const hp = p.split(':')[0]; return p.endsWith('/tcp') ? `<a href="${location.protocol}//${location.hostname}:${hp}" target="_blank">${esc(p)}</a>` : esc(p); }).join('<br>') || '<span class="dim">-</span>'}</td>
        <td class="r"><button class="icon-btn" data-c="${i}"><i data-i="more"></i></button></td></tr>`).join('')}</tbody></table></div></div>` : emptyState('layers', t('No containers'), t('Containers from your apps show up here.')));
      $$('[data-c]', body).forEach(b => b.onclick = () => {
        const c = cs[b.dataset.c];
        const act = async a => { try { await api('containers/action', { id: c.id, action: a }); toast(t('Done')); App.reload(); } catch (e) { toast(e.message, 'bad'); } };
        popMenu(b, [
          c.state === 'running' ? { icon: 'stop', label: t('Stop'), run: () => act('stop') } : { icon: 'play', label: t('Start'), run: () => act('start') },
          { icon: 'restart', label: t('Restart'), run: () => act('restart') },
          { icon: 'logs', label: t('Logs'), run: () => showLogs(c.name, () => api('containers/logs?id=' + encodeURIComponent(c.id))) },
          '-',
          { icon: 'trash', label: t('Remove container'), danger: true, run: async () => { if (await confirmBox({ title: t('Remove container'), text: esc(c.name), ok: t('Remove'), danger: true })) act('remove'); } },
        ]);
      });
    }
    App.every(10000, async () => {
      if ($('#modalRoot').children.length || $('.pop-menu')) return;
      try { const a = await api('apps'); if (JSON.stringify(a) !== JSON.stringify(this.apps)) this.show(el); } catch (e) { }
    });
  },

  appMenu(btn, a) {
    popMenu(btn, [
      { icon: 'download', label: t('Update'), run: async () => { if (await runJob(api('apps/action', { name: a.name, action: 'update' }), t('App updated'))) App.reload(); } },
      { icon: 'clock', label: a.autoUpdate ? t('Stop updating automatically') : t('Update automatically (at night)'), run: async () => { await api('apps/autoupdate', { name: a.name, on: !a.autoUpdate }); toast(t('Saved')); App.reload(); } },
      { icon: 'logs', label: t('Logs'), run: () => showLogs(a.title, () => api('apps/action', { name: a.name, action: 'logs' })) },
      { icon: 'code', label: t('Edit settings (compose)'), run: () => editCompose(a) },
      { icon: 'folder', label: t('Share app folder'), run: () => Pages.shares.edit(null, a.dir) },
      '-',
      { icon: 'trash', label: t('Remove app'), danger: true, run: () => {
        const m = modal({
          title: t('Remove') + ' ' + a.title, icon: 'trash',
          body: `<p class="muted" style="margin-top:0">${t('The app is stopped and removed.')}</p>${sw('rmData', t('Also delete the app data'), t('Settings and database of this app. Your own files in shares are not touched.'), false)}`,
          foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn danger solid" id="rmOk">${t('Remove')}</button>`
        });
        m.$('#rmOk').onclick = () => busy(m.$('#rmOk'), async () => { const del = m.$('#rmData').checked; m.close(); if (await runJob(api('apps/action', { name: a.name, action: 'remove', deleteData: del }), t('App removed'))) App.reload(); });
      } },
    ]);
  }
};

function showLogs(title, load) {
  const m = modal({ title: t('Logs') + ': ' + title, icon: 'logs', size: 'xl', body: `<pre class="log" id="lgPre">${t('Loading...')}</pre>`, foot: `<button class="btn" id="lgRef"><i data-i="refresh"></i>${t('Refresh')}</button><button class="btn" data-close>${t('Close')}</button>` });
  const go = async () => { try { const r = await load(); const p = m.$('#lgPre'); p.textContent = r.log || t('(empty)'); p.scrollTop = p.scrollHeight; } catch (e) { m.$('#lgPre').textContent = e.message; } };
  m.$('#lgRef').onclick = go; go();
}

async function editCompose(a) {
  let r;
  try { r = await api('apps/compose?name=' + encodeURIComponent(a.name)); } catch (e) { toast(e.message, 'bad'); return; }
  const m = modal({
    title: a.title + ' · compose.yml', icon: 'code', size: 'xl',
    body: `<p class="muted" style="margin-top:0">${t('For advanced users. The app restarts with the new settings. A backup of the old file is kept.')}</p><textarea class="code" id="ceText" spellcheck="false">${esc(r.compose)}</textarea>`,
    foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="ceOk">${t('Save and apply')}</button>`
  });
  m.$('#ceText').onkeydown = e => { if (e.key === 'Tab') { e.preventDefault(); const ta = e.target, s = ta.selectionStart; ta.value = ta.value.slice(0, s) + '  ' + ta.value.slice(ta.selectionEnd); ta.selectionStart = ta.selectionEnd = s + 2; } };
  m.$('#ceOk').onclick = () => busy(m.$('#ceOk'), async () => {
    const job = await api('apps/compose', { name: a.name, compose: m.$('#ceText').value });
    m.close();
    if (await runJob(Promise.resolve(job), t('Saved'))) App.reload();
  });
}

async function customApp() {
  const path = await needAppsPath(); if (!path) return;
  const m = modal({
    title: t('Custom app'), icon: 'code', size: 'xl',
    body: `<p class="muted" style="margin-top:0">${t('Paste a Docker Compose file, like on Docker Hub or GitHub. Use ./data for files that should stay.')}</p>
      <div class="grid g2">${field(t('Name'), '<input type="text" id="cuName" placeholder="myapp" autocapitalize="off">')}${field(t('Web port (optional)'), '<input type="number" id="cuPort" placeholder="8080">', t('For the Open button'))}</div>
      ${field('compose.yml', `<textarea class="code" id="cuText" spellcheck="false">services:\n  app:\n    image: nginx:latest\n    ports:\n      - 8080:80\n    volumes:\n      - ./data:/usr/share/nginx/html\n    restart: unless-stopped\n</textarea>`)}`,
    foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="cuOk">${t('Install')}</button>`
  });
  m.$('#cuOk').onclick = () => busy(m.$('#cuOk'), async () => {
    const job = await api('apps/install', { template: 'custom', name: m.$('#cuName').value.trim(), compose: m.$('#cuText').value, webPort: +m.$('#cuPort').value || 0 });
    m.close(); location.hash = 'apps';
    if (await runJob(Promise.resolve(job), t('App installed'))) App.reload();
  });
}

Pages.store = {
  cat: 'All', q: '',
  async show(el) {
    App.actions(`<button class="btn" id="aCustom2"><i data-i="code"></i>${t('Custom app')}</button>`);
    $('#aCustom2').onclick = () => customApp();
    let cat, apps;
    try { [cat, apps] = await Promise.all([api('apps/catalog'), api('apps')]); } catch (e) { render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    this.catalog = cat; this.installed = apps;
    const cats = ['All', 'Popular', ...new Set(cat.map(c => c.category))];
    render(el, `<div class="row wrap" style="margin-bottom:14px"><div class="search" style="flex:1;max-width:380px"><i data-i="search"></i><input type="text" id="stQ" placeholder="${t('Search apps')}" value="${esc(this.q)}"></div></div>
      <div class="chips">${cats.map(c => `<button class="chip ${c === this.cat ? 'on' : ''}" data-c="${c}">${t(c)}</button>`).join('')}</div>
      <div class="apps-grid" id="stGrid"></div>`);
    $$('.chip', el).forEach(b => b.onclick = () => { this.cat = b.dataset.c; $$('.chip', el).forEach(x => x.classList.toggle('on', x === b)); this.grid(); });
    $('#stQ').oninput = e => { this.q = e.target.value; this.grid(); };
    this.grid();
  },
  grid() {
    const q = this.q.toLowerCase();
    const list = this.catalog.filter(c => (this.cat === 'All' || (this.cat === 'Popular' ? c.popular : c.category === this.cat)) &&
      (!q || (c.name + ' ' + c.desc + ' ' + c.descNL + ' ' + c.category).toLowerCase().includes(q)));
    const inst = new Set(this.installed.map(a => a.template));
    const g = $('#stGrid');
    render(g, list.length ? list.map(c => `<div class="app-card"><div class="app-top">${appIcon({ ...c, title: c.name })}<div style="flex:1;min-width:0"><b>${esc(c.name)}</b><small>${t(c.category)}</small></div>${inst.has(c.id) ? `<span class="pill good">${t('Installed')}</span>` : ''}</div>
      <div class="app-desc">${esc(LANG === 'nl' && c.descNL ? c.descNL : t(c.desc))}</div>
      <div class="app-actions"><button class="btn sm ${inst.has(c.id) ? '' : 'primary'}" data-id="${c.id}"><i data-i="download"></i>${inst.has(c.id) ? t('Install again') : t('Install')}</button></div></div>`).join('')
      : `<div class="muted" style="grid-column:1/-1">${t('No apps found.')}</div>`);
    $$('[data-id]', g).forEach(b => b.onclick = () => this.install(this.catalog.find(c => c.id === b.dataset.id)));
  },
  async install(c) {
    const path = await needAppsPath(); if (!path) return;
    let base = '/mnt';
    try {
      if (FEAT.disks) { const p = (await api('pools')).pools; if (p[0]) base = '/mnt/' + p[0].name; }
      else { const v = (await api('volumes')).volumes.find(x => !x.root && x.writable); if (v) base = v.path; }
    } catch (e) { }
    const used = new Set(this.installed.map(a => a.name));
    let name = c.id; for (let i = 2; used.has(name); i++) name = c.id + i;
    const guess = { MEDIA: base + '/media', DOWNLOADS: base + '/downloads', PHOTOS: base + '/photos', DATA: base + '/cloud', MUSIC: base + '/media/music', BOOKS: base + '/media/audiobooks', SYNC: base + '/sync', ROOT: base, DOCS: base + '/documents', SOURCE: base, PROJECTS: base + '/projects' };
    const vars = c.vars.filter(v => v.type !== 'secret');
    const rnd = () => Array.from(crypto.getRandomValues(new Uint8Array(9)), b => 'abcdefghjkmnpqrstuvwxyzACDEFGHJKLMNPQRSTUVWXYZ23456789'[b % 54]).join('');
    const m = modal({
      title: t('Install') + ' ' + c.name, icon: 'download', size: 'lg',
      body: `<div class="row" style="margin-bottom:16px">${appIcon({ ...c, title: c.name })}<div class="muted">${esc(LANG === 'nl' && c.descNL ? c.descNL : t(c.desc))}</div></div>
        ${field(t('Name'), `<input type="text" id="inName" value="${esc(name)}">`, t('Lowercase, used for the folder and containers'))}
        <div class="grid g2">${vars.map(v => field(t(v.label) + (v.optional ? ` <span class="dim">(${t('optional')})</span>` : ''),
          v.type === 'path' ? `<div class="input-row"><input type="text" data-v="${v.key}" value="${esc(v.default || guess[v.key] || '')}"><button class="btn" data-pick="${v.key}"><i data-i="folder"></i></button></div>`
            : `<input type="${v.type === 'port' ? 'number' : 'text'}" data-v="${v.key}" value="${esc(v.default || (v.type === 'password' ? rnd() : ''))}" ${v.type === 'password' ? 'class="mono"' : ''}>`, v.help ? t(v.help) : '')).join('')}</div>
        ${c.vars.some(v => v.type === 'secret') ? `<div class="alert info"><i data-i="lock"></i><div>${t('Passwords and keys for this app are made for you.')}</div></div>` : ''}
        <div class="muted small">${t('App data goes to')} <span class="mono">${esc(path)}/&lt;${t('name')}&gt;</span></div>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="inOk"><i data-i="download"></i>${t('Install')}</button>`
    });
    m.$$('[data-pick]').forEach(b => b.onclick = () => { const inp = m.$(`[data-v="${b.dataset.pick}"]`); pickFolder(inp.value, p => inp.value = p); });
    m.$('#inOk').onclick = () => busy(m.$('#inOk'), async () => {
      const v = {}; m.$$('[data-v]').forEach(i => v[i.dataset.v] = i.value.trim());
      const job = await api('apps/install', { template: c.id, name: m.$('#inName').value.trim(), vars: v });
      m.close(); location.hash = 'apps';
      if (await runJob(Promise.resolve(job), c.name + ' ' + t('is installed'))) App.reload();
    });
  }
};
