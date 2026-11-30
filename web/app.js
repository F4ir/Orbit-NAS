// ---------- app shell, routing, login, setup ----------
// most important first, settings last
const NAV = [
  { id: 'overview', icon: 'home', label: 'Overview' },
  { group: 'Storage & sharing' },
  { id: 'storage', icon: 'pool', label: 'Pools & disks' },
  { id: 'shares', icon: 'share', label: 'Shares' },
  { id: 'users', icon: 'users', label: 'Users' },
  { group: 'Apps' },
  { id: 'apps', icon: 'box', label: 'My apps' },
  { id: 'store', icon: 'store', label: 'App store' },
  { id: 'vms', icon: 'monitor', label: 'Virtual machines' },
  { group: 'Files' },
  { id: 'files', icon: 'folder', label: 'Files' },
  { id: 'links', icon: 'external', label: 'Share links' },
  { id: 'recycle', icon: 'trash', label: 'Recycle bin' },
  { id: 'cleanup', icon: 'sparkle', label: 'Clean up' },
  { group: 'Advanced' },
  { id: 'snapshots', icon: 'camera', label: 'Snapshots' },
  { id: 'datasets', icon: 'layers', label: 'Datasets' },
  { id: 'network', icon: 'network', label: 'Network' },
  { id: 'logs', icon: 'logs', label: 'Services & logs' },
  { group: 'System' },
  { id: 'power', icon: 'power', label: 'Updates & power' },
  { id: 'system', icon: 'settings', label: 'Settings' },
];


const App = {
  hello: null, page: null, refreshTimer: null,

  async start() {
    try { this.hello = await api('hello', undefined, { noAuth: true }); }
    catch (e) { $('#boot').innerHTML = `<div class="empty"><b>${esc(e.message)}</b></div>`; return; }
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
        <button class="btn primary block" id="sNext">${t('Next')}</button>`;
      if (st.step === 1) html = `${steps}<h2>${t('Name your NAS')}</h2><p class="sub">${t('This name shows up on your computers in the network.')}</p>
        ${field(t('Name'), `<input type="text" id="sHost" value="${esc(st.hostname)}">`, t('Letters, numbers and - only.'))}
        <div class="err" id="serr"></div>
        <div class="row"><button class="btn" id="sBack">${t('Back')}</button><button class="btn primary" style="flex:1" id="sNext">${t('Next')}</button></div>`;
      if (st.step === 2) html = `${steps}<h2>${t('Create your admin account')}</h2><p class="sub">${t('You use this to log in to this page.')}</p>
        ${field(t('Username'), `<input type="text" id="sUser" value="admin" autocapitalize="off">`)}
        ${field(t('Password'), `<input type="password" id="sPw" autocomplete="new-password">`, t('At least 8 characters.'))}
        ${field(t('Password again'), `<input type="password" id="sPw2" autocomplete="new-password">`)}
        <div class="err" id="serr"></div>
        <div class="row"><button class="btn" id="sBack">${t('Back')}</button><button class="btn primary" style="flex:1" id="sNext">${t('Finish')}</button></div>`;
      const c = this.authCard(html);
      if ($('#sLang')) { $('#sLang').value = st.lang; $('#sLang').onchange = e => { st.lang = e.target.value; setLang(st.lang); render(); }; }
      if ($('#sBack')) $('#sBack').onclick = () => { st.step--; render(); };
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
    $('#auth').hidden = true; $('#shell').hidden = false;
    $('#brandName').textContent = BRAND;
    $('#brandLogo').innerHTML = logoSVG(36);
    $('#hostName').textContent = this.hello.hostname;
    FEAT = Object.assign(FEAT, this.hello.features || {});
    const navShow = n => !((n.id === 'datasets' || n.id === 'snapshots') && !FEAT.zfs) && !(n.id === 'vms' && !FEAT.vms);
    const navLabel = n => n.id === 'storage' && !FEAT.disks ? 'Storage' : n.label;
    $('#nav').innerHTML = NAV.filter(navShow).filter((n, i, a) => !n.group || (a[i + 1] && !a[i + 1].group)).map(n => n.group ? `<div class="nav-group">${t(n.group)}</div>`
      : `<a class="nav-item" href="#${n.id}" data-page="${n.id}"><i data-i="${n.icon}"></i><span>${t(navLabel(n))}</span>${n.id === 'power' && this.hello.update ? '<em>1</em>' : ''}${n.id === 'apps' && this.hello.appUpdates ? '<em>' + this.hello.appUpdates + '</em>' : ''}</a>`).join('');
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

  route() {
    const id = (location.hash || '#overview').slice(1).split('/')[0] || 'overview';
    const page = Pages[id] ? id : 'overview';
    $$('.nav-item').forEach(a => a.classList.toggle('on', a.dataset.page === page));
    $('#side').classList.remove('open');
    if (this.page && Pages[this.page].leave) Pages[this.page].leave();
    clearInterval(this.refreshTimer);
    this.page = page;
    const n = NAV.find(x => x.id === page);
    $('#pageTitle').textContent = t(n ? (page === 'storage' && !FEAT.disks ? 'Storage' : n.label) : page);
    $('#pageActions').innerHTML = '';
    $('#page').innerHTML = '<div class="empty"><div class="spinner" style="margin:auto"></div></div>';
    $('#main').scrollTop = 0;
    this.safeShow(page);
  },
  async safeShow(page) {
    try { await Pages[page].show($('#page')); }
    catch (e) {
      if (this.page !== page) return;
      render($('#page'), emptyState('alert', t('This page could not be loaded'), esc(tErr(e.message || String(e))), `<button class="btn" id="pgRetry"><i data-i="refresh"></i>${t('Try again')}</button>`));
      $('#pgRetry').onclick = () => this.safeShow(page);
    }
  },

  actions(html) { const a = $('#pageActions'); a.innerHTML = html; hydrateIcons(a); return a; },
  every(ms, fn) { clearInterval(this.refreshTimer); this.refreshTimer = setInterval(() => { if (!document.hidden) fn(); }, ms); },
  reload() { this.safeShow(this.page); },
};

function render(el, html) { el.innerHTML = html; hydrateIcons(el); return el; }

App.start();
