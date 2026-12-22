// ---------- app shell, routing, login, setup ----------
// Like other NAS systems: a few main parts in the menu, the pages of each part as tabs on top.
// Most important first, System last.
const SECTIONS = [
  { id: 'overview', icon: 'home', label: 'Overview', tabs: [['overview', 'Overview']] },
  { id: 'storage', icon: 'pool', label: 'Storage', tabs: [['storage', 'Pools'], ['disks', 'Disks', 'disks'], ['datasets', 'Datasets', 'zfs'], ['snapshots', 'Snapshots', 'zfs'], ['backup', 'Backup']] },
  { id: 'sharing', icon: 'share', label: 'Sharing', tabs: [['shares', 'Sharing']] },
  { id: 'filesx', icon: 'folder', label: 'Files', tabs: [['files', 'Files'], ['recycle', 'Recycle bin'], ['cleanup', 'Space used'], ['dups', 'Double files']] },
  { id: 'appsx', icon: 'box', label: 'Apps', tabs: [['apps', 'My apps'], ['store', 'App store'], ['containers', 'Containers']] },
  { id: 'vms', icon: 'monitor', label: 'Virtual machines', tabs: [['vms', 'Virtual machines', 'vms']], need: 'vms' },
  { id: 'systemx', icon: 'settings', label: 'System', tabs: [['system', 'Settings'], ['network', 'Network'], ['power', 'Updates & power'], ['logs', 'Services & logs']] },
];
const VIEWER_NO = ['files', 'recycle', 'cleanup', 'dups', 'store', 'logs', 'vms'];
const tabOk = tab => (!tab[2] || FEAT[tab[2]]) && !(App.hello && App.hello.viewer && VIEWER_NO.includes(tab[0]));
const sectionOf = page => SECTIONS.find(s => s.tabs.some(x => x[0] === page)) || SECTIONS[0];
// flat list of all pages (used by search and page titles)
const NAV = SECTIONS.flatMap(s => s.tabs.map(x => ({ id: x[0], icon: s.icon, label: x[1], section: s.label, need: x[2] })));

