// File manager: browse, upload, download, move, share links (also over the internet via a tunnel). Everything under /mnt.

const fileIcon = e => e.dir ? 'folder' : /\.(jpe?g|png|gif|webp|heic|bmp|svg)$/i.test(e.name) ? 'camera' : /\.(mp4|mkv|avi|mov|webm|mp3|flac|wav|m4a|ogg)$/i.test(e.name) ? 'play' : /\.(zip|rar|7z|tar|gz|iso)$/i.test(e.name) ? 'box' : 'logs';
const canEdit = (n, size) => size < 2e6 && (/\.(txt|log|md|json|csv|ya?ml|conf|cfg|ini|env|toml|xml|properties|sh|py|js|css|html?|php|lua|rules|list)$/i.test(n) || /^(\.env|[A-Za-z]+file|[^.]+)$/.test(n));
const canPreview = n => /\.(jpe?g|png|gif|webp|bmp|mp4|webm|mp3|wav|ogg|m4a|pdf|txt|log|md|json|csv)$/i.test(n);
const isPic = n => /\.(jpe?g|png|gif|webp|bmp)$/i.test(n);
const thumbUrl = p => '/api/files/thumb?path=' + encodeURIComponent(p);
const dlUrl = (p, inline) => '/api/files/download?path=' + encodeURIComponent(p) + (inline ? '&inline=1' : '');

const download = p => { const a = document.createElement('a'); a.href = dlUrl(p); a.download = ''; document.body.appendChild(a); a.click(); a.remove(); };
// a picture that cannot be shown gets an icon
function noThumb(img) { const i = document.createElement('i'); i.className = 'dim'; i.dataset.i = 'camera'; img.replaceWith(i); hydrateIcons(i.parentNode); }
// uploads go on when you open another page, so their cards live outside the page
const Uploads = { n: 0 };
window.addEventListener('beforeunload', e => { if (Uploads.n) e.preventDefault(); });

