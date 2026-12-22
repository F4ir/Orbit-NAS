// Search everything: pages, settings, apps, the app store, shares and files. Open with Ctrl+K or the search button.

const SEARCH_WORDS = [
  ['system', ['password', 'two-step', '2fa', 'language', 'theme', 'dark', 'light', 'colour', 'color', 'time zone', 'ntp', 'ssh', 'linux', 'root', 'terminal', 'screen', 'https', 'name of the nas', 'hostname', 'login', 'messages', 'notification', 'discord', 'telegram', 'mail', 'accounts', 'phone', 'app']],
  ['power', ['update', 'restart', 'reboot', 'shut down', 'power', 'version', 'schedule', 'wake', 'ups', 'battery', 'power cut']],
  ['network', ['ip', 'address', 'dhcp', 'dns', 'gateway', 'fixed address', 'mtu', 'tailscale', 'vpn', 'away from home']],
  ['logs', ['service', 'log', 'docker', 'samba', 'smb', 'nfs', 'activity', 'history']],
  ['storage', ['pool', 'disk', 'raid', 'zfs', 'smart', 'temperature', 'mirror', 'scrub', 'encryption', 'lock']],
  ['disks', ['health', 'temperature', 'smart', 'history', 'test']],
  ['datasets', ['encryption', 'lock', 'size limit']],
  ['backup', ['backup', 'cloud', 'google drive', 'onedrive', 'dropbox', 'nextcloud', 'usb disk', 'copy', 'offsite']],
  ['snapshots', ['snapshot', 'back in time', 'ransomware']],
  ['recycle', ['deleted', 'trash', 'restore', 'recycle']],
  ['shares', ['shared folder', 'share link', 'internet', 'tunnel', 'user', 'people', 'account', 'access', 'rights', 'smb', 'nfs', 'time machine', 'space per person', 'size limit']],
];

const Search = {
  open() {
    if ($('#srchIn')) return;
    const m = modal({ title: t('Search'), icon: 'search', size: 'lg', foot: false,
      body: `<input type="text" id="srchIn" placeholder="${t('Search for a page, setting, app or file')}" autocomplete="off" style="font-size:16px">
        <div id="srchOut" class="srch-out"></div>` });
    const inp = m.$('#srchIn'), out = m.$('#srchOut');
    let items = [], sel = 0, timer, seq = 0, cache = null;
    const go = it => { m.close(); if (it.run) it.run(); else location.hash = it.hash; };
    const draw = () => {
      if (!items.length) { render(out, inp.value.trim().length > 1 ? `<div class="muted small" style="padding:14px 4px">${t('Nothing found')}</div>` : `<div class="muted small" style="padding:14px 4px">${t('Tip: press Ctrl+K anywhere to search.')}</div>`); return; }
      let group = '';
      render(out, items.map((it, i) => {
        const head = it.group !== group ? `<div class="srch-group">${esc(it.group)}</div>` : '';
        group = it.group;
        return `${head}<div class="srch-item ${i === sel ? 'on' : ''}" data-k="${i}"><i data-i="${it.icon}"></i><div style="min-width:0;flex:1"><b>${esc(it.title)}</b>${it.sub ? `<small class="dim">${esc(it.sub)}</small>` : ''}</div></div>`;
      }).join(''));
      $$('[data-k]', out).forEach(d => d.onclick = () => go(items[d.dataset.k]));
      const on = $('.srch-item.on', out); if (on) on.scrollIntoView({ block: 'nearest' });
    };
    const find = async () => {
      const q = inp.value.trim().toLowerCase(), my = ++seq;
      sel = 0;
      if (q.length < 2) { items = []; draw(); return; }
      const has = s => (s || '').toLowerCase().includes(q);
      const res = [];
      // pages and settings
      for (const n of NAV.filter(n => tabOk([n.id, n.label, n.need]))) {
        const words = (SEARCH_WORDS.find(w => w[0] === n.id) || [, []])[1];
        const hit = words.find(w => has(t(w)) || has(w));
        if (has(t(n.label)) || has(n.label) || hit) res.push({ group: t('Pages'), icon: n.icon, title: t(n.label), sub: (n.section !== n.label ? t(n.section) : '') + (hit && !has(t(n.label)) ? ' · ' + t(hit) : ''), hash: n.id });
      }
      if (!cache) {
        const [apps, cat, shares] = await Promise.all([api('apps').catch(() => []), api('apps/catalog').catch(() => []), api('shares').catch(() => ({ shares: [] }))]);
        cache = { apps, cat, shares: Array.isArray(shares) ? shares : (shares.shares || []) };
      }
      for (const a of cache.apps) if (has(a.title) || has(a.name)) res.push({ group: t('My apps'), icon: 'box', title: a.title, sub: a.state === 'running' ? t('Running') : t('Stopped'), hash: 'apps' });
      for (const c of cache.cat) if (has(c.name) || has(c.desc) || has(c.category)) res.push({ group: t('App store'), icon: 'store', title: c.name, sub: LANG === 'nl' && c.descNL ? c.descNL : t(c.desc), run: () => { Pages.store.q = c.name; Pages.store.cat = 'All'; location.hash = 'store'; if (App.page === 'store') App.reload(); } });
      for (const s of cache.shares) if (has(s.name) || has(s.path)) res.push({ group: t('Shares'), icon: 'share', title: s.name, sub: s.path, hash: 'shares' });
      if (my !== seq) return;
      items = res.slice(0, 40); draw();
      // files last, they take a moment
      try {
        const files = await api('files/search?q=' + encodeURIComponent(q));
        if (my !== seq) return;
        for (const f of files) {
          const dir = f.dir ? f.path : f.path.slice(0, f.path.lastIndexOf('/'));
          items.push({ group: t('Files'), icon: f.dir ? 'folder' : fileIcon(f), title: f.name, sub: f.path.replace(/^\/mnt\//, '') + (f.size ? ' · ' + fmtBytes(f.size) : ''),
            run: () => { Pages.files.path = dir; location.hash = 'files/' + encodeURIComponent(dir); if (App.page === 'files') App.reload(); } });
        }
        draw();
      } catch (e) { }
    };
    inp.oninput = () => { clearTimeout(timer); timer = setTimeout(find, 180); };
    inp.onkeydown = e => {
      if (e.key === 'ArrowDown') { e.preventDefault(); sel = Math.min(items.length - 1, sel + 1); draw(); }
      else if (e.key === 'ArrowUp') { e.preventDefault(); sel = Math.max(0, sel - 1); draw(); }
      else if (e.key === 'Enter' && items[sel]) { e.preventDefault(); go(items[sel]); }
    };
    draw(); setTimeout(() => inp.focus(), 30);
  },
};

document.addEventListener('keydown', e => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k' && !$('#shell').hidden) { e.preventDefault(); Search.open(); }
});
