// Clean up: see what takes space, and find double files. Two simple tabs.

Pages.cleanup = {
  tab: 'space', at: '',
  async show(el) {
    // Space used and Double files are tabs of Files
    this.tab = App.page === 'dups' ? 'dups' : 'space';
    render(el, `<div id="clBody"><div class="spinner sm"></div></div>`);
    if (this.tab === 'space') await this.space(); else await this.dups();
  },

  // the scan runs as a task; afterwards the page reloads by itself
  // ask where to look first: all storage or one folder
  scan(what) {
    const m = modal({ title: what === 'dups' ? t('Find double files') : t('Measure space'), icon: what === 'dups' ? 'copy' : 'pool',
      body: `${field(t('Where'), `<select id="clWhere"><option value="">${t('All storage')}</option><option value="pick">${t('Choose a folder...')}</option></select>`)}
        <div id="clPickBox" hidden>${field(t('Folder'), `<div class="input-row"><input type="text" id="clPath" placeholder="/mnt/..."><button class="btn" id="clPick"><i data-i="folder"></i></button></div>`)}</div>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="clStart"><i data-i="search"></i>${t('Start')}</button>` });
    m.$('#clWhere').onchange = () => { m.$('#clPickBox').hidden = m.$('#clWhere').value !== 'pick'; if (!m.$('#clPickBox').hidden) pickFolder(m.$('#clPath').value || '/mnt', p => m.$('#clPath').value = p); };
    m.$('#clPick').onclick = () => pickFolder(m.$('#clPath').value || '/mnt', p => m.$('#clPath').value = p);
    m.$('#clStart').onclick = async () => {
      const path = m.$('#clWhere').value === 'pick' ? m.$('#clPath').value.trim() : '';
      if (m.$('#clWhere').value === 'pick' && !path) { toast(t('Choose a folder'), 'bad'); return; }
      m.close();
      this.at = '';
      if (await runJob(api(what + '/scan', { path }), t('Done'))) App.reload();
    };
  },

  async space() {
    const box = $('#clBody');
    const r = await api('space' + (this.at ? '?path=' + encodeURIComponent(this.at) : ''));
    if (!box.isConnected) return;
    App.actions(r.time ? `<button class="btn" id="clAgain"><i data-i="refresh"></i>${t('Measure again')}</button>` : '');
    if ($('#clAgain')) $('#clAgain').onclick = () => this.scan('space');
    if (!r.time) {
      render(box, emptyState('pool', t('What takes up your space?'), t('Orbit measures all folders and shows the biggest first. This can take a few minutes with a lot of files.'), `<button class="btn primary" id="clGo" ${r.busy ? 'disabled' : ''}><i data-i="search"></i>${r.busy ? t('Measuring...') : t('Measure now')}</button>`));
      $('#clGo').onclick = () => this.scan('space');
      return;
    }
    const parts = r.path.slice(r.root.length).split('/').filter(Boolean);
    const crumbs = [`<a data-to="">${r.root === '/mnt' ? t('All storage') : esc(r.root.replace(/^\/mnt\//, ''))}</a>`].concat(parts.map((x, i) => `<a data-to="${esc(r.root + '/' + parts.slice(0, i + 1).join('/'))}">${esc(x)}</a>`)).join('<span class="dim"> / </span>');
    const max = r.items.length ? r.items[0].size : 1;
    render(box, `<div class="row wrap files-top"><div class="crumbs" style="margin:0;font-size:14px">${crumbs}</div><span class="spacer"></span><span class="dim small">${fmtBytes(r.total)} · ${t('measured')} ${ago(r.time)}</span></div>
      <div class="card" style="padding:6px 8px">${r.items.length ? r.items.map(x => `<div class="file-row space-row" ${x.dir ? `data-dir="${esc(x.name)}"` : ''}>
          <i data-i="${x.dir ? 'folder' : fileIcon(x)}" class="${x.dir ? 'ok-acc' : 'dim'}"></i>
          <div style="flex:1;min-width:0"><div class="row"><b style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${esc(x.name)}</b><span class="spacer"></span><b>${fmtBytes(x.size)}</b></div>
            <div class="bar sm" style="margin-top:6px"><div style="width:${Math.max(1, x.size / max * 100).toFixed(1)}%"></div></div>
            <small class="dim">${x.dir ? `${x.files} ${t(x.files === 1 ? 'file' : 'files')} · ` : ''}${r.total ? Math.round(x.size / r.total * 100) : 0}%</small></div>
          ${x.dir ? '<i data-i="chevron" class="dim"></i>' : ''}</div>`).join('') : `<div class="muted" style="padding:16px">${t('This folder is empty')}</div>`}
        ${r.rest ? `<div class="muted small" style="padding:8px 10px">${tf('And smaller items: {x}', fmtBytes(r.rest))}</div>` : ''}</div>
      <div class="row mt"><a class="btn" href="#files/${encodeURIComponent(r.path)}"><i data-i="folder"></i>${t('Open in Files')}</a></div>`);
    $$('[data-to]', box).forEach(a => a.onclick = () => { this.at = a.dataset.to; this.space(); });
    $$('[data-dir]', box).forEach(d => d.onclick = () => { this.at = r.path + '/' + d.dataset.dir; this.space(); });
  },

  async dups() {
    const box = $('#clBody');
    const r = await api('dups');
    if (!box.isConnected) return;
    App.actions(r.time ? `<button class="btn" id="clAgain"><i data-i="refresh"></i>${t('Search again')}</button>` : '');
    if ($('#clAgain')) $('#clAgain').onclick = () => this.scan('dups');
    if (!r.time) {
      render(box, emptyState('copy', t('Find double files'), t('Orbit looks for files that are on your NAS more than once (1 MB and bigger), so you can remove the extra copies. App data and the recycle bin are skipped.'), `<button class="btn primary" id="clGo" ${r.busy ? 'disabled' : ''}><i data-i="search"></i>${r.busy ? t('Searching...') : t('Search now')}</button>`));
      $('#clGo').onclick = () => this.scan('dups');
      return;
    }
    if (!r.groups.length) {
      render(box, emptyState('check', t('No double files'), tf('Orbit checked {x} files and found no copies.', r.files)));
      return;
    }
    const sel = new Set();
    const short = p => p.replace(/^\/mnt\//, '');
    render(box, `<div class="alert info"><i data-i="info"></i><div class="grow"><b>${tf('{x} can be freed', fmtBytes(r.wasted))}</b><div class="small">${tf(r.total === 1 ? '{x} file has one or more copies. Tick the copies you do not need. One copy always stays.' : '{x} files have one or more copies. Tick the copies you do not need. One copy always stays.', r.total)}</div></div>
        <button class="btn sm" id="dpAuto">${t('Tick all copies, keep the oldest')}</button></div>
      <div class="card files-bar" id="dpBar" hidden><b id="dpCount"></b><span class="spacer"></span><button class="btn sm danger" id="dpDel"><i data-i="trash"></i>${t('Delete ticked copies')}</button></div>
      <div class="stack">${r.groups.map(g => `<div class="card dup-group">
        <div class="row"><i data-i="${fileIcon({ name: g.files[0].path })}" class="dim"></i><b style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${esc(g.files[0].path.split('/').pop())}</b><span class="spacer"></span><span class="dim small" style="white-space:nowrap">${g.files.length} × ${fmtBytes(g.size)}</span></div>
        ${g.files.map((f, i) => `<label class="dup-file"><span class="file-chk"><input type="checkbox" data-p="${esc(f.path)}" data-g="${g.id}"><span></span></span>
          <div style="min-width:0;flex:1"><span class="mono small" style="word-break:break-all">${esc(short(f.path))}</span><small class="dim" style="display:block">${fmtDate(f.modified)}${i === 0 ? ' · ' + t('oldest') : ''}</small></div></label>`).join('')}
      </div>`).join('')}</div>${r.total > r.groups.length ? `<div class="muted small mt">${tf('Showing the {x} biggest. Delete these first, then search again.', r.groups.length)}</div>` : ''}`);
    const size = {}; r.groups.forEach(g => g.files.forEach(f => size[f.path] = g.size));
    const bar = () => {
      $('#dpBar').hidden = !sel.size;
      let freed = 0; sel.forEach(p => freed += size[p]);
      $('#dpCount').textContent = tf('{x} copies ticked, frees {y}', sel.size, fmtBytes(freed));
      // never all files of one group
      r.groups.forEach(g => { const boxes = $$(`[data-g="${g.id}"]`, box); const left = boxes.filter(c => !c.checked); boxes.forEach(c => c.disabled = !c.checked && left.length === 1); });
    };
    $$('[data-p]', box).forEach(c => c.onchange = () => { c.checked ? sel.add(c.dataset.p) : sel.delete(c.dataset.p); bar(); });
    $('#dpAuto').onclick = () => { r.groups.forEach(g => g.files.slice(1).forEach(f => { sel.add(f.path); const c = $(`[data-p="${CSS.escape(f.path)}"]`, box); if (c) c.checked = true; })); bar(); };
    $('#dpDel').onclick = async () => {
      if (!(await confirmBox({ title: t('Delete ticked copies'), text: tf('{x} copies are deleted for good. The other copy of each file stays.', sel.size), ok: t('Delete'), danger: true }))) return;
      try { const res = await api('dups/delete', { paths: [...sel] }); toast(tf('{x} freed', fmtBytes(res.freed))); App.reload(); } catch (e) { toast(tErr(e.message), 'bad'); }
    };
  },
};

Pages.dups = { show(el) { return Pages.cleanup.show(el); } };