Pages.files = {
  path: '/mnt', sel: new Set(), clip: null,
  async show(el) {
    const h = location.hash.split('/').slice(1).join('/');
    if (h) try { this.path = decodeURIComponent(h); } catch (e) { /* a damaged link: stay where we were */ }
    this.el = el;
    App.actions(`<button class="btn" id="fMk"><i data-i="plus"></i>${t('New folder')}</button>
      <label class="btn primary" style="cursor:pointer"><i data-i="upload"></i>${t('Upload')}<input type="file" id="fUp" multiple hidden></label>`);
    $('#fMk').onclick = () => this.mkdir();
    $('#fUp').onchange = e => { this.upload(e.target.files); e.target.value = ''; }; // empty again: the same file can be chosen twice
    await this.load();
  },
  async load() {
    const el = this.el, n = this.turn = (this.turn || 0) + 1;
    if (!el || !el.isConnected) return; // another page is open now
    let r;
    try { r = await api('files?path=' + encodeURIComponent(this.path)); }
    catch (e) { if (n !== this.turn) return; if (this.path !== '/mnt') { this.path = this.path.split('/').slice(0, -1).join('/') || '/mnt'; return this.load(); } render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    if (n !== this.turn || !el.isConnected) return; // a newer folder was opened meanwhile
    this.data = r; this.path = r.path; this.sel.clear();
    history.replaceState(null, '', this.hash(r.path));
    // at the top there are only pools and disks: nothing can be put next to them
    const top = FEAT.disks && r.path === '/mnt';
    $$('#fMk, label:has(#fUp)').forEach(b => { b.style.display = top ? 'none' : ''; });
    const path = crumbs(r.path, 'go', (x, i) => i === 0 ? t('All storage') : x);
    render(el, `<div class="row wrap files-top"><div class="crumbs" style="margin:0;font-size:14px">${path}</div><span class="spacer"></span>
        ${r.path !== '/mnt' ? `<span class="dim small">${fmtBytes(r.free)} ${t('free')}</span>` : ''}
        <div class="seg" id="fView"><button data-v="list" class="${this.view() === 'list' ? 'on' : ''}" title="${t('List')}"><i data-i="logs"></i></button><button data-v="grid" class="${this.view() === 'grid' ? 'on' : ''}" title="${t('Gallery')}"><i data-i="camera"></i></button></div></div>
      <div id="fBar" class="files-bar" hidden></div>
      <div class="card files-drop" id="fDrop" style="padding:6px 8px">
        ${r.entries.length ? (this.view() === 'grid' ? `<div class="files-grid">${r.entries.map((e, i) => `<div class="file-row tile" data-i="${i}">
          <div class="pic">${!e.dir && isPic(e.name) ? `<img loading="lazy" src="${thumbUrl(r.path + '/' + e.name)}" alt="" onerror="noThumb(this)">` : `<i data-i="${fileIcon(e)}" class="${e.dir ? 'ok-acc' : 'dim'}"></i>`}</div>
          <label class="file-chk"><input type="checkbox" data-c="${i}"><span></span></label>
          <button class="icon-btn" data-m="${i}"><i data-i="more"></i></button>
          <div class="tname" title="${esc(e.name)}">${esc(e.name)}</div></div>`).join('')}</div>`
          : `<div class="files-list">${r.entries.map((e, i) => `<div class="file-row" data-i="${i}">
          <label class="file-chk"><input type="checkbox" data-c="${i}"><span></span></label>
          ${!e.dir && isPic(e.name) ? `<img class="mini" loading="lazy" src="${thumbUrl(r.path + '/' + e.name)}" alt="" onerror="noThumb(this)">` : `<i data-i="${fileIcon(e)}" class="${e.dir ? 'ok-acc' : 'dim'}"></i>`}
          <div class="file-name"><b>${esc(e.name)}${e.gone ? ` <span class="pill bad">${t('Not connected')}</span>` : ''}</b><small>${e.dir ? '' : fmtBytes(e.size) + ' · '}${fmtDate(e.modified)}</small></div>
          <button class="icon-btn" data-m="${i}"><i data-i="more"></i></button></div>`).join('')}</div>`)
        : emptyState('folder', r.path === '/mnt' ? t('No storage yet') : t('This folder is empty'), r.path === '/mnt' ? t('Create a pool or connect a disk first.') : t('Drop files here or press Upload.'))}
      </div>
      `);
    $$('[data-go]', el).forEach(a => a.onclick = () => this.go(a.dataset.go));
    $$('#fView [data-v]', el).forEach(b => b.onclick = () => { localStorage.setItem('filesView', b.dataset.v); this.load(); });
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
    // what changes on the NAS (from a computer, an app) shows up here by itself
    App.every(4000, async () => {
      if (this.sel.size || this.clip || $('#modalRoot').children.length || $('.pop-menu') || !el.isConnected) return;
      try {
        const x = await api('files?path=' + encodeURIComponent(this.path));
        if (x.path === this.data.path && JSON.stringify(x.entries) !== JSON.stringify(this.data.entries)) this.load();
      } catch (e) { }
    });
  },
  hash: p => '#files/' + encodeURIComponent(p).replace(/%2F/g, '/'),
  // the back button of the browser goes to the folder before
  go(p) { this.path = p; history.pushState(null, '', this.hash(p)); this.load(); },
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
      $('#bDl').onclick = () => sel.forEach((p, i) => setTimeout(() => download(p), i * 400));
      $('#bCut').onclick = () => { this.clip = { paths: sel, copy: false }; this.sel.clear(); this.load(); toast(t('Go to the folder and press Paste here')); };
      $('#bCopy').onclick = () => { this.clip = { paths: sel, copy: true }; this.sel.clear(); this.load(); toast(t('Go to the folder and press Paste here')); };
      $('#bDel').onclick = () => this.del(sel);
    }
    if (this.clip) {
      $('#bPaste').onclick = () => busy($('#bPaste'), async () => { const c = this.clip; const job = await api('files/move', { paths: c.paths, dest: this.path, copy: c.copy }); this.clip = null; await runJob(Promise.resolve(job), t('Done')); this.load(); });
      $('#bClr').onclick = () => { this.clip = null; this.bar(); };
    }
  },
  menu(btn, e) {
    const p = this.full(e.name);
    popMenu(btn, [
      !e.dir && canPreview(e.name) ? { icon: 'eye', label: t('Open'), run: () => this.open(e) } : null,
      !e.dir && canEdit(e.name, e.size) ? { icon: 'code', label: t('Edit'), run: () => this.editText(e) } : null,
      { icon: 'download', label: e.dir ? t('Download as zip') : t('Download'), run: () => download(p) },
      { icon: 'external', label: t('Share link'), run: () => this.makeLink(p) },
      { icon: 'edit', label: t('Rename'), run: () => this.rename(e) },
      { icon: 'logout', label: t('Move'), run: () => { this.clip = { paths: [p], copy: false }; this.bar(); toast(t('Go to the folder and press Paste here')); } },
      { icon: 'copy', label: t('Copy'), run: () => { this.clip = { paths: [p], copy: true }; this.bar(); toast(t('Go to the folder and press Paste here')); } },
      '-',
      { icon: 'trash', label: t('Delete'), danger: true, run: () => this.del([p]) },
    ]);
  },
  async editText(e) {
    const p = this.full(e.name);
    let txt;
    try { const r = await fetch(dlUrl(p, true), { headers: { 'X-Nas': '1' } }); if (!r.ok) throw new Error(r.statusText); txt = await r.text(); } catch (x) { toast(x.message, 'bad'); return; }
    // saving something that is not text would damage it
    if (/[\u0000\ufffd]/.test(txt)) { toast(t('This is not a text file'), 'bad'); return; }
    const crlf = txt.includes('\r\n'); // keep the line ends of Windows
    const m = modal({ title: e.name, icon: 'code', size: 'xl',
      body: `<div class="dim small mono" style="margin-bottom:8px">${esc(p)}</div><textarea class="code" id="feText" spellcheck="false" style="min-height:55vh">
${esc(txt)}</textarea>
        <p class="muted small">${t('Tip: restart the app after you change its config file.')}</p>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="feOk">${t('Save')}</button>` });
    const ta = m.$('#feText');
    ta.onkeydown = ev => { if (ev.key === 'Tab') { ev.preventDefault(); const s = ta.selectionStart; ta.value = ta.value.slice(0, s) + '  ' + ta.value.slice(ta.selectionEnd); ta.selectionStart = ta.selectionEnd = s + 2; } if ((ev.ctrlKey || ev.metaKey) && ev.key === 's') { ev.preventDefault(); m.$('#feOk').click(); } };
    m.$('#feOk').onclick = () => busy(m.$('#feOk'), async () => { await api('files/save', { path: p, content: crlf ? ta.value.replace(/\n/g, '\r\n') : ta.value }); toast(t('Saved')); m.close(); this.load(); });
  },
  view() { return localStorage.getItem('filesView') || 'list'; },
  open(e) {
    const p = this.full(e.name);
    if (isPic(e.name)) return this.viewer(e);
    if (!canPreview(e.name)) { if (canEdit(e.name, e.size)) return this.editText(e); download(p); return; }
    const u = dlUrl(p, true);
    let body;
    if (/\.(jpe?g|png|gif|webp|bmp)$/i.test(e.name)) body = `<img src="${u}" style="max-width:100%;max-height:70vh;display:block;margin:auto;border-radius:8px">`;
    else if (/\.(mp4|webm)$/i.test(e.name)) body = `<video src="${u}" controls autoplay style="width:100%;max-height:70vh;border-radius:8px"></video>`;
    else if (/\.(mp3|wav|ogg|m4a)$/i.test(e.name)) body = `<audio src="${u}" controls autoplay style="width:100%"></audio>`;
    else if (/\.pdf$/i.test(e.name)) body = `<iframe src="${u}" style="width:100%;height:70vh;border:0;border-radius:8px;background:#fff"></iframe>`;
    else body = `<pre class="log" id="pvText">${t('Loading...')}</pre>`;
    const m = modal({ title: e.name, icon: fileIcon(e), size: 'xl', body, foot: `<a class="btn" href="${dlUrl(p)}"><i data-i="download"></i>${t('Download')}</a><button class="btn" data-close>${t('Close')}</button>` });
    const pre = m.$('#pvText');
    // only the first part: a log file can be many gigabytes
    const max = 500000;
    if (pre) fetch(u, { headers: { Range: `bytes=0-${max - 1}` } }).then(async r => { if (r.status === 416) { pre.textContent = ''; return; } if (!r.ok) throw new Error(t('Could not load')); pre.textContent = await r.text() + (e.size > max ? '\n…' : ''); }).catch(x => { pre.textContent = x.message; });
  },
  // photo viewer: arrow keys or buttons go to the next and previous picture in this folder
  viewer(e) {
    const pics = this.data.entries.filter(x => !x.dir && isPic(x.name));
    let i = Math.max(0, pics.findIndex(x => x.name === e.name));
    const m = modal({ title: e.name, icon: 'camera', size: 'xl',
      body: `<div class="viewer"><button class="icon-btn nav" id="vwPrev"><i data-i="chevron" style="transform:rotate(180deg)"></i></button><img id="vwImg" alt=""><button class="icon-btn nav" id="vwNext"><i data-i="chevron"></i></button></div><div class="dim small" id="vwInfo" style="text-align:center;margin-top:8px"></div>`,
      foot: `<a class="btn" id="vwDl"><i data-i="download"></i>${t('Download')}</a><button class="btn" data-close>${t('Close')}</button>` });
    const show = () => {
      const x = pics[i], p = this.full(x.name);
      m.$('#vwImg').src = dlUrl(p, true);
      m.$('.modal-head h2').textContent = x.name;
      m.$('#vwInfo').textContent = `${i + 1} / ${pics.length} · ${fmtBytes(x.size)} · ${fmtDate(x.modified)}`;
      m.$('#vwDl').href = dlUrl(p);
      m.$('#vwPrev').style.visibility = i > 0 ? '' : 'hidden';
      m.$('#vwNext').style.visibility = i < pics.length - 1 ? '' : 'hidden';
    };
    const step = d => { if (pics[i + d]) { i += d; show(); } };
    m.$('#vwPrev').onclick = () => step(-1); m.$('#vwNext').onclick = () => step(1);
    const key = ev => { if (!document.body.contains(m.$('#vwImg'))) { document.removeEventListener('keydown', key); return; } if (ev.key === 'ArrowLeft') step(-1); if (ev.key === 'ArrowRight') step(1); };
    document.addEventListener('keydown', key);
    let sx = null; m.$('#vwImg').ontouchstart = ev => sx = ev.touches[0].clientX; m.$('#vwImg').ontouchend = ev => { if (sx !== null) { const d = ev.changedTouches[0].clientX - sx; if (Math.abs(d) > 50) step(d < 0 ? 1 : -1); sx = null; } };
    show();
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
    if (!(await confirmBox({ title: t('Delete'), text: (names.length === 1 ? '<b>' + esc(names[0]) + '</b>' : names.length + ' ' + t('items')) + '<br>' + t('Files in a shared folder with a recycle bin go to the recycle bin first. Other files are deleted for good.'), ok: t('Delete'), danger: true }))) return;
    try {
      let r;
      try { r = await api('files/delete', { paths }); }
      catch (e) {
        if (e.status !== 409 || !e.data || !e.data.datasets) throw e;
        // a dataset (for example of a deleted VM) cannot go to the recycle bin
        if (!(await confirmBox({ title: t('Delete datasets'), text: '<b>' + e.data.datasets.map(esc).join('<br>') + '</b><br>' + t('These folders are datasets. They do not go to the recycle bin: they and their snapshots are deleted for good.'), ok: t('Delete forever'), danger: true }))) return;
        r = await api('files/delete', { paths, datasets: true });
      }
      toast(r && r.recycled ? t('Moved to the recycle bin') : t('Deleted')); this.load();
    } catch (e) { toast(e.message, 'bad'); this.load(); }
  },
  async upload(list) {
    if (this.path === '/mnt') { toast(t('Open a pool or disk first'), 'bad'); return; }
    const files = [...list].map(x => x.f ? x : { f: x, rel: x.webkitRelativePath || x.name }); if (!files.length) return;
    const dir = this.path;
    const have = new Set(this.data.entries.map(e => e.name));
    const same = files.filter(x => have.has(x.rel.split('/')[0])).map(x => x.rel.split('/')[0]).filter((x, i, a) => a.indexOf(x) === i);
    if (same.length && !(await confirmBox({ title: t('Replace files'), text: '<b>' + same.slice(0, 5).map(esc).join('<br>') + '</b>' + (same.length > 5 ? '<br>' + tf('And {x} more.', same.length - 5) : '') + '<br>' + t('These names already exist here. Files with the same name are replaced.'), ok: t('Replace'), danger: true }))) return;
    const total = files.reduce((a, x) => a + x.f.size, 0);
    const fd = new FormData();
    files.forEach(x => fd.append('f', x.f, x.rel));
    const xhr = new XMLHttpRequest();
    let wrap = $('#uploads');
    if (!wrap) { wrap = document.createElement('div'); wrap.id = 'uploads'; document.body.appendChild(wrap); }
    const box = document.createElement('div');
    wrap.appendChild(box);
    render(box, `<div class="card upload-card"><div class="row"><i data-i="upload"></i><b>${files.length} ${t(files.length === 1 ? 'file' : 'files')}</b><span class="dim small">${fmtBytes(total)}</span><span class="spacer"></span><span data-pct>0%</span><button class="btn sm ghost" data-stop>${t('Stop')}</button></div><div class="bar mt"><div data-bar style="width:0"></div></div></div>`);
    $('[data-stop]', box).onclick = () => xhr.abort();
    xhr.upload.onprogress = ev => { if (ev.lengthComputable) { const p = ev.loaded / ev.total * 100; $('[data-bar]', box).style.width = p + '%'; $('[data-pct]', box).textContent = p.toFixed(0) + '%'; } };
    Uploads.n++;
    const done = msg => { Uploads.n--; box.remove(); if (msg) toast(msg, 'bad'); if (this.path === dir) this.load(); };
    xhr.onload = () => { if (xhr.status === 200) { toast(t('Uploaded')); done(); } else { let m = xhr.statusText; try { m = JSON.parse(xhr.responseText).error; } catch (e) { } done(tErr(m)); } };
    xhr.onerror = () => done(t('Upload stopped'));
    xhr.onabort = () => done(t('Upload stopped'));
    xhr.open('POST', '/api/files/upload?path=' + encodeURIComponent(dir));
    xhr.setRequestHeader('X-Nas', '1');
    xhr.send(fd);
  },
  async online() {
    try { return await api('files/online'); } catch (e) { return { on: false, status: 'off' }; }
  },
  // the link to send: over the internet when the tunnel is on, else the local address
  linkFor(o, token) { return (o.status === 'online' && o.url ? o.url : location.origin) + '/s/' + token; },
  netNote(o, many) {
    if (o.status === 'online') return `<div class="alert good mt"><i data-i="globe"></i><div>${t(many ? 'These links work from anywhere on the internet.' : 'This link works from anywhere on the internet.')}${o.own ? '' : ' ' + t('The internet address changes when the NAS restarts. Then copy the link again here.')}</div></div>`;
    if (o.on) return `<div class="alert warn mt"><i data-i="alert"></i><div>${o.status === 'error' ? esc(tErr(o.error || '')) : t('Connecting...')}</div></div>`;
    return `<div class="alert info mt"><i data-i="info"></i><div class="grow">${t(many ? 'These links only work in your own network.' : 'This link only works in your own network.')}</div><button class="btn sm" data-net>${t('Share over the internet')}</button></div>`;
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
      const o = await this.online();
      const url = this.linkFor(o, l.token);
      render(m.$('#lkOut'), `<div class="alert good"><i data-i="check"></i><div class="grow"><div class="copy mono" style="word-break:break-all">${esc(url)}</div><small class="dim">${t('Click to copy.')}</small></div></div>${this.netNote(o)}`);
      const nb = m.$('[data-net]'); if (nb) nb.onclick = () => { m.close(); this.netSettings(); };
      m.$('#lkOk').hidden = true;
      copyText(url);
    });
  },
  async netSettings(onClose) {
    const o = await this.online();
    const m = modal({ title: t('Share over the internet'), icon: 'globe', size: 'lg', onClose,
      body: `<p class="muted" style="margin-top:0">${t('Share links then also work outside your home. Orbit uses a free Cloudflare tunnel for this: no router settings needed, and only the share links can be reached. The Orbit web page itself stays private.')}</p>
        <label class="switch"><input type="checkbox" id="onOn" ${o.on ? 'checked' : ''}><span class="sw"></span><span class="lbl"><b>${t('Share links work from the internet')}</b></span></label>
        ${field(t('Address'), `<select id="onMode"><option value="quick">${t('Quick: free, no account, the address changes after a restart')}</option><option value="own" ${o.own ? 'selected' : ''}>${t('Own domain: a fixed address with your Cloudflare tunnel')}</option></select>`)}
        <div id="onOwn" ${o.own ? '' : 'hidden'}>
          <div class="alert info"><i data-i="info"></i><div>${t('In Cloudflare Zero Trust make a tunnel, then add a public hostname (for example files.yourdomain.com) with service http://localhost:8790. Paste the tunnel token here.')}</div></div>
          ${field(t('Tunnel token'), `<input type="password" id="onTok" placeholder="${o.own ? t('Saved. Leave empty to keep it.') : 'eyJh...'}" autocomplete="off">`)}
          ${field(t('Web address'), `<input type="text" id="onHost" value="${esc(o.host || '')}" placeholder="files.yourdomain.com">`)}
        </div>
        <div id="onStat"></div>`,
      foot: `<button class="btn" data-close>${t('Close')}</button><button class="btn primary" id="onSave">${t('Save')}</button>` });
    m.$('#onMode').onchange = () => { m.$('#onOwn').hidden = m.$('#onMode').value !== 'own'; };
    let timer;
    const show = s => {
      const txt = !s.on ? '' : s.status === 'online' ? `<div class="alert good mt"><i data-i="check"></i><div>${t('Online at')} <b class="mono">${esc(s.url)}</b></div></div>`
        : s.status === 'error' ? `<div class="alert bad mt"><i data-i="alert"></i><div>${esc(tErr(s.error || ''))}</div></div>`
        : `<div class="alert info mt"><i data-i="clock"></i><div>${t('Connecting... The first time Orbit downloads the tunnel program, this can take a minute.')}</div></div>`;
      render(m.$('#onStat'), txt);
      clearTimeout(timer);
      if (s.on && s.status !== 'online' && document.body.contains(m.$('#onStat'))) timer = setTimeout(async () => show(await this.online()), 2000);
    };
    show(o);
    m.$('#onSave').onclick = () => busy(m.$('#onSave'), async () => {
      const own = m.$('#onMode').value === 'own';
      const s = await api('files/online', { on: m.$('#onOn').checked, own, token: own ? m.$('#onTok').value : null, host: own ? m.$('#onHost').value : '' });
      toast(t('Saved')); show(s);
    });
  },
};
