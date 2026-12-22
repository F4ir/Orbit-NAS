// ---------- dropdown menu helper ----------
function popMenu(btn, items) {
  $$('.pop-menu').forEach(m => m.remove());
  const m = document.createElement('div');
  m.className = 'pop-menu';
  m.innerHTML = items.filter(Boolean).map((it, i) => it === '-' ? '<hr>' :
    `<button data-k="${i}" class="${it.danger ? 'danger' : ''}" ${it.disabled ? 'disabled' : ''}><i data-i="${it.icon || 'chevron'}"></i>${esc(it.label)}</button>`).join('');
  document.body.appendChild(m);
  hydrateIcons(m);
  const r = btn.getBoundingClientRect();
  const w = m.offsetWidth, h = m.offsetHeight;
  m.style.left = Math.max(8, Math.min(window.innerWidth - w - 8, r.right - w)) + 'px';
  m.style.top = (r.bottom + h + 8 > window.innerHeight ? r.top - h - 6 : r.bottom + 6) + 'px';
  const list = items.filter(Boolean);
  $$('button', m).forEach(b => b.onclick = () => { m.remove(); list[b.dataset.k].run(); });
  setTimeout(() => document.addEventListener('mousedown', function off(e) { if (!m.contains(e.target)) { m.remove(); document.removeEventListener('mousedown', off); } }), 0);
}
(function () {
  const s = document.createElement('style');
  s.textContent = `.pop-menu{position:fixed;z-index:70;background:var(--panel2);border:1px solid var(--line2);border-radius:12px;padding:5px;min-width:200px;box-shadow:var(--shadow);animation:pop .12s}
  .pop-menu button{display:flex;gap:10px;align-items:center;width:100%;border:0;background:none;padding:8px 10px;border-radius:8px;cursor:pointer;text-align:left;color:var(--text)}
  .pop-menu button:hover{background:var(--menu-hover)}.pop-menu button.danger{color:var(--bad)}.pop-menu button:disabled{opacity:.4;cursor:default}
  .pop-menu button i{width:16px;height:16px;color:var(--muted)}.pop-menu button.danger i{color:var(--bad)}.pop-menu hr{border:0;border-top:1px solid var(--line2);margin:4px 2px}`;
  document.head.appendChild(s);
})();

const diskIcon = d => d.type === 'nvme' || d.type === 'ssd' ? 'memory' : 'disk';
const diskType = d => ({ hdd: 'HDD', ssd: 'SSD', nvme: 'NVMe', usb: 'USB', virtual: t('Virtual') }[d.type] || d.type);
function diskHealth(d) {
  const s = d.smart;
  if (!s) return '<span class="pill">-</span>';
  if (s.standby) return `<span class="pill"><span class="dot"></span>${t('Sleeping')}</span>`;
  if (!s.supported) return `<span class="pill">${t('No SMART')}</span>`;
  if (!s.passed) return `<span class="pill bad"><span class="dot bad"></span>${t('Failing')}</span>`;
  if (s.realloc > 0 || s.pending > 0 || s.uncorrect > 0) return `<span class="pill warn"><span class="dot warn"></span>${t('Warning')}</span>`;
  return `<span class="pill good"><span class="dot good"></span>${t('Good')}</span>`;
}
function diskUsage(d) {
  if (d.usage === 'system') return `<span class="pill acc">${t('System disk')}</span>`;
  if (d.usage === 'pool') return `<span class="pill acc"><i data-i="pool" style="width:13px;height:13px"></i>${esc(d.pool || 'ZFS')}</span>`;
  if (d.usage === 'mounted') return `<span class="pill acc"><i data-i="folder" style="width:13px;height:13px"></i>${esc(d.mount)}</span>`;
  if (d.fs) return `<span class="pill warn">${t('Unused')} (${esc(t(d.fs))})</span>`;
  return `<span class="pill">${t('Unused')}</span>`;
}

// capacity of one vdev
function vdevCap(type, sizes) {
  if (!sizes.length) return 0;
  const min = Math.min(...sizes);
  const n = sizes.length;
  switch (type) {
    case 'stripe': return sizes.reduce((a, b) => a + b, 0);
    case 'mirror': return min;
    case 'raidz1': return (n - 1) * min;
    case 'raidz2': return (n - 2) * min;
    case 'raidz3': return (n - 3) * min;
  }
  return 0;
}
const LAYOUTS = [
  { id: 'stripe', min: 1, name: 'Stripe', d1: 'Single disk', desc: 'All space, no protection. One broken disk = data lost.', lose: 0 },
  { id: 'mirror', min: 2, name: 'Mirror', desc: 'Every disk holds the same data. Very safe, fast.', lose: n => n - 1 },
  { id: 'raidz1', min: 3, name: 'RAIDZ1', desc: 'Like RAID 5. One disk may break.', lose: 1 },
  { id: 'raidz2', min: 4, name: 'RAIDZ2', desc: 'Like RAID 6. Two disks may break.', lose: 2 },
  { id: 'raidz3', min: 5, name: 'RAIDZ3', desc: 'Three disks may break. For big arrays.', lose: 3 },
];

// what ZFS says about a pool, in plain words
function poolAdvice(p) {
  const s = p.status || '';
  let lvl = 'warn', txt = '', hint = '';
  if (p.health === 'SUSPENDED') { lvl = 'bad'; txt = t('This pool has stopped because too many disks are gone.'); hint = t('Connect the disks again and restart the NAS.'); }
  else if (/data corruption|corrupted data/i.test(s)) { lvl = 'bad'; txt = t('Some files on this pool are damaged.'); hint = t('Put the damaged files back from a copy, then check the data again.'); }
  else if (/being resilvered|currently being/i.test(s)) { lvl = 'info'; txt = t('A disk is being filled with data. You can keep using the pool.'); }
  else if (/offlined by the administrator|taken offline/i.test(s)) { txt = t('You took a disk offline. Your files are still there.'); hint = t('Press the dots next to the disk and choose Bring online.'); }
  else if (/removed|could not be opened|could not be used|faulted|unavailable|missing/i.test(s)) {
    txt = p.health === 'DEGRADED' ? t('A disk is missing or broken. Your files are still there.') : t('A disk is missing or broken.');
    hint = t('Connect the disk again, or press the dots next to it and choose Replace disk.');
  } else if (/unrecoverable error|experienced/i.test(s)) { txt = t('A disk made mistakes. ZFS repaired them where possible.'); hint = t('Check the cable. Does it happen again? Then replace the disk.'); }
  else if (/not enabled/i.test(s)) { lvl = 'info'; txt = t('New ZFS features are available for this pool. You do not have to do anything.'); }
  else if (s) { txt = esc(s); hint = esc(p.action || ''); }
  return txt ? `<div class="alert ${lvl} mt"><i data-i="${lvl === 'info' ? 'info' : 'alert'}"></i><div class="grow">${txt}${hint ? `<div class="dim small" style="margin-top:4px">${hint}</div>` : ''}</div></div>` : '';
}