const App = {
  hello: null, page: null, refreshTimer: null,

  async start() {
    try { this.hello = await api('hello', undefined, { noAuth: true }); }
    catch (e) { $('#boot').innerHTML = `<div class="empty"><b>${esc(e.message)}</b></div>`; setTimeout(() => location.reload(), 5000); return; }
    setLang(this.hello.lang || (navigator.language || 'en').slice(0, 2));
    applyLook(this.hello.theme || 'dark', this.hello.accent || 'violet');
    document.title = (this.hello.hostname || BRAND) + ' - ' + BRAND;
    $('#boot').hidden = true;
    if (this.hello.setup) return this.showSetup();
    if (!this.hello.user) return this.showLogin();
    this.showShell();
  },

  authCard(html, wide) {
    $('#shell').hidden = true; $('#auth').hidden = false;
    const c = $('#authCard'); c.className = 'auth-card' + (wide ? ' wide' : '');
    c.innerHTML = `<div class="auth-logo">${logoSVG(44)}<div><b>${BRAND}</b><small>${esc(this.hello?.hostname || '')}</small></div></div>` + html;
    hydrateIcons(c);
    return c;
  },

  showLogin() {
    // several requests can find out at the same time: do not wipe what is being typed
    if (!$('#auth').hidden && $('#loginForm')) return;
    clearInterval(this.refreshTimer);
    this.loggedIn = false;
    [...$('#modalRoot').children].reverse().forEach(m => m.closeModal && m.closeModal());
    $$('.pop-menu').forEach(m => m.remove());
    const c = this.authCard(`<h2>${t('Welcome back')}</h2><p class="sub">${t('Log in to manage your NAS.')}</p>
      <form id="loginForm">
        ${field(t('Username'), '<input type="text" id="lu" autocomplete="username" autocapitalize="off">')}
        ${field(t('Password'), '<input type="password" id="lp" autocomplete="current-password">')}
        <div id="lcodeBox" hidden>${field(t('Code from your app'), '<input type="text" id="lcode" inputmode="numeric" autocomplete="one-time-code" placeholder="123456" maxlength="11">', t('Open your authenticator app. Lost your phone? Use one of your recovery codes.'))}</div>
        <div class="err" id="lerr"></div>
        <button class="btn primary block" type="submit">${t('Log in')}</button>
      </form>
      <details class="forgot"><summary>${t('Forgot your password?')}</summary><p class="muted small">${t('Log in on the NAS itself (screen and keyboard, or SSH) and run:')}</p><div class="copy mono">sudo nasos reset-admin</div><p class="muted small">${t('Then open this page again and create a new admin account. Your files, shares and apps stay as they are.')}</p></details>`);
    $('#lu', c).focus();
    $('#loginForm', c).onsubmit = async e => {
      e.preventDefault();
      const b = $('button', c);
      await busy(b, async () => {
        try {
          const res = await api('login', { user: $('#lu').value.trim(), password: $('#lp').value, code: $('#lcode').value.trim() }, { noAuth: true });
          if (res && res.need2fa) { $('#lcodeBox').hidden = false; $('#lerr').textContent = ''; $('#lcode').focus(); return; }
          this.hello = await api('hello', undefined, { noAuth: true });
          this.showShell();
        } catch (err) { $('#lerr').textContent = tErr(err.message); if ($('#lcodeBox').hidden) $('#lp').select(); else $('#lcode').select(); }
      });
    };
  },

  showSetup() {
    const st = { step: 0, lang: LANG, hostname: this.hello.hostname || 'nas' };
    const render = () => {
      const steps = `<div class="steps">${[0, 1, 2].map(i => `<span class="${i <= st.step ? 'on' : ''}"></span>`).join('')}</div>`;
      let html = '';
      if (st.step === 0) html = `${steps}<h2>${t('Welcome')}</h2><p class="sub">${t("Let's set up your NAS. This takes one minute.")}</p>
        ${field(t('Language'), `<select id="sLang">${Object.entries(LANGS).map(([k, v]) => `<option value="${k}">${v}</option>`).join('')}</select>`)}
        <button class="btn primary block" id="sNext">${t('Next')}</button>
        ${FEAT.disks || (this.hello.features || {}).disks ? `<button class="btn ghost block mt" id="sRestore"><i data-i="undo"></i>${t('I had Orbit before: put my settings back')}</button>` : ''}`;
      if (st.step === 1) html = `${steps}<h2>${t('Name your NAS')}</h2><p class="sub">${t('This name shows up on your computers in the network.')}</p>
        ${field(t('Name'), `<input type="text" id="sHost" value="${esc(st.hostname)}">`, t('Letters, numbers and - only.'))}
        <div class="err" id="serr"></div>
        <div class="row"><button class="btn" id="sBack">${t('Back')}</button><button class="btn primary" style="flex:1" id="sNext">${t('Next')}</button></div>`;
      if (st.step === 2) html = `${steps}<h2>${t('Create your admin account')}</h2><p class="sub">${t(this.hello.linuxSync ? 'One password for everything: this page, network drives and Linux (SSH). They always stay the same.' : 'You use this to log in to this page.')}</p>
        ${field(t('Username'), `<input type="text" id="sUser" value="admin" autocapitalize="off">`)}
        ${field(t('Password'), `<input type="password" id="sPw" autocomplete="new-password">`, t('At least 8 characters.'))}
        ${field(t('Password again'), `<input type="password" id="sPw2" autocomplete="new-password">`)}
        <div class="err" id="serr"></div>
        <div class="row"><button class="btn" id="sBack">${t('Back')}</button><button class="btn primary" style="flex:1" id="sNext">${t('Finish')}</button></div>`;
      const c = this.authCard(html);
      if ($('#sLang')) { $('#sLang').value = st.lang; $('#sLang').onchange = e => { st.lang = e.target.value; setLang(st.lang); render(); }; }
      if ($('#sBack')) $('#sBack').onclick = () => { st.step--; render(); };
      if ($('#sRestore')) $('#sRestore').onclick = () => busy($('#sRestore'), async () => {
        const r = await api('settings/backups/find', {}, { noAuth: true });
        restoreSettings(r.copies, true);
      });
      const next = $('#sNext');
      next.onclick = async () => {
        if (st.step === 1) {
          const h = $('#sHost').value.trim();
          if (!/^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$/.test(h)) { $('#serr').textContent = t('Letters, numbers and - only.'); return; }
          st.hostname = h;
        }
        if (st.step < 2) { st.step++; render(); return; }
        const pw = $('#sPw').value;
        if (pw.length < 8) { $('#serr').textContent = t('Password must be at least 8 characters'); return; }
        if (pw !== $('#sPw2').value) { $('#serr').textContent = t('The passwords are not the same'); return; }
        await busy(next, async () => {
          try {
            await api('setup', { user: $('#sUser').value.trim(), password: pw, hostname: st.hostname, lang: st.lang, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || '' }, { noAuth: true });
            this.hello = await api('hello', undefined, { noAuth: true });
            this.showShell();
            toast(t('Your NAS is ready'));
          } catch (e) { $('#serr').textContent = e.message; }
        });
      };
      c.onkeydown = e => { if (e.key === 'Enter' && e.target.tagName === 'INPUT') next.click(); };
      const f = $('input', c); if (f) f.focus();
    };
    render();
  },

  showShell() {
    this.loggedIn = true;
    $('#authCard').innerHTML = ''; $('#auth').hidden = true; $('#shell').hidden = false;
    $('#brandName').textContent = BRAND;
    $('#brandLogo').innerHTML = logoSVG(36);
    $('#hostName').textContent = this.hello.hostname;
    FEAT = Object.assign(FEAT, this.hello.features || {});
    document.body.classList.toggle('look-only', !!this.hello.viewer);
    this.drawNav();
    $$('[data-t]').forEach(el => { el.dataset.src = el.dataset.src || el.textContent; el.textContent = t(el.dataset.src); });
    hydrateIcons(document);
    $('#logoutBtn').onclick = async () => { await api('logout', {}); location.hash = ''; location.reload(); };
    $('#searchBtn').onclick = $('#searchTop').onclick = () => Search.open();
    $('#jobsBtn').onclick = () => { $('#drawer').hidden ? Jobs.show() : ($('#drawer').hidden = true); };
    $('#drawerClose').onclick = () => $('#drawer').hidden = true;
    $('#menuBtn').onclick = () => $('#side').classList.toggle('open');
    $('#main').onscroll = () => $('#top').classList.toggle('scrolled', $('#main').scrollTop > 4);
    window.onhashchange = () => this.route();
    Jobs.poll();
    this.route();
  },

  // badges: a new Orbit version (System > Updates) and app updates (Apps > My apps)
  badge(page) {
    if (page === 'power' && this.hello.update) return '<em>1</em>';
    if (page === 'apps' && this.hello.appUpdates) return '<em>' + this.hello.appUpdates + '</em>';
    return '';
  },
  drawNav() {
    $('#nav').innerHTML = SECTIONS.filter(s => (!s.need || FEAT[s.need]) && s.tabs.some(tabOk)).map(s => {
      const b = s.tabs.map(x => this.badge(x[0])).join('');
      return `<a class="nav-item" href="#${s.tabs[0][0]}" data-sec="${s.id}"><i data-i="${s.icon}"></i><span>${t(s.label)}</span>${b ? b.match(/<em>.*?<\/em>/)[0] : ''}</a>`;
    }).join('');
    hydrateIcons($('#nav'));
  },

  route() {
    let id = (location.hash || '#overview').slice(1).split('/')[0] || 'overview';
    if (id === 'users' || id === 'links') id = 'shares'; // old addresses, all on one page now
    let page = Pages[id] ? id : 'overview';
    if (this.hello.viewer && VIEWER_NO.includes(page)) page = 'overview';
    const sec = sectionOf(page);
    $$('.nav-item').forEach(a => a.classList.toggle('on', a.dataset.sec === sec.id));
    // remember the last tab of each part, so the menu brings you back there
    const link = $(`.nav-item[data-sec="${sec.id}"]`); if (link) link.setAttribute('href', '#' + page);
    const tabs = sec.tabs.filter(tabOk);
    const st = $('#subtabs');
    st.hidden = tabs.length < 2;
    st.innerHTML = tabs.length < 2 ? '' : tabs.map(x => `<a href="#${x[0]}" class="${x[0] === page ? 'on' : ''}">${t(x[1])}${this.badge(x[0])}</a>`).join('');
    $('#side').classList.remove('open');
    if (this.page && Pages[this.page].leave) Pages[this.page].leave();
    clearInterval(this.refreshTimer);
    this.page = page;
    // a window belongs to its page: it closes when you go to another page (a link, the back button)
    [...$('#modalRoot').children].reverse().forEach(m => { if (m.closeModal && m.ofPage !== page) m.closeModal(); });
    $('#pageTitle').textContent = t(sec.label);
    $('#pageActions').innerHTML = '';
    $('#page').innerHTML = '<div class="empty"><div class="spinner" style="margin:auto"></div></div>';
    $('#main').scrollTop = 0;
    this.note();
    this.safeShow(page);
  },
  // a warning on top of every page while the default password is still in use
  note() {
    const n = $('#topNote');
    n.hidden = !this.hello.defaultPw;
    if (n.hidden) return;
    render(n, `<div class="alert warn"><i data-i="alert"></i><div class="grow"><b>${t('Change the default password')}</b><br>${t('Linux (SSH) still has the password that everyone can find. Choose your own now.')}</div><button class="btn sm" id="tnBtn">${t('Change password')}</button></div>`);
    $('#tnBtn').onclick = () => this.hello.linuxSync && this.hello.owner ? changeAdminPassword() : Pages.system.linuxPassword();
  },
  async refreshNote() { try { const h = await api('hello'); this.hello.defaultPw = h.defaultPw; this.hello.linuxSync = h.linuxSync; this.note(); } catch (e) { } },
  // every page gets its own fresh box: when you click on before a slow page is done,
  // that page finishes in a box that is no longer shown, instead of over the new page
  async safeShow(page) {
    const holder = $('#page');
    const old = [...holder.children];
    const box = document.createElement('div');
    box.className = 'page-box';
    // the old content (or the spinner) stays until the new page draws, so nothing flickers;
    // the new box goes first, so lookups by id find the new page and not the old one
    if (old.length) {
      box.hidden = true;
      const mo = new MutationObserver(() => { mo.disconnect(); old.forEach(o => o.remove()); box.hidden = false; });
      mo.observe(box, { childList: true });
    }
    holder.prepend(box);
    try { await Pages[page].show(box); }
    catch (e) {
      if (e.stale || this.page !== page || !box.isConnected) return;
      render(box, emptyState('alert', t('This page could not be loaded'), esc(tErr(e.message || String(e))), `<button class="btn" id="pgRetry"><i data-i="refresh"></i>${t('Try again')}</button>`));
      $('#pgRetry').onclick = () => this.safeShow(page);
    }
  },

  actions(html) { const a = $('#pageActions'); a.innerHTML = html; hydrateIcons(a); return a; },
  every(ms, fn) { clearInterval(this.refreshTimer); this.refreshTimer = setInterval(() => { if (!document.hidden) fn(); }, ms); },
  reload() { this.safeShow(this.page); },
  // after putting settings back on a new install: wait until the admin is back, then log in
  restoreWait() {
    const c = this.authCard(`<h2>${t('Putting your settings back')}</h2><p class="sub">${t('This takes a minute. Then you log in with the name and password of before.')}</p><div class="spinner" style="margin:20px auto"></div>`);
    const again = async () => {
      try { const h = await api('hello', undefined, { noAuth: true, quiet: true }); if (!h.setup) { setTimeout(() => location.reload(), 4000); return; } } catch (e) { }
      setTimeout(again, 2000);
    };
    again();
  },
  // the NAS cannot be reached (restart, cable): say so once and go on when it is back
  lost() {
    if (this.isLost || !this.loggedIn) return;
    this.isLost = true;
    const bar = document.createElement('div');
    bar.className = 'lost-bar';
    bar.innerHTML = `<span class="spinner sm"></span><b>${t('Cannot reach the NAS')}</b><span>${t('Trying again...')}</span>`;
    document.body.appendChild(bar);
    const again = async () => {
      try { this.hello = await api('hello', undefined, { noAuth: true, quiet: true }); } catch (e) { setTimeout(again, 3000); return; }
      this.isLost = false; bar.remove();
      if (this.hello.setup || !this.hello.user) { location.reload(); return; }
      Jobs.poll();
      if (!$('#modalRoot').children.length) this.reload(); // a window that is open keeps what was typed
    };
    setTimeout(again, 3000);
  },
};

// a slow page that is done after you went to another page stops here: it may not touch the new page
function render(el, html) {
  if (!el || (el.classList.contains('page-box') && !el.isConnected)) throw Object.assign(new Error('stale'), { stale: true });
  el.innerHTML = html; hydrateIcons(el); return el;
}

App.start();
