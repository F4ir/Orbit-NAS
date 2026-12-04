// Recycle bin: files deleted in shares, put them back or remove them for good.

Pages.recycle = {
  sel: new Set(),
  async show(el) {
    const r = await api('recycle');
    this.sel = new Set();
    const key = it => it.share + '|' + it.path;
    if (!el.isConnected) return;
    App.actions(`<button class="btn" id="rbSet"><i data-i="clock"></i>${t('Empty automatically')}</button>`);
    $('#rbSet').onclick = () => this.settings(r.days);
    if (!r.shares.length) {
      render(el, emptyState('trash', t('No recycle bin yet'), t('Turn on the recycle bin for a share (Sharing > Edit > More options). Files deleted from your computer then land here first.'), `<a class="btn" href="#shares"><i data-i="share"></i>${t('Shares')}</a>`));
      return;
    }
    const byShare = {};
    r.items.forEach(it => (byShare[it.share] = byShare[it.share] || []).push(it));
    render(el, `<p class="muted" style="margin-top:0">${t('Files deleted from a share land here first.')} ${r.days > 0 ? tf('They are removed for good after {x} days.', r.days) : t('They stay until you empty the bin.')}</p>
      <div class="card files-bar" id="rbBar" hidden><b id="rbCount"></b><span class="spacer"></span>
        <button class="btn sm primary" id="rbRestore"><i data-i="undo"></i>${t('Put back')}</button>
        <button class="btn sm danger" id="rbDel"><i data-i="trash"></i>${t('Delete for good')}</button></div>
      <div class="stack">${r.shares.map(s => {
        const list = byShare[s.name] || [];
        return `<div class="card">
          <div class="row wrap" style="margin-bottom:${list.length ? 10 : 0}px;row-gap:8px"><i data-i="share"></i><h3 style="margin:0">${esc(s.name)}</h3><span class="dim small" style="white-space:nowrap">${list.length} ${t(list.length === 1 ? 'item' : 'items')} · ${fmtBytes(s.size)}</span><span class="spacer"></span>
            ${list.length ? `<button class="btn sm ghost" data-all="${esc(s.name)}">${t('Select all')}</button><button class="btn sm" data-empty="${esc(s.name)}"><i data-i="trash"></i>${t('Empty')}</button>` : `<span class="muted small">${t('Empty')}</span>`}</div>
          ${list.slice(0, 500).map(it => `<div class="file-row" data-k="${esc(key(it))}">
            <label class="file-chk"><input type="checkbox" data-c="${esc(key(it))}"><span></span></label>
            <i data-i="${fileIcon({ name: it.name })}" class="dim"></i>
            <div style="min-width:0;flex:1"><b style="display:block;word-break:break-all">${esc(it.name)}</b><small class="dim" style="display:block">${esc(it.folder === '.' ? t('main folder') : it.folder)} · ${esc(it.user)} · ${fmtBytes(it.size)} · ${t('deleted')} ${ago(it.deleted)}</small></div>
            <button class="btn sm" data-one="${esc(key(it))}"><i data-i="undo"></i>${t('Put back')}</button></div>`).join('')}
          ${list.length > 500 ? `<div class="muted small mt">${tf('And {x} more.', list.length - 500)}</div>` : ''}</div>`;
      }).join('')}</div>`);
    const find = k => r.items.find(it => key(it) === k);
    const bar = () => { $('#rbBar').hidden = !this.sel.size; $('#rbCount').textContent = this.sel.size + ' ' + t('selected'); };
    $$('[data-c]', el).forEach(c => c.onchange = () => { c.checked ? this.sel.add(c.dataset.c) : this.sel.delete(c.dataset.c); bar(); });
    $$('[data-all]', el).forEach(b => b.onclick = () => { $$('[data-c]', el).forEach(c => { if (find(c.dataset.c).share === b.dataset.all) { c.checked = true; this.sel.add(c.dataset.c); } }); bar(); });
    const restore = async keys => {
      const items = keys.map(find).filter(Boolean).map(it => ({ share: it.share, path: it.path }));
      const res = await api('recycle/restore', { items });
      toast(tf('{x} put back', res.restored)); App.reload();
    };
    $$('[data-one]', el).forEach(b => b.onclick = () => busy(b, () => restore([b.dataset.one])));
    $('#rbRestore').onclick = () => busy($('#rbRestore'), () => restore([...this.sel]));
    $('#rbDel').onclick = async () => {
      if (!(await confirmBox({ title: t('Delete for good'), text: tf('{x} items are deleted for good. This cannot be undone.', this.sel.size), ok: t('Delete'), danger: true }))) return;
      try { await api('recycle/delete', { items: [...this.sel].map(find).map(it => ({ share: it.share, path: it.path })) }); toast(t('Deleted')); App.reload(); } catch (e) { toast(e.message, 'bad'); }
    };
    $$('[data-empty]', el).forEach(b => b.onclick = async () => {
      if (!(await confirmBox({ title: t('Empty recycle bin'), text: tf('Everything in the recycle bin of {x} is deleted for good. This cannot be undone.', '<b>' + esc(b.dataset.empty) + '</b>'), ok: t('Empty'), danger: true }))) return;
      try { await api('recycle/delete', { share: b.dataset.empty }); toast(t('Recycle bin emptied')); App.reload(); } catch (e) { toast(e.message, 'bad'); }
    });
  },
  settings(days) {
    const opts = [[7, '7 ' + t('days')], [14, '14 ' + t('days')], [30, '30 ' + t('days')], [90, '90 ' + t('days')], [365, '1 ' + t('year')], [-1, t('Never')]];
    const m = modal({ title: t('Empty automatically'), icon: 'clock',
      body: `<p class="muted" style="margin-top:0">${t('Files that are longer in the recycle bin than this are removed for good, so your disk does not fill up.')}</p>
        ${field(t('Keep deleted files for'), `<select id="rbDays">${opts.map(([v, l]) => `<option value="${v}" ${v === days ? 'selected' : ''}>${l}</option>`).join('')}</select>`)}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="rbOk">${t('Save')}</button>` });
    m.$('#rbOk').onclick = () => busy(m.$('#rbOk'), async () => { await api('recycle/settings', { days: +m.$('#rbDays').value }); toast(t('Saved')); m.close(); App.reload(); });
  },
};