Pages.storage = {
  tab: 'pools',
  async show(el) {
    if (!FEAT.disks) return Pages.folders.show(el);
    App.actions(`<button class="btn" id="aImport"><i data-i="download"></i>${t('Import pool')}</button><button class="btn primary" id="aCreate"><i data-i="plus"></i>${t('Create pool')}</button>`);
    $('#aCreate').onclick = () => this.createPool();
    $('#aImport').onclick = () => this.importPool();
    let pools, disks;
    try { [pools, disks] = await Promise.all([api('pools'), api('disks')]); } catch (e) { render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    try { this.vols = (await api('volumes')).volumes || []; } catch (e) { this.vols = []; }
    await Locks.load();
    this.pools = pools.pools; this.disks = disks; this.zfs = pools.zfs;
    const free = disks.filter(d => d.usage === 'free').length;
    this.tab = App.page === 'disks' ? 'disks' : 'pools'; // Pools and Disks are tabs of Storage
    render(el, `<div id="stBody"></div>`);
    if (!this.zfs) $('#stBody').insertAdjacentHTML('beforebegin', `<div class="alert bad"><i data-i="alert"></i><div>${t('ZFS is not loaded on this system. Pools are not available.')}</div></div>`);
    if (this.tab === 'pools') this.renderPools($('#stBody'), free); else this.renderDisks($('#stBody'));
    hydrateIcons(el);
    App.every(15000, async () => {
      if ($('#modalRoot').children.length || $('.pop-menu')) return;
      try {
        const [p, d] = await Promise.all([api('pools'), api('disks')]);
        if (JSON.stringify(p.pools) !== JSON.stringify(this.pools) || JSON.stringify(d) !== JSON.stringify(this.disks)) this.show(el);
      } catch (e) { }
    });
  },

  renderPools(el, free) {
    if (!this.pools.length && this.singles().length) { render(el, `<div class="stack">${this.singlesHTML()}</div>`); this.singlesWire(el); return; }
    if (!this.pools.length) {
      render(el, emptyState('pool', t('No pools yet'), free ? t('A pool combines your disks into one big, safe storage space. You have {n} unused disks.').replace('{n}', free) : t('Connect disks to your NAS to create a pool.'),
        free ? `<button class="btn primary" id="eCreate"><i data-i="plus"></i>${t('Create pool')}</button>` : ''));
      const b = $('#eCreate'); if (b) b.onclick = () => this.createPool();
      return;
    }
    render(el, `<div class="stack">${this.pools.map((p, i) => {
      const total = p.used + p.avail;
      const scan = p.scan || '';
      const scrubbing = /in progress/.test(scan);
      const resilver = /resilver/.test(scan) && scrubbing;
      return `<div class="card">
        <div class="pool-head"><div class="ic"><i data-i="pool"></i></div>
          <div style="flex:1;min-width:0"><div class="row"><h3>${esc(p.name)}</h3>${healthPill(p.health)}${Locks.pill(Locks.of(p.name))}</div><div class="muted small">${esc(protectText(p))} · <span class="mono">${esc(p.mount)}</span></div></div>
          ${(Locks.of(p.name) || {}).locked ? `<button class="btn sm primary" data-unlock="${i}"><i data-i="key"></i>${t('Open')}</button>` : ''}<button class="btn sm" data-scrub="${i}" ${scrubbing ? 'disabled' : ''}><i data-i="scrub"></i>${t('Check data')}</button>
          <button class="btn sm" data-add="${i}"><i data-i="plus"></i>${t('Add disks')}</button>
          <button class="icon-btn" data-more="${i}"><i data-i="more"></i></button></div>
        <div class="pool-nums">
          <div><b>${fmtBytes(p.used)}</b><span>${t('Used')}</span></div>
          <div><b>${fmtBytes(p.avail)}</b><span>${t('Free')}</span></div>
          <div><b>${fmtBytes(total)}</b><span>${t('Usable')}</span></div>
          ${parseFloat(p.ratio) > 1.01 ? `<div><b>${Math.round((1 - 1 / parseFloat(p.ratio)) * 100)}%</b><span>${t('Saved by compression')}</span></div>` : ''}
        </div>
        ${usageBar(p.used, total, 'lg')}
        ${poolAdvice(p)}
        ${scan ? `<div class="muted small mt row">${scrubbing ? '<span class="spinner sm"></span>' : '<i data-i="shield"></i>'}<span>${esc(tScan(scan))}</span>${scrubbing && !resilver ? `<button class="btn sm ghost" data-stop="${i}">${t('Stop')}</button>` : ''}</div>` : ''}
        <div class="vtree">${this.tree(p, i)}</div>
      </div>`;
    }).join('')}${this.singlesHTML()}</div>`);
    this.singlesWire(el);
    $$('[data-unlock]', el).forEach(b => b.onclick = () => Locks.open(Locks.of(this.pools[b.dataset.unlock].name)));
    $$('[data-scrub]', el).forEach(b => b.onclick = () => busy(b, async () => { await api('pools/action', { pool: this.pools[b.dataset.scrub].name, action: 'scrub' }); toast(t('Data check started')); App.reload(); }));
    $$('[data-stop]', el).forEach(b => b.onclick = () => busy(b, async () => { await api('pools/action', { pool: this.pools[b.dataset.stop].name, action: 'scrub-stop' }); App.reload(); }));
    $$('[data-add]', el).forEach(b => b.onclick = () => this.addDisks(this.pools[b.dataset.add]));
    $$('[data-more]', el).forEach(b => b.onclick = () => this.poolMenu(b, this.pools[b.dataset.more]));
    $$('[data-dev]', el).forEach(b => b.onclick = () => this.devMenu(b, this.pools[b.dataset.pool], b.dataset.dev, b.dataset.kind));
  },

  tree(p, pi) {
    const row = (v, child, kind) => {
      const st = v.state || '';
      const k = st === 'ONLINE' ? 'good' : (st === 'DEGRADED' || st === 'OFFLINE' ? 'warn' : st === 'AVAIL' || st === 'INUSE' ? '' : 'bad');
      const errs = [v.read, v.write, v.cksum].some(x => x && x !== '0');
      const isDisk = !!v.path || /^\d+$/.test(v.name);
      const disk = this.disks.find(d => d.name === v.disk);
      return `<div class="vrow ${child ? 'child' : isDisk ? '' : 'group'}">
        <span class="dot ${st ? k : ''}" ${st ? '' : 'style="visibility:hidden"'}></span>
        <span class="nm" title="${esc(v.name)}">${isDisk ? `<i data-i="disk" style="width:14px;height:14px;vertical-align:-2px;color:var(--muted)"></i> ${esc(v.disk || v.name)} <span class="dim">${esc(disk && disk.model ? disk.model : (v.disk ? v.name : ''))}</span>` : esc(groupName(v.name, p))}</span>
        ${disk ? `<span class="dim small">${fmtBytes(disk.size)}</span>` : ''}
        <span class="err-n bad-t">${errs ? `${[v.read, v.write, v.cksum].reduce((a, x) => a + (parseInt(x) || 0), 0) || '!'} ${t('errors')}` : ''}</span>
        ${st ? `<span class="pill ${k}" style="min-width:76px;justify-content:center">${esc(tState(st))}</span>` : ''}
        ${v.note && !v.note.startsWith('was ') ? `<span class="warn-t small">${esc(v.note)}</span>` : ''}
        ${isDisk ? `<button class="icon-btn" data-pool="${pi}" data-dev="${esc(v.path || v.name)}" data-kind="${kind}"><i data-i="more"></i></button>` : '<span style="width:34px"></span>'}
      </div>`;
    };
    let out = '';
    for (const v of p.tree) {
      const kind = /^(logs|cache|spares|special|dedup)$/.test(v.name) ? v.name : (v.children && v.children.length ? v.name.split('-')[0] : 'single');
      out += row(v, false, kind);
      for (const c of v.children || []) {
        out += row(c, true, kind);
        for (const g of c.children || []) out += row(g, true, 'busy'); // a disk that is being replaced
      }
    }
    return out;
  },

  poolMenu(btn, p) {
    const lk = Locks.menu(Locks.of(p.name));
    popMenu(btn, [
      ...lk, lk.length ? '-' : null,
      { icon: 'check', label: t('Clear error counters'), run: () => this.poolAct(p, 'clear', t('Errors cleared')) },
      { icon: 'sparkle', label: t('TRIM (SSD)'), run: () => this.poolAct(p, 'trim', t('TRIM started')) },
      { icon: 'upload', label: t('Upgrade pool features'), run: async () => { if (await confirmBox({ title: t('Upgrade pool features'), text: t('New ZFS features are turned on. Older systems may not be able to read this pool after this.'), ok: t('Upgrade') })) this.poolAct(p, 'upgrade', t('Pool upgraded')); } },
      '-',
      { icon: 'logout', label: t('Export (disconnect)'), run: async () => {
        const c = await confirmBox({ title: t('Export pool'), text: t('The pool is disconnected safely. Data stays on the disks, you can import it again later or in another NAS.'), ok: t('Export'), typeName: p.name });
        if (c) this.poolAct(p, 'export', t('Pool exported'), c);
      } },
      { icon: 'trash', label: t('Delete pool'), danger: true, run: async () => {
        const c = await confirmBox({ title: t('Delete pool'), text: t('ALL data on this pool is deleted forever. This cannot be undone.'), ok: t('Delete forever'), danger: true, typeName: p.name });
        if (c) this.poolAct(p, 'destroy', t('Pool deleted'), c);
      } },
    ]);
  },

  async poolAct(p, action, msg, confirm) {
    try { await api('pools/action', { pool: p.name, action, confirm: confirm || '' }); toast(msg); App.reload(); }
    catch (e) { toast(e.message, 'bad'); }
  },

  devMenu(btn, p, dev, kind) {
    if (kind === 'busy') { toast(t('A disk is being filled with data. You can keep using the pool.')); return; }
    const freeDisks = this.disks.filter(d => d.usage === 'free');
    const pick = (title, action, text) => this.pickOne(title, text, freeDisks, async d => {
      await api('pools/replace', { pool: p.name, old: dev, new: d.id, action });
      toast(action === 'replace' ? t('Replacing disk, this can take a while') : t('Disk added as mirror'));
      App.reload();
    });
    const act = async (action, msg) => { try { await api('pools/replace', { pool: p.name, old: dev, action }); toast(msg); App.reload(); } catch (e) { toast(e.message, 'bad'); } };
    popMenu(btn, [
      kind !== 'cache' && kind !== 'spares' && kind !== 'logs' ? { icon: 'refresh', label: t('Replace disk'), run: () => pick(t('Replace disk'), 'replace', t('Choose the new disk. ZFS copies all data to it, then the old disk can be removed.')) } : null,
      kind === 'single' || kind === 'mirror' ? { icon: 'copy', label: t('Add mirror disk'), run: () => pick(t('Add mirror disk'), 'attach', t('The chosen disk gets a full copy of this disk. Your data is then protected.')) } : null,
      { icon: 'stop', label: t('Take offline'), run: () => act('offline', t('Disk is offline')) },
      { icon: 'play', label: t('Bring online'), run: () => act('online', t('Disk is online')) },
      kind === 'mirror' ? { icon: 'x', label: t('Remove from mirror'), danger: true, run: async () => { if (await confirmBox({ title: t('Remove from mirror'), text: t('This disk is taken out of the mirror. The other disk keeps the data.'), ok: t('Remove'), danger: true })) act('detach', t('Disk removed')); } } : null,
      kind === 'cache' || kind === 'logs' || kind === 'spares' ? { icon: 'trash', label: t('Remove'), danger: true, run: () => act('remove', t('Disk removed')) } : null,
    ]);
  },

  pickOne(title, text, disks, cb) {
    if (!disks.length) { toast(t('No unused disks available'), 'bad'); return; }
    let sel = null;
    const m = modal({
      title, icon: 'disk', size: 'lg',
      body: `<p class="muted" style="margin-top:0">${text}</p><div class="disk-pick">${disks.map((d, i) => diskOpt(d, i)).join('')}</div>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="pOk" disabled>${t('Continue')}</button>`
    });
    m.$$('.disk-opt').forEach(o => o.onclick = () => { m.$$('.disk-opt').forEach(x => x.classList.remove('on')); o.classList.add('on'); sel = disks[o.dataset.i]; m.$('#pOk').disabled = false; });
    m.$('#pOk').onclick = () => busy(m.$('#pOk'), async () => { await cb(sel); m.close(); });
  },

  // ---------- create pool wizard ----------
  createPool() {
    const disks = this.disks.filter(d => d.usage === 'free');
    if (!disks.length) {
      const inUse = this.disks.filter(d => d.usage === 'mounted' || (d.usage === 'free' && d.fs));
      modal({ title: t('Create pool'), icon: 'pool', body: emptyState('disk', t('No unused disks'), t('All disks are in use. Wipe a disk on the Disks tab first, or connect a new disk.')), foot: `<button class="btn" data-close>${t('Close')}</button>` });
      return;
    }
    const st = { sel: new Set(), layout: null, groups: 1, name: this.pools.length ? 'pool' + (this.pools.length + 1) : 'data', comp: 'lz4', ashift: 12, adv: false };
    const m = modal({
      title: t('Create pool'), icon: 'pool', size: 'xl',
      body: `<div class="grid g2" style="grid-template-columns:1fr 1fr">${field(t('Pool name'), `<input type="text" id="cpName" value="${st.name}">`, t('Shows up as /mnt/name'))}<div></div></div>
        <div class="row" style="margin-bottom:10px"><b>${t('1. Choose disks')}</b><span class="spacer"></span><button class="btn sm ghost" id="cpAll">${t('Select all')}</button></div>
        <div class="disk-pick" id="cpDisks">${disks.map((d, i) => diskOpt(d, i)).join('')}</div>
        <div style="margin:22px 0 10px"><b>${t('2. Choose protection')}</b></div>
        <div class="layouts" id="cpLayouts"></div>
        <div id="cpGroups"></div>
        <div class="summary" id="cpSum"></div>
        <div id="cpWarn"></div>
        <div class="mt">${Locks.fields('cpEnc')}</div>
        <div class="mt"><a id="cpAdv" style="cursor:pointer">${t('Advanced options')}</a></div>
        <div id="cpAdvBox" hidden class="grid g3 mt">
          ${field(t('Compression'), `<select id="cpComp"><option value="lz4">LZ4 (${t('fast, recommended')})</option><option value="zstd">ZSTD (${t('smaller, more CPU')})</option><option value="off">${t('Off')}</option></select>`)}
          ${field(t('Sector size (ashift)'), `<select id="cpAsh"><option value="12">4K (12) ${t('recommended')}</option><option value="13">8K (13)</option><option value="9">512 (9)</option></select>`)}
          ${field(t('Overwrite old data'), `<select id="cpForce"><option value="0">${t('No')}</option><option value="1">${t('Yes, force')}</option></select>`, t('Use when a disk still has an old pool on it.'))}
        </div>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="cpOk" disabled><i data-i="check"></i>${t('Create pool')}</button>`
    });
    const n = () => st.sel.size;
    const update = () => {
      m.$$('.disk-opt').forEach(o => o.classList.toggle('on', st.sel.has(+o.dataset.i)));
      const cnt = n();
      // suggest layout
      const per = Math.max(1, Math.floor(cnt / st.groups));
      const rec = cnt >= 6 ? 'raidz2' : cnt >= 3 ? 'raidz1' : cnt === 2 ? 'mirror' : 'stripe';
      if (!st.picked || !st.layout || LAYOUTS.find(l => l.id === st.layout).min > per) {
        st.layout = rec;
        if (st.groups > 1 && LAYOUTS.find(l => l.id === st.layout).min > per) st.groups = 1;
      }
      m.$('#cpLayouts').innerHTML = LAYOUTS.map(l => {
        const okL = cnt >= l.min || (cnt === 0 && l.id === 'stripe');
        const name = l.id === 'stripe' && cnt === 1 ? t('Single disk') : l.name;
        return `<div class="layout-opt ${st.layout === l.id ? 'on' : ''} ${okL ? '' : 'off'}" data-l="${l.id}"><b>${name}${l.id === rec && cnt > 1 ? `<em class="rec">${t('Recommended')}</em>` : ''}</b><small>${t(l.desc)}</small>${okL ? '' : `<small class="dim" style="margin-top:4px">${t('Needs')} ${l.min}+ ${t('disks')}</small>`}</div>`;
      }).join('');
      m.$$('.layout-opt').forEach(o => o.onclick = () => { if (o.classList.contains('off')) return; st.layout = o.dataset.l; st.picked = true; st.groups = 1; update(); });
      // groups (multiple vdevs)
      const lay = LAYOUTS.find(l => l.id === st.layout);
      const opts = [];
      for (let g = 1; g <= Math.floor(cnt / Math.max(lay.min, 1)); g++) if (cnt % g === 0 && cnt / g >= lay.min) opts.push(g);
      if (!opts.includes(st.groups)) st.groups = 1;
      m.$('#cpGroups').innerHTML = st.layout !== 'stripe' && opts.length > 1 ? `<div class="row mt"><span class="muted">${t('Groups')}:</span><div class="seg">${opts.map(g => `<button data-g="${g}" class="${g === st.groups ? 'on' : ''}">${g === 1 ? '1 ' + t('group') : `${g} x ${cnt / g} ${t('disks')}`}</button>`).join('')}</div><span class="dim small">${t('More groups = faster, less space')}</span></div>` : '';
      m.$$('[data-g]').forEach(b => b.onclick = () => { st.groups = +b.dataset.g; update(); });
      // summary
      const chosen = [...st.sel].sort((a, b) => a - b).map(i => disks[i]);
      const per2 = cnt / st.groups;
      let cap = 0;
      for (let g = 0; g < st.groups; g++) cap += vdevCap(st.layout, chosen.slice(g * per2, (g + 1) * per2).map(d => d.size));
      const lose = typeof lay.lose === 'function' ? lay.lose(per2) : lay.lose;
      const raw = chosen.reduce((a, d) => a + d.size, 0);
      m.$('#cpSum').innerHTML = `<div><span>${t('Usable space')}</span><b>${cnt ? '~' + fmtBytes(cap * 0.97) : '-'}</b></div>
        <div><span>${t('Disks')}</span><b>${cnt}</b> <span class="dim small" style="display:inline">${fmtBytes(raw)} ${t('raw')}</span></div>
        <div><span>${t('Protection')}</span><b class="${lose ? 'ok-t' : 'warn-t'}">${cnt ? (lose ? (st.groups > 1 ? `${lose} ${t(lose === 1 ? 'disk per group' : 'disks per group')}` : `${lose} ${t(lose === 1 ? 'disk may break' : 'disks may break')}`) : t('None')) : '-'}</b></div>`;
      const sizes = chosen.map(d => d.size);
      const warn = [];
      if (cnt && st.layout !== 'stripe' && Math.max(...sizes) > Math.min(...sizes) * 1.05) warn.push(t('The disks are not the same size. The smallest disk sets the size for all disks in a group.'));
      if (cnt > 1 && st.layout === 'stripe') warn.push(t('No protection: if one disk breaks, ALL data in the pool is lost.'));
      if (chosen.some(d => d.fs)) warn.push(t('Some chosen disks still have old data. It will be erased.'));
      m.$('#cpWarn').innerHTML = warn.map(w => `<div class="alert warn mt"><i data-i="alert"></i><div>${esc(w)}</div></div>`).join('');
      hydrateIcons(m.el);
      m.$('#cpOk').disabled = !cnt || !LAYOUTS.find(l => l.id === st.layout) || cnt < lay.min * st.groups;
    };
    m.$$('.disk-opt').forEach(o => o.onclick = () => { const i = +o.dataset.i; st.sel.has(i) ? st.sel.delete(i) : st.sel.add(i); update(); });
    Locks.wire(m, 'cpEnc');
    m.$('#cpAll').onclick = () => { disks.forEach((d, i) => st.sel.add(i)); update(); };
    m.$('#cpAdv').onclick = () => { m.$('#cpAdvBox').hidden = !m.$('#cpAdvBox').hidden; };
    m.$('#cpOk').onclick = () => busy(m.$('#cpOk'), async () => {
      const chosen = [...st.sel].sort((a, b) => a - b).map(i => disks[i].id);
      const per = chosen.length / st.groups;
      const vdevs = [];
      if (st.layout === 'stripe') vdevs.push({ type: 'stripe', disks: chosen });
      else for (let g = 0; g < st.groups; g++) vdevs.push({ type: st.layout, disks: chosen.slice(g * per, (g + 1) * per) });
      const name = m.$('#cpName').value.trim();
      const job = await api('pools', { ...Locks.read(m, 'cpEnc'), name, vdevs, compression: m.$('#cpComp').value, ashift: +m.$('#cpAsh').value, force: m.$('#cpForce').value === '1' || [...st.sel].some(i => disks[i].fs) || new Set([...st.sel].map(i => disks[i].size)).size > 1 });
      m.close();
      if (await runJob(Promise.resolve(job), t('Pool created'))) App.reload();
    });
    update();
  },

  addDisks(p) {
    const disks = this.disks.filter(d => d.usage === 'free');
    if (!disks.length) { toast(t('No unused disks available'), 'bad'); return; }
    // one weak group makes the whole pool weak: at least the protection it has now
    const weak = k => ({ mirror: 1, raidz1: 1, raidz2: 2, raidz3: 3 })[k] || 0;
    const now = p.tree.map(v => v.name.split('-')[0]).filter(k => !/^(logs|cache|spares|special|dedup)$/.test(k));
    const least = now.length ? Math.min(...now.map(weak)) : 0;
    const same = LAYOUTS.find(l => l.id === now[0]);
    const st = { sel: new Set(), kind: 'data', type: same ? same.id : least ? 'mirror' : 'stripe' };
    const m = modal({
      title: t('Add disks to') + ' ' + p.name, icon: 'plus', size: 'lg',
      body: `<div class="seg" id="adKind" style="margin-bottom:14px">
          <button data-k="data" class="on">${t('More space')}</button><button data-k="cache">${t('Read cache')}</button><button data-k="log">${t('Write log')}</button><button data-k="spare">${t('Spare')}</button></div>
        <p class="muted" id="adHelp" style="margin-top:0"></p>
        <div class="disk-pick">${disks.map((d, i) => diskOpt(d, i)).join('')}</div>
        <div id="adType" class="mt"></div>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="adOk" disabled>${t('Add')}</button>`
    });
    const help = { data: t('Adds a new group of disks. The pool gets bigger. Tip: use the same protection as the rest of the pool.'), cache: t('A fast SSD that speeds up reading often used files (L2ARC).'), log: t('A fast SSD that speeds up sync writes, for example for VMs and NFS (SLOG).'), spare: t('A standby disk. ZFS uses it when a disk breaks.') };
    const update = () => {
      m.$$('#adKind button').forEach(b => b.classList.toggle('on', b.dataset.k === st.kind));
      m.$('#adHelp').textContent = help[st.kind];
      m.$$('.disk-opt').forEach(o => o.classList.toggle('on', st.sel.has(+o.dataset.i)));
      const cnt = st.sel.size;
      if (st.kind === 'data') {
        m.$('#adType').innerHTML = `<div class="layouts">${LAYOUTS.map(l => `<div class="layout-opt ${st.type === l.id ? 'on' : ''} ${cnt >= l.min && weak(l.id) >= least ? '' : 'off'}" data-l="${l.id}"><b>${l.id === 'stripe' ? t('No protection') : l.name}</b><small>${t(l.desc)}</small></div>`).join('')}</div>`;
        m.$$('.layout-opt').forEach(o => o.onclick = () => { if (!o.classList.contains('off')) { st.type = o.dataset.l; update(); } });
      } else m.$('#adType').innerHTML = '';
      const min = st.kind === 'data' ? LAYOUTS.find(l => l.id === st.type).min : 1;
      m.$('#adOk').disabled = cnt < min;
    };
    m.$$('#adKind button').forEach(b => b.onclick = () => { st.kind = b.dataset.k; update(); });
    m.$$('.disk-opt').forEach(o => o.onclick = () => { const i = +o.dataset.i; st.sel.has(i) ? st.sel.delete(i) : st.sel.add(i); update(); });
    m.$('#adOk').onclick = () => busy(m.$('#adOk'), async () => {
      if (st.kind === 'data' && st.type === 'stripe' && !(await confirmBox({ title: t('No protection'), text: t('If this disk breaks, ALL data in the pool is lost. Continue?'), ok: t('Add anyway'), danger: true }))) return;
      await api('pools/vdev', { pool: p.name, kind: st.kind, vdev: { type: st.type, disks: [...st.sel].map(i => disks[i].id) } });
      m.close(); toast(t('Disks added')); App.reload();
    });
    update();
  },

  async importPool() {
    const m = modal({ title: t('Import pool'), icon: 'download', body: `<div class="empty"><div class="spinner" style="margin:auto"></div><p class="mt">${t('Searching disks for pools...')}</p></div>`, foot: `<button class="btn" data-close>${t('Close')}</button>` });
    let list;
    try { list = await api('pools/importable'); } catch (e) { m.close(); toast(e.message, 'bad'); return; }
    const body = m.$('.modal-body');
    if (!list.length) { render(body, emptyState('pool', t('No pools found'), t('There are no pools on the connected disks that can be imported.'))); return; }
    render(body, `<p class="muted" style="margin-top:0">${t('These pools were found on your disks, for example from another NAS.')}</p>` + list.map((p, i) => `<div class="list-item"><div class="ic"><i data-i="pool"></i></div><div class="main"><b>${esc(p.name)}</b><small>${esc(p.state)} ${p.info ? '· ' + esc(p.info) : ''}</small></div><button class="btn primary sm" data-i2="${i}">${t('Import')}</button></div>`).join(''));
    $$('[data-i2]', body).forEach(b => b.onclick = () => busy(b, async () => {
      const job = await api('pools/import', { id: list[b.dataset.i2].id });
      m.close();
      if (await runJob(Promise.resolve(job), t('Pool imported'))) App.reload();
    }));
  },

  // ---------- disks ----------
  renderDisks(el) {
    render(el, `<div class="card" style="padding:8px 20px"><div class="table-wrap"><table class="table">
      <thead><tr><th>${t('Disk')}</th><th>${t('Size')}</th><th>${t('Type')}</th><th>${t('Temp')}</th><th>${t('Health')}</th><th>${t('Used for')}</th><th></th></tr></thead>
      <tbody>${this.disks.map((d, i) => `<tr class="click" data-d="${i}">
        <td><div class="row"><i data-i="${diskIcon(d)}" class="dim"></i><div><b>${esc(d.name)}</b><div class="dim small">${esc(d.model || '-')}${d.serial ? ' · ' + esc(d.serial) : ''}</div></div></div></td>
        <td>${fmtBytes(d.size)}</td><td>${diskType(d)}</td>
        <td>${d.smart && d.smart.temp ? `<span class="${d.smart.temp >= 55 ? 'bad-t' : d.smart.temp >= 45 ? 'warn-t' : ''}">${d.smart.temp}°C</span>` : '<span class="dim">-</span>'}</td>
        <td>${diskHealth(d)}</td><td>${diskUsage(d)}</td>
        <td class="r"><button class="icon-btn" data-dm="${i}"><i data-i="more"></i></button></td></tr>`).join('')}</tbody></table></div></div>
      <div class="row wrap mt">${sw('dAuto', t('Test all disks every month'), t('A short health test on the first night of the month. The disks stay usable.'), !App.hello.noDiskTest)}<span class="spacer"></span><button class="btn sm ghost" id="dRef"><i data-i="refresh"></i>${t('Read health again')}</button></div>`);
    $$('[data-d]', el).forEach(r => r.onclick = e => { if (!e.target.closest('[data-dm]')) this.diskInfo(this.disks[r.dataset.d]); });
    $$('[data-dm]', el).forEach(b => b.onclick = () => this.diskMenu(b, this.disks[b.dataset.dm]));
    $('#dAuto').onchange = async e => { try { await api('disks/autotest', { on: e.target.checked }); App.hello.noDiskTest = !e.target.checked; toast(t('Saved')); } catch (x) { e.target.checked = !e.target.checked; toast(x.message, 'bad'); } };
    $('#dRef').onclick = () => busy($('#dRef'), async () => { this.disks = await api('disks?refresh=1'); this.renderDisks(el); });
  },

  // disks used on their own (ext4, XFS, Btrfs), shown under the pools so you find all storage in one place
  singles() { return (this.disks || []).filter(d => d.usage === 'mounted' && (d.mount || '').startsWith('/mnt/')); },
  singlesHTML() {
    const list = this.singles();
    if (!list.length) return '';
    return `<div class="card"><h3><i data-i="disk"></i>${t('Single disks')}</h3>${list.map(d => {
      const v = (this.vols || []).find(x => x.path === d.mount) || {};
      return `<div class="list-item"><div class="ic"><i data-i="disk"></i></div><div class="main"><b>${esc(d.mount.replace('/mnt/', ''))}</b>
        <small>${esc(d.name)} · ${esc((d.fs || '').toUpperCase())} · ${esc(d.model || '')}${v.size ? ' · ' + fmtBytes(v.used) + ' ' + t('of') + ' ' + fmtBytes(v.size) : ''}</small>${v.size ? `<div style="margin-top:6px">${usageBar(v.used, v.size)}</div>` : ''}</div>
        <a class="btn sm" href="#files/${encodeURIComponent(d.mount)}"><i data-i="folder"></i>${t('Files')}</a><button class="icon-btn" data-sm="${esc(d.name)}"><i data-i="more"></i></button></div>`;
    }).join('')}</div>`;
  },
  singlesWire(el) { $$('[data-sm]', el).forEach(b => b.onclick = () => this.diskMenu(b, this.disks.find(d => d.name === b.dataset.sm))); },

  diskMenu(btn, d) {
    const free = d.usage === 'free';
    const ours = d.usage === 'mounted';
    popMenu(btn, [
      { icon: 'info', label: t('Details'), run: () => this.diskInfo(d) },
      { icon: 'activity', label: t('Quick health test'), disabled: !(d.smart && d.smart.supported), run: () => this.smartTest(d, 'short') },
      { icon: 'clock', label: t('Full health test'), disabled: !(d.smart && d.smart.supported), run: () => this.smartTest(d, 'long') },
      d.type === 'hdd' ? { icon: 'power', label: t('Sleep when idle'), run: () => this.spindown(d) } : null,
      '-',
      free ? { icon: 'plus', label: t('Use as single disk'), run: () => this.singleDisk(d) } : null,
      ours ? { icon: 'logout', label: t('Disconnect disk'), run: async () => {
        if (!(await confirmBox({ title: t('Disconnect disk'), text: t('The disk is unmounted. The data stays on it.'), ok: t('Disconnect') }))) return;
        try { await api('disks/unmount', { path: d.mount }); toast(t('Disk disconnected')); App.reload(); } catch (e) { toast(e.message, 'bad'); }
      } } : null,
      { icon: 'trash', label: t('Wipe disk'), danger: true, disabled: !free && !(d.usage === 'pool' && /not imported/.test(d.pool)), run: async () => {
        if (!(await confirmBox({ title: t('Wipe disk'), text: t('Everything on this disk is erased.'), ok: t('Wipe'), danger: true, typeName: d.name }))) return;
        try { await api('disks/wipe', { disk: d.path }); toast(t('Disk wiped')); App.reload(); } catch (e) { toast(e.message, 'bad'); }
      } },
    ]);
  },

  async spindown(d) {
    let m = {};
    try { m = await api('machine'); } catch (e) { }
    const cur = (m.spindown || {})[d.id] || 0;
    const opts = [0, 10, 20, 30, 60, 120, 240];
    const mm = modal({
      title: t('Sleep when idle') + ' · ' + d.name, icon: 'power',
      body: `<p class="muted" style="margin-top:0">${t('A sleeping disk uses less power and stays cooler. Waking up takes a few seconds.')}</p>
        ${field(t('Sleep after'), `<select id="sdMin">${opts.map(o => `<option value="${o}" ${o === cur ? 'selected' : ''}>${o ? o + ' ' + t('minutes') : t('Never')}</option>`).join('')}</select>`)}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="sdOk2">${t('Save')}</button>`
    });
    mm.$('#sdOk2').onclick = () => busy(mm.$('#sdOk2'), async () => { await api('machine', { spindown: { [d.id]: +mm.$('#sdMin').value } }); mm.close(); toast(t('Saved')); });
  },

  async smartTest(d, kind) {
    try { await api('disks/smarttest', { disk: d.path, kind }); toast(kind === 'short' ? t('Quick test started (about 2 minutes)') : t('Full test started (can take hours)')); }
    catch (e) { toast(e.message, 'bad'); }
  },

  diskInfo(d) {
    const s = d.smart || {};
    const m = modal({
      title: d.name + (d.model ? ' · ' + d.model : ''), icon: diskIcon(d),
      body: `<dl class="kv">
        <dt>${t('Size')}</dt><dd>${fmtBytes(d.size)} (${diskType(d)})</dd>
        <dt>${t('Serial')}</dt><dd class="mono">${esc(d.serial || '-')}</dd>
        <dt>${t('Path')}</dt><dd class="mono small">${esc(d.id)}</dd>
        <dt>${t('Used for')}</dt><dd>${diskUsage(d)}</dd>
        <dt>${t('Health')}</dt><dd>${diskHealth(d)}</dd>
        ${s.supported ? `<dt>${t('Temperature')}</dt><dd>${s.temp ? s.temp + '°C' : '-'}</dd>
        <dt>${t('Power on')}</dt><dd>${s.hours ? s.hours.toLocaleString() + ' ' + t('hours') + ' (' + (s.hours / 8760).toFixed(1) + ' ' + t('years') + ')' : '-'}</dd>
        <dt>${t('Bad sectors')}</dt><dd>${s.realloc} ${t('moved')}, ${s.pending} ${t('waiting')}, ${s.uncorrect} ${t('unreadable')}</dd>
        ${d.type === 'nvme' || d.type === 'ssd' ? `<dt>${t('Wear')}</dt><dd>${s.wearPct}%</dd>` : ''}
        ${s.testStatus ? `<dt>${t('Last test')}</dt><dd>${esc(s.testStatus)}</dd>` : ''}` : ''}
        </dl>
        ${d.parts && d.parts.length ? `<hr class="sep"><b>${t('Partitions')}</b><div class="mt">${d.parts.map(p => `<div class="row small" style="padding:4px 0"><span class="mono">${esc(p.name)}</span><span class="dim">${fmtBytes(p.size)}</span><span>${esc(p.fs || '')}</span><span class="dim">${esc(p.label || '')}</span><span class="muted">${esc(p.mount || '')}</span></div>`).join('')}</div>` : ''}<div id="dHist"></div>`,
      foot: `<button class="btn" data-close>${t('Close')}</button>`
    });
    if (s.supported) DiskHistory.load(m.$('#dHist'), d);
  },

  singleDisk(d) {
    const m = modal({
      title: t('Use as single disk'), icon: 'disk',
      body: `<p class="muted" style="margin-top:0">${t('Use this disk on its own, without other disks. Good for backups, downloads or a USB disk.')}</p>
        ${field(t('Name'), `<input type="text" id="sdName" value="disk${d.name.replace(/\D/g, '') || ''}${d.name.slice(-1)}">`, t('Shows up as /mnt/name'))}
        ${field(t('File system'), `<select id="sdFs">
          <option value="zfs">ZFS (${t('recommended: snapshots, checks for errors')})</option>
          <option value="ext4">ext4 (${t('simple, works everywhere on Linux')})</option>
          <option value="xfs">XFS (${t('fast with big files')})</option>
          <option value="btrfs">Btrfs (${t('snapshots, flexible')})</option></select>`)}
        <div class="alert warn"><i data-i="alert"></i><div>${t('Everything on this disk is erased.')}</div></div>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="sdOk">${t('Format disk')}</button>`
    });
    m.$('#sdOk').onclick = () => busy(m.$('#sdOk'), async () => {
      const name = m.$('#sdName').value.trim(), fs = m.$('#sdFs').value;
      const job = fs === 'zfs'
        ? await api('pools', { name, vdevs: [{ type: 'stripe', disks: [d.id] }], compression: 'lz4', force: true })
        : await api('disks/format', { disk: d.path, fs, label: name });
      m.close();
      if (await runJob(Promise.resolve(job), t('Disk is ready'))) App.reload();
    });
  },
};

function diskOpt(d, i) {
  return `<div class="disk-opt" data-i="${i}"><i data-i="${diskIcon(d)}" class="ic"></i><div style="min-width:0"><b>${esc(d.name)} · ${fmtBytes(d.size)}</b><small>${esc(d.model || diskType(d))}${d.fs ? ' · ' + esc(d.fs) : ''}</small></div><span class="chk"></span></div>`;
}
function groupName(n, p) {
  const k = n.split('-')[0];
  const special = { logs: t('Write log'), cache: t('Read cache'), spares: t('Spares'), special: t('Special'), dedup: 'Dedup' }[k];
  if (special) return special;
  const m = n.match(/^(mirror|raidz(\d))-(\d+)$/);
  if (!m) return n;
  const groups = p ? p.tree.filter(v => /^(mirror|raidz\d)-/.test(v.name)).length : 1;
  const v = p && p.tree.find(x => x.name === n);
  const may = m[1] === 'mirror' ? (v && v.children ? v.children.length - 1 : 1) : +m[2];
  return `${m[1] === 'mirror' ? t('Mirror') : m[1].toUpperCase()}${groups > 1 ? ' ' + (+m[3] + 1) : ''} · ${may} ${t(may === 1 ? 'disk may break' : 'disks may break')}`;
}
// "raidz1 (4)" -> "RAIDZ1, 4 disks", "2 x mirror (2)" -> "2 × Mirror, 2 disks"
function protectText(p) {
  const L = p.layout || '';
  if (L === 'single disk') return t('Single disk, no protection');
  return L.split(' + ').map(part => {
    const m = part.match(/^(?:(\d+) x )?(\w+) \((\d+)\)$/);
    if (!m) return part;
    const name = { stripe: t('No protection'), mirror: t('Mirror') }[m[2]] || m[2].toUpperCase();
    return (m[1] ? m[1] + ' × ' : '') + `${name}, ${m[3]} ${t(+m[3] === 1 ? 'disk' : 'disks')}`;
  }).join(' + ');
}

// ---------- datasets ----------
Pages.datasets = {
  async show(el) {
    App.actions(`<button class="btn primary" id="aDs"><i data-i="plus"></i>${t('New dataset')}</button>`);
    let ds;
    try { [ds] = await Promise.all([api('datasets'), Locks.load()]); } catch (e) { render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    this.ds = ds;
    $('#aDs').onclick = () => this.edit(null);
    if (!ds.length) { render(el, emptyState('layers', t('No datasets'), t('Create a pool first. Datasets are folders inside a pool with their own settings, like a size limit and snapshots.'), `<a class="btn primary" href="#storage">${t('Go to pools')}</a>`)); return; }
    render(el, `<p class="muted" style="margin-top:0">${t('Datasets are folders inside a pool with their own settings: size limit, compression and snapshots.')}</p>
      <div class="card" style="padding:8px 20px"><div class="table-wrap"><table class="table">
      <thead><tr><th>${t('Name')}</th><th>${t('Used')}</th><th>${t('Free')}</th><th>${t('Limit')}</th><th>${t('Compression')}</th><th>${t('Snapshots')}</th><th></th></tr></thead>
      <tbody>${ds.map((d, i) => {
        const depth = d.name.split('/').length - 1;
        return `<tr><td><div class="row" style="padding-left:${depth * 22}px"><i data-i="${depth ? 'folder' : 'pool'}" class="dim"></i><div><b>${esc(d.name.split('/').pop())}</b> ${Locks.pill(Locks.of(d.name))}<div class="dim small mono">${esc(d.mount)}</div></div></div></td>
        <td>${fmtBytes(d.used)}</td><td>${fmtBytes(d.avail)}</td><td>${d.quota ? fmtBytes(d.quota) : '<span class="dim">-</span>'}</td>
        <td>${esc(d.compression)} <span class="dim small">${esc(d.ratio)}</span></td><td>${d.snapshots ? `<a href="#snapshots/${encodeURIComponent(d.name)}">${d.snapshots}</a>` : '<span class="dim">0</span>'}</td>
        <td class="r"><button class="icon-btn" data-m="${i}"><i data-i="more"></i></button></td></tr>`;
      }).join('')}</tbody></table></div></div>`);
    $$('[data-m]', el).forEach(b => b.onclick = () => {
      const d = ds[b.dataset.m];
      const isPool = !d.name.includes('/');
      popMenu(b, [
        { icon: 'plus', label: t('New dataset inside'), run: () => this.edit(null, d.name) },
        { icon: 'edit', label: t('Edit'), run: () => this.edit(d) },
        { icon: 'camera', label: t('Take snapshot'), run: () => Pages.snapshots.take(d.name) },
        { icon: 'share', label: t('Share this folder'), run: () => Pages.shares.edit(null, d.mount) },
        ...(Locks.of(d.name) ? ['-', ...Locks.menu(Locks.of(d.name))] : []),
        isPool ? null : '-',
        isPool ? null : { icon: 'trash', label: t('Delete'), danger: true, run: async () => {
          const c = await confirmBox({ title: t('Delete dataset'), text: t('The dataset, all files in it and its snapshots are deleted forever.'), ok: t('Delete forever'), danger: true, typeName: d.name });
          if (!c) return;
          try { await api('datasets/delete', { name: d.name, confirm: c }); toast(t('Dataset deleted')); App.reload(); } catch (e) { toast(e.message, 'bad'); }
        } },
      ]);
    });
  },
  edit(d, parent) {
    const pools = [...new Set(this.ds.map(x => x.pool))];
    const isNew = !d;
    const m = modal({
      title: isNew ? t('New dataset') : t('Edit') + ' ' + d.name, icon: 'layers', size: 'lg',
      body: `${isNew ? `<div class="grid g2">${field(t('Inside'), `<select id="dsParent">${this.ds.map(x => `<option ${x.name === (parent || pools[0]) ? 'selected' : ''}>${esc(x.name)}</option>`).join('')}</select>`)}
        ${field(t('Name'), '<input type="text" id="dsName" placeholder="media">')}</div>
        ${field(t('Used for'), `<select id="dsPreset"><option value="generic">${t('General files')}</option><option value="smb">${t('Windows / macOS share (case insensitive)')}</option><option value="media">${t('Films and music (big files)')}</option><option value="apps">${t('Apps and databases')}</option></select>`)}` : ''}
        <div class="grid g2">
          ${field(t('Size limit'), `<input type="text" id="dsQuota" placeholder="${t('none')}" value="${d && d.quota ? fmtBytes(d.quota, 0).replace(' ', '') : ''}">`, t('For example 500G or 2T. Empty = no limit.'))}
          ${field(t('Reserved space'), `<input type="text" id="dsRes" placeholder="${t('none')}" value="${d && d.reservation ? fmtBytes(d.reservation, 0).replace(' ', '') : ''}">`, t('Space kept free only for this dataset.'))}
          ${field(t('Compression'), `<select id="dsComp"><option value="inherit">${t('Same as parent')}</option><option value="lz4">LZ4</option><option value="zstd">ZSTD</option><option value="off">${t('Off')}</option></select>`)}
          ${field(t('Record size'), `<select id="dsRec"><option value="inherit">${t('Same as parent')}</option><option>16K</option><option>64K</option><option>128K</option><option>1M</option></select>`, t('Small for databases, 1M for big files.'))}
          ${field(t('Access time'), `<select id="dsAtime"><option value="">${t('Same as parent')}</option><option value="off">${t('Off (faster)')}</option><option value="on">${t('On')}</option></select>`)}
          ${field(t('Sync writes'), `<select id="dsSync"><option value="">${t('Same as parent')}</option><option value="standard">${t('Standard')}</option><option value="always">${t('Always (safest)')}</option><option value="disabled">${t('Disabled (fastest, risky)')}</option></select>`)}
        </div>${isNew ? Locks.fields('dsEnc') : ''}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="dsOk">${isNew ? t('Create') : t('Save')}</button>`
    });
    if (d) { m.$('#dsComp').value = d.compression; m.$('#dsRec').value = { 16384: '16K', 65536: '64K', 131072: '128K', 1048576: '1M' }[d.recordsize] || 'inherit'; }
    if (isNew) Locks.wire(m, 'dsEnc');
    if (isNew) m.$('#dsPreset').onchange = e => {
      const v = e.target.value;
      m.$('#dsRec').value = v === 'media' ? '1M' : v === 'apps' ? '16K' : 'inherit';
      if (v === 'apps') m.$('#dsAtime').value = 'off';
    };
    m.$('#dsOk').onclick = () => busy(m.$('#dsOk'), async () => {
      const q = parseSize(m.$('#dsQuota').value), r = parseSize(m.$('#dsRes').value);
      if (isNaN(q) || isNaN(r)) throw new Error(t('Size: use a number like 500G or 2T'));
      const body = { quota: q, reservation: r, compression: m.$('#dsComp').value, recordsize: m.$('#dsRec').value, atime: m.$('#dsAtime').value, sync: m.$('#dsSync').value };
      if (isNew) {
        const n = m.$('#dsName').value.trim();
        if (!n) throw new Error(t('Fill in a name'));
        await api('datasets', { ...body, ...Locks.read(m, 'dsEnc'), name: m.$('#dsParent').value + '/' + n, preset: m.$('#dsPreset').value });
      } else await api('datasets/edit', { ...body, name: d.name });
      m.close(); toast(isNew ? t('Dataset created') : t('Saved')); App.reload();
    });
  }
};

// ---------- snapshots ----------
Pages.snapshots = {
  async show(el) {
    App.actions(`<button class="btn" id="aTask"><i data-i="clock"></i>${t('Automatic snapshots')}</button><button class="btn primary" id="aSnap"><i data-i="camera"></i>${t('Take snapshot')}</button>`);
    const filter = decodeURIComponent((location.hash.split('/').slice(1).join('/')) || '');
    let snaps, ds, tasks;
    try { [snaps, ds, tasks] = await Promise.all([api('snapshots' + (filter ? '?dataset=' + encodeURIComponent(filter) : '')), api('datasets'), api('snaptasks')]); }
    catch (e) { render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    this.ds = ds;
    $('#aSnap').onclick = () => this.take(filter || (ds[0] && ds[0].name));
    $('#aTask').onclick = () => this.taskEdit(null);
    snaps.reverse();
    render(el, `<p class="muted" style="margin-top:0">${t('A snapshot is a photo of your files at one moment. If something is deleted or broken (for example by ransomware), you can go back. Snapshots use almost no space.')}</p>
      <div class="card"><h3><i data-i="clock"></i>${t('Automatic snapshots')}<span class="right"><button class="btn sm" id="tAdd"><i data-i="plus"></i>${t('Add')}</button></span></h3>
        ${tasks.length ? tasks.map((x, i) => `<div class="list-item"><div class="ic"><i data-i="clock"></i></div><div class="main"><b>${esc(x.dataset)}${x.recursive ? ' <span class="dim small">+ ' + t('sub datasets') + '</span>' : ''}</b>
          <small>${t(x.every === 'hourly' ? 'Every hour' : x.every === 'daily' ? 'Every day at' : 'Every Sunday at')}${x.every !== 'hourly' ? ' ' + String(x.hour).padStart(2, '0') + ':00' : ''} · ${t('keep')} ${x.keep} · ${x.lastRun ? t('last') + ' ' + ago(x.lastRun) : t('not run yet')}</small></div>
          ${x.enabled ? `<span class="pill good">${t('On')}</span>` : `<span class="pill">${t('Off')}</span>`}<button class="icon-btn" data-te="${i}"><i data-i="edit"></i></button></div>`).join('')
          : `<div class="muted">${t('No schedule yet. Tip: take a snapshot every day and keep 14.')}</div>`}
      </div>
      <div class="card mt" style="padding:8px 20px">
        <div class="row" style="padding:10px 0"><b>${filter ? esc(filter) : t('All snapshots')}</b><span class="dim">${snaps.length}</span><span class="spacer"></span>
        <select id="snFilter" style="width:auto;height:34px"><option value="">${t('All datasets')}</option>${ds.map(d => `<option ${d.name === filter ? 'selected' : ''}>${esc(d.name)}</option>`).join('')}</select></div>
        ${snaps.length ? `<div class="table-wrap"><table class="table"><thead><tr><th>${t('Snapshot')}</th><th>${t('Dataset')}</th><th>${t('Created')}</th><th>${t('Size')}</th><th></th></tr></thead><tbody>
        ${snaps.slice(0, 500).map((s, i) => `<tr><td><b>${esc(s.snap)}</b></td><td class="muted">${esc(s.dataset)}</td><td>${fmtDate(s.created)}</td><td>${fmtBytes(s.used)}</td>
          <td class="r"><button class="btn sm ghost" data-rb="${i}"><i data-i="undo"></i>${t('Go back')}</button><button class="icon-btn" data-del="${i}"><i data-i="trash"></i></button></td></tr>`).join('')}
        </tbody></table></div>` : emptyState('camera', t('No snapshots yet'), t('Take one now, or turn on automatic snapshots.'))}
      </div>`);
    $('#snFilter').onchange = e => location.hash = 'snapshots' + (e.target.value ? '/' + encodeURIComponent(e.target.value) : '');
    $('#tAdd').onclick = () => this.taskEdit(null);
    $$('[data-te]', el).forEach(b => b.onclick = () => this.taskEdit(tasks[b.dataset.te]));
    $$('[data-del]', el).forEach(b => b.onclick = async () => {
      const s = snaps[b.dataset.del];
      if (!(await confirmBox({ title: t('Delete snapshot'), text: esc(s.name), ok: t('Delete'), danger: true }))) return;
      try { await api('snapshots/action', { name: s.name, action: 'destroy' }); toast(t('Snapshot deleted')); App.reload(); } catch (e) { toast(e.message, 'bad'); }
    });
    $$('[data-rb]', el).forEach(b => b.onclick = async () => {
      const s = snaps[b.dataset.rb];
      if (!(await confirmBox({ title: t('Go back to this snapshot'), text: t('All files in {ds} go back to how they were on {date}. Changes made after that, and newer snapshots, are lost.').replace('{ds}', '<b>' + esc(s.dataset) + '</b>').replace('{date}', fmtDate(s.created)), ok: t('Go back'), danger: true, typeName: s.snap }))) return;
      try { await api('snapshots/action', { name: s.name, action: 'rollback' }); toast(t('Files restored')); App.reload(); } catch (e) { toast(e.message, 'bad'); }
    });
  },
  take(dataset) {
    api('datasets').then(ds => {
      const m = modal({
        title: t('Take snapshot'), icon: 'camera',
        body: `${field(t('Dataset'), `<select id="tsDs">${ds.map(d => `<option ${d.name === dataset ? 'selected' : ''}>${esc(d.name)}</option>`).join('')}</select>`)}
          ${field(t('Name'), `<input type="text" id="tsName" placeholder="manual-${new Date().toISOString().slice(0, 10)}">`, t('Empty = date and time'))}
          ${sw('tsRec', t('Include sub datasets'), '', true)}`,
        foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="tsOk">${t('Take snapshot')}</button>`
      });
      m.$('#tsOk').onclick = () => busy(m.$('#tsOk'), async () => {
        await api('snapshots', { dataset: m.$('#tsDs').value, name: m.$('#tsName').value.trim(), recursive: m.$('#tsRec').checked });
        m.close(); toast(t('Snapshot taken')); if (App.page === 'snapshots' || App.page === 'datasets') App.reload();
      });
    }).catch(e => toast(e.message, 'bad'));
  },
  taskEdit(x) {
    const ds = this.ds || [];
    if (!ds.length) { toast(t('Create a pool first'), 'bad'); return; }
    x = x || { dataset: ds[0].name, every: 'daily', keep: 14, hour: 3, recursive: true, enabled: true };
    const m = modal({
      title: t('Automatic snapshots'), icon: 'clock',
      body: `${field(t('Dataset'), `<select id="tkDs">${ds.map(d => `<option ${d.name === x.dataset ? 'selected' : ''}>${esc(d.name)}</option>`).join('')}</select>`)}
        <div class="grid g3">${field(t('How often'), `<select id="tkEvery"><option value="hourly">${t('Every hour')}</option><option value="daily">${t('Every day')}</option><option value="weekly">${t('Every week')}</option></select>`)}
        ${field(t('Time'), `<select id="tkHour">${Array.from({ length: 24 }, (_, h) => `<option value="${h}">${String(h).padStart(2, '0')}:00</option>`).join('')}</select>`)}
        ${field(t('Keep'), `<input type="number" id="tkKeep" min="1" max="1000" value="${x.keep}">`, t('Older ones are removed'))}</div>
        ${sw('tkRec', t('Include sub datasets'), '', x.recursive)}${sw('tkOn', t('Turned on'), '', x.enabled)}`,
      foot: `${x.id ? `<button class="btn danger left" id="tkDel"><i data-i="trash"></i>${t('Delete')}</button>` : ''}<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="tkOk">${t('Save')}</button>`
    });
    m.$('#tkEvery').value = x.every; m.$('#tkHour').value = x.hour;
    const upd = () => m.$('#tkHour').disabled = m.$('#tkEvery').value === 'hourly';
    m.$('#tkEvery').onchange = upd; upd();
    m.$('#tkOk').onclick = () => busy(m.$('#tkOk'), async () => {
      await api('snaptasks', { id: x.id || '', dataset: m.$('#tkDs').value, every: m.$('#tkEvery').value, hour: +m.$('#tkHour').value, keep: +m.$('#tkKeep').value, recursive: m.$('#tkRec').checked, enabled: m.$('#tkOn').checked });
      m.close(); toast(t('Saved')); App.reload();
    });
    if (x.id) m.$('#tkDel').onclick = () => busy(m.$('#tkDel'), async () => { await api('snaptasks/delete', { id: x.id }); m.close(); App.reload(); });
  }
};

// Storage > Disks is the same page, on the disks part
Pages.disks = { show(el) { return Pages.storage.show(el); } };
