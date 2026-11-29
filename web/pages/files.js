// File manager: browse, upload, download, move, share links. Everything under /mnt.

const fileIcon = e => e.dir ? 'folder' : /\.(jpe?g|png|gif|webp|heic|bmp|svg)$/i.test(e.name) ? 'camera' : /\.(mp4|mkv|avi|mov|webm|mp3|flac|wav|m4a|ogg)$/i.test(e.name) ? 'play' : /\.(zip|rar|7z|tar|gz|iso)$/i.test(e.name) ? 'box' : 'logs';
const canPreview = n => /\.(jpe?g|png|gif|webp|bmp|mp4|webm|mp3|wav|ogg|m4a|pdf|txt|log|md|json|csv)$/i.test(n);
const dlUrl = (p, inline) => '/api/files/download?path=' + encodeURIComponent(p) + (inline ? '&inline=1' : '');

Pages.files = {
  path: '/mnt', sel: new Set(), clip: null,
  async show(el) {
    const h = location.hash.split('/').slice(1).join('/');
    if (h) this.path = decodeURIComponent(h);
    App.actions(`<button class="btn" id="fLinks"><i data-i="external"></i>${t('Links')}</button>
      <button class="btn" id="fMk"><i data-i="plus"></i>${t('New folder')}</button>
      <label class="btn primary" style="cursor:pointer"><i data-i="upload"></i>${t('Upload')}<input type="file" id="fUp" multiple hidden></label>`);
    $('#fMk').onclick = () => this.mkdir();
    $('#fUp').onchange = e => this.upload(e.target.files);
    $('#fLinks').onclick = () => this.links();
    await this.load(el);
  },
  async load(el) {
    el = el || $('#page');
    let r;
    try { r = await api('files?path=' + encodeURIComponent(this.path)); }
    catch (e) { if (this.path !== '/mnt') { this.path = '/mnt'; return this.load(el); } render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    this.data = r; this.sel.clear();
    const parts = r.path.split('/').filter(Boolean);
    const crumbs = parts.map((x, i) => `<a data-go="/${parts.slice(0, i + 1).join('/')}">${esc(i === 0 ? t('All storage') : x)}</a>`).join('<span class="dim"> / </span>');
    render(el, `<div class="row wrap files-top"><div class="crumbs" style="margin:0;font-size:14px">${crumbs}</div><span class="spacer"></span>
        ${r.path !== '/mnt' ? `<span class="dim small">${fmtBytes(r.free)} ${t('free')}</span>` : ''}</div>
      <div id="fBar" class="files-bar" hidden></div>
      <div class="card files-drop" id="fDrop" style="padding:6px 8px">
        ${r.entries.length ? `<div class="files-list">${r.entries.map((e, i) => `<div class="file-row" data-i="${i}">
          <label class="file-chk"><input type="checkbox" data-c="${i}"><span></span></label>
          <i data-i="${fileIcon(e)}" class="${e.dir ? 'ok-acc' : 'dim'}"></i>
          <div class="file-name"><b>${esc(e.name)}</b><small>${e.dir ? '' : fmtBytes(e.size) + ' · '}${fmtDate(e.modified)}</small></div>
          <button class="icon-btn" data-m="${i}"><i data-i="more"></i></button></div>`).join('')}</div>`
        : emptyState('folder', r.path === '/mnt' ? t('No storage yet') : t('This folder is empty'), r.path === '/mnt' ? t('Create a pool or connect a disk first.') : t('Drop files here or press Upload.'))}
      </div>
      <div id="fProg"></div>`);
    $$('[data-go]', el).forEach(a => a.onclick = () => this.go(a.dataset.go));
    $$('.file-row', el).forEach(row => {
      const e = r.entries[row.dataset.i];
      row.onclick = ev => {
        if (ev.target.closest('.file-chk') || ev.target.closest('[data-m]')) return;
        if (e.dir) this.go(r.path + '/' + e.name); else this.open(e);
      };
    });
    $$('[data-c]', el).forEach(c => c.onchange = () => { const n = r.entries[c.dataset.c].name; c.checked ? this.sel.add(n) : this.sel.delete(n); this.bar(); });
    $$('[data-m]', el).forEach(b => b.onclick = () => this.menu(b, r.entries[b.dataset.m]));
    const drop = $('#fDrop');
    drop.ondragover = ev => { ev.preventDefault(); drop.classList.add('drag'); };
    drop.ondragleave = () => drop.classList.remove('drag');
    drop.ondrop = async ev => {
      ev.preventDefault(); drop.classList.remove('drag');
      if (r.path === '/mnt') return;
      const items = [...(ev.dataTransfer.items || [])].map(i => i.webkitGetAsEntry && i.webkitGetAsEntry()).filter(Boolean);
      if (!items.length) { if (ev.dataTransfer.files.length) this.upload(ev.dataTransfer.files); return; }
      // walk dropped folders so their files keep the folder path
      const out = [];
      const walk = async (e, pre) => {
        if (e.isFile) { const f = await new Promise((ok, no) => e.file(ok, no)); out.push({ f, rel: pre + f.name }); return; }
        const rd = e.createReader();
        for (;;) { const batch = await new Promise((ok, no) => rd.readEntries(ok, no)); if (!batch.length) break; for (const c of batch) await walk(c, pre + e.name + '/'); }
      };
      try { for (const e of items) await walk(e, ''); } catch (e) { toast(e.message, 'bad'); return; }
      this.upload(out);
    };
    this.bar();
  },
  go(p) { this.path = p; history.replaceState(null, '', '#files/' + encodeURIComponent(p)); this.load(); },
  full(n) { return this.path + '/' + n; },
  bar() {
    const b = $('#fBar'); if (!b) return;
    const n = this.sel.size;
    b.hidden = !n && !this.clip;
    render(b, `${n ? `<b>${n} ${t('selected')}</b>
      <button class="btn sm" id="bDl"><i data-i="download"></i>${t('Download')}</button>
      <button class="btn sm" id="bCut"><i data-i="logout"></i>${t('Move')}</button>
      <button class="btn sm" id="bCopy"><i data-i="copy"></i>${t('Copy')}</button>
      <button class="btn sm danger" id="bDel"><i data-i="trash"></i>${t('Delete')}</button>` : ''}
      ${this.clip ? `<span class="spacer"></span><span class="muted small">${this.clip.paths.length} ${t(this.clip.copy ? 'to copy' : 'to move')}</span>
        <button class="btn sm primary" id="bPaste"><i data-i="check"></i>${t('Paste here')}</button><button class="btn sm ghost" id="bClr">${t('Cancel')}</button>` : ''}`);
    const sel = [...this.sel].map(x => this.full(x));
    if (n) {
      $('#bDl').onclick = () => sel.forEach((p, i) => setTimeout(() => { const a = document.createElement('a'); a.href = dlUrl(p); a.download = ''; document.body.appendChild(a); a.click(); a.remove(); }, i * 400));
      $('#bCut').onclick = () => { this.clip = { paths: sel, copy: false }; this.sel.clear(); this.load(); toast(t('Go to the folder and press Paste here')); };
      $('#bCopy').onclick = () => { this.clip = { paths: sel, copy: true }; this.sel.clear(); this.load(); toast(t('Go to the folder and press Paste here')); };
      $('#bDel').onclick = () => this.del(sel);
    }
    if (this.clip) {
      $('#bPaste').onclick = () => busy($('#bPaste'), async () => { const c = this.clip; this.clip = null; if (await runJob(api('files/move', { paths: c.paths, dest: this.path, copy: c.copy }), t('Done'))) this.load(); else this.load(); });
      $('#bClr').onclick = () => { this.clip = null; this.bar(); };
    }
  },
  menu(btn, e) {
    const p = this.full(e.name);
    popMenu(btn, [
      !e.dir && canPreview(e.name) ? { icon: 'eye', label: t('Open'), run: () => this.open(e) } : null,
      { icon: 'download', label: e.dir ? t('Download as zip') : t('Download'), run: () => { location.href = dlUrl(p); } },
      { icon: 'external', label: t('Share link'), run: () => this.makeLink(p) },
      { icon: 'edit', label: t('Rename'), run: () => this.rename(e) },
      { icon: 'logout', label: t('Move'), run: () => { this.clip = { paths: [p], copy: false }; this.bar(); toast(t('Go to the folder and press Paste here')); } },
      { icon: 'copy', label: t('Copy'), run: () => { this.clip = { paths: [p], copy: true }; this.bar(); toast(t('Go to the folder and press Paste here')); } },
      '-',
      { icon: 'trash', label: t('Delete'), danger: true, run: () => this.del([p]) },
    ]);
  },
  open(e) {
    const p = this.full(e.name);
    if (!canPreview(e.name)) { location.href = dlUrl(p); return; }
    const u = dlUrl(p, true);
    let body;
    if (/\.(jpe?g|png|gif|webp|bmp)$/i.test(e.name)) body = `<img src="${u}" style="max-width:100%;max-height:70vh;display:block;margin:auto;border-radius:8px">`;
    else if (/\.(mp4|webm)$/i.test(e.name)) body = `<video src="${u}" controls autoplay style="width:100%;max-height:70vh;border-radius:8px"></video>`;
    else if (/\.(mp3|wav|ogg|m4a)$/i.test(e.name)) body = `<audio src="${u}" controls autoplay style="width:100%"></audio>`;
    else if (/\.pdf$/i.test(e.name)) body = `<iframe src="${u}" style="width:100%;height:70vh;border:0;border-radius:8px;background:#fff"></iframe>`;
    else body = `<pre class="log" id="pvText">${t('Loading...')}</pre>`;
    const m = modal({ title: e.name, icon: fileIcon(e), size: 'xl', body, foot: `<a class="btn" href="${dlUrl(p)}"><i data-i="download"></i>${t('Download')}</a><button class="btn" data-close>${t('Close')}</button>` });
    const pre = m.$('#pvText');
    if (pre) fetch(u).then(r => r.text()).then(tx => pre.textContent = tx.length > 500000 ? tx.slice(0, 500000) + '\n…' : tx);
  },
  mkdir() {
    if (this.path === '/mnt') { toast(t('Open a pool or disk first'), 'bad'); return; }
    const m = modal({ title: t('New folder'), icon: 'folder', body: field(t('Name'), '<input type="text" id="mkName">'), foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="mkOk">${t('Create')}</button>` });
    const go = () => busy(m.$('#mkOk'), async () => { await api('files/mkdir', { path: this.path, name: m.$('#mkName').value.trim() }); m.close(); this.load(); });
    m.$('#mkOk').onclick = go; m.$('#mkName').onkeydown = ev => { if (ev.key === 'Enter') go(); };
  },
  rename(e) {
    const m = modal({ title: t('Rename'), icon: 'edit', body: field(t('Name'), `<input type="text" id="rnName" value="${esc(e.name)}">`), foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="rnOk">${t('Save')}</button>` });
    const inp = m.$('#rnName'); setTimeout(() => { const d = e.dir ? -1 : e.name.lastIndexOf('.'); inp.setSelectionRange(0, d > 0 ? d : e.name.length); }, 40);
    const go = () => busy(m.$('#rnOk'), async () => { await api('files/rename', { path: this.full(e.name), name: inp.value.trim() }); m.close(); this.load(); });
    m.$('#rnOk').onclick = go; inp.onkeydown = ev => { if (ev.key === 'Enter') go(); };
  },
  async del(paths) {
    const names = paths.map(p => p.split('/').pop());
    if (!(await confirmBox({ title: t('Delete'), text: (names.length === 1 ? '<b>' + esc(names[0]) + '</b>' : names.length + ' ' + t('items')) + '<br>' + t('Deleted files cannot be brought back here. A recycle bin or snapshot can still have them.'), ok: t('Delete'), danger: true }))) return;
    try { await api('files/delete', { paths }); toast(t('Deleted')); this.load(); } catch (e) { toast(e.message, 'bad'); }
  },
  upload(list) {
    if (this.path === '/mnt') { toast(t('Open a pool or disk first'), 'bad'); return; }
    const files = [...list].map(x => x.f ? x : { f: x, rel: x.webkitRelativePath || x.name }); if (!files.length) return;
    const total = files.reduce((a, x) => a + x.f.size, 0);
    const fd = new FormData();
    files.forEach(x => fd.append('f', x.f, x.rel));
    const xhr = new XMLHttpRequest();
    const box = $('#fProg');
    render(box, `<div class="card upload-card"><div class="row"><i data-i="upload"></i><b>${files.length} ${t('files')}</b><span class="dim small">${fmtBytes(total)}</span><span class="spacer"></span><span id="upPct">0%</span><button class="btn sm ghost" id="upStop">${t('Stop')}</button></div><div class="bar mt"><div id="upBar" style="width:0"></div></div></div>`);
    $('#upStop').onclick = () => xhr.abort();
    xhr.upload.onprogress = ev => { if (ev.lengthComputable) { const p = ev.loaded / ev.total * 100; $('#upBar').style.width = p + '%'; $('#upPct').textContent = p.toFixed(0) + '%'; } };
    const done = msg => { box.innerHTML = ''; if (msg) toast(msg, 'bad'); this.load(); };
    xhr.onload = () => { if (xhr.status === 200) { toast(t('Uploaded')); done(); } else { let m = xhr.statusText; try { m = JSON.parse(xhr.responseText).error; } catch (e) { } done(tErr(m)); } };
    xhr.onerror = () => done(t('Upload stopped'));
    xhr.onabort = () => done(t('Upload stopped'));
    xhr.open('POST', '/api/files/upload?path=' + encodeURIComponent(this.path));
    xhr.setRequestHeader('X-Nas', '1');
    xhr.send(fd);
  },
  makeLink(p) {
    const m = modal({
      title: t('Share link'), icon: 'external',
      body: `<p class="muted" style="margin-top:0">${t('Anyone with the link can download this, without an account.')}</p>
        ${field(t('Valid for'), `<select id="lkDays"><option value="1">1 ${t('day')}</option><option value="7" selected>7 ${t('days')}</option><option value="30">30 ${t('days')}</option><option value="0">${t('Always')}</option></select>`)}
        <div id="lkOut"></div>`,
      foot: `<button class="btn" data-close>${t('Close')}</button><button class="btn primary" id="lkOk">${t('Make link')}</button>`
    });
    m.$('#lkOk').onclick = () => busy(m.$('#lkOk'), async () => {
      const l = await api('files/links', { path: p, days: +m.$('#lkDays').value });
      const url = location.origin + '/s/' + l.token;
      render(m.$('#lkOut'), `<div class="alert good"><i data-i="check"></i><div class="grow"><div class="copy mono" style="word-break:break-all">${esc(url)}</div><small class="dim">${t('Click to copy. Works for people in your network, or from outside if your NAS can be reached from the internet.')}</small></div></div>`);
      copyText(url);
    });
  },
  async links() {
    let ls = [];
    try { ls = await api('files/links'); } catch (e) { }
    const m = modal({ title: t('Share links'), icon: 'external', size: 'lg',
      body: ls.length ? ls.map((l, i) => `<div class="list-item"><div class="ic"><i data-i="external"></i></div><div class="main"><b>${esc(l.path.split('/').pop())}</b><small class="copy mono" data-copy="${esc(location.origin + '/s/' + l.token)}">${esc(location.origin)}/s/${esc(l.token.slice(0, 10))}…</small><small>${l.expires ? t('Valid until') + ' ' + fmtDate(l.expires) : t('Always valid')}</small></div><button class="icon-btn" data-x="${i}"><i data-i="trash"></i></button></div>`).join('')
        : emptyState('external', t('No share links'), t('Make one with the menu of a file or folder.')),
      foot: `<button class="btn" data-close>${t('Close')}</button>` });
    m.$$('[data-x]').forEach(b => b.onclick = () => busy(b, async () => { await api('files/links/delete', { token: ls[b.dataset.x].token }); m.close(); this.links(); }));
  },
};
