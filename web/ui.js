// ---------- core helpers ----------
const BRAND = 'Orbit';
const Pages = {};
let FEAT = { mode: 'machine', zfs: true, disks: true, nfs: true, network: true, docker: true };
const $ = (s, r) => (r || document).querySelector(s);
const $$ = (s, r) => Array.from((r || document).querySelectorAll(s));
const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

async function api(path, body, opts = {}) {
  const init = { method: body === undefined ? 'GET' : 'POST', headers: { 'X-Nas': '1' } };
  if (body !== undefined) { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(body); }
  let r;
  try { r = await fetch('/api/' + path, init); }
  catch (e) { if (!opts.quiet) App.lost(); throw new Error(t('Cannot reach the NAS')); }
  let data = null;
  try { data = await r.json(); } catch (e) { }
  if (r.status === 401 && !opts.noAuth) { App.showLogin(); throw new Error(t('Please log in')); }
  if (!r.ok) throw Object.assign(new Error(tErr((data && data.error) || r.statusText)), { data, status: r.status });
  return data;
}

function fmtBytes(b, dec = 1) {
  if (b === undefined || b === null || isNaN(b)) return '-';
  const u = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
  let i = 0; b = Number(b);
  while (Math.abs(b) >= 1000 && i < u.length - 1) { b /= 1000; i++; }
  return (i === 0 ? b.toFixed(0) : b.toFixed(b >= 100 ? 0 : dec)) + ' ' + u[i];
}
const fmtRate = b => fmtBytes(b) + '/s';
function fmtUptime(s) {
  const d = Math.floor(s / 86400), h = Math.floor(s % 86400 / 3600), m = Math.floor(s % 3600 / 60);
  if (d) return `${d}${t('d')} ${h}${t('h')}`;
  if (h) return `${h}${t('h')} ${m}${t('m')}`;
  return `${m}${t('m')}`;
}
function fmtDate(unix) {
  const d = new Date(unix * 1000);
  return d.toLocaleString({ nl: 'nl-NL', de: 'de-DE', fr: 'fr-FR', es: 'es-ES' }[LANG] || undefined, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' });
}
function ago(unix) {
  const s = Math.max(0, Date.now() / 1000 - unix);
  if (s < 60) return t('just now');
  if (s < 3600) return tf('{x} min ago', Math.floor(s / 60));
  if (s < 7200) return t('1 hour ago');
  if (s < 86400) return tf('{x} hours ago', Math.floor(s / 3600));
  if (s < 172800) return t('yesterday');
  return tf('{x} days ago', Math.floor(s / 86400));
}
function parseSize(s) {
  s = String(s || '').trim().toUpperCase().replace(',', '.');
  if (!s) return 0;
  const m = s.match(/^([\d.]+)\s*([KMGTP]?)B?$/);
  if (!m) return NaN;
  const mult = { '': 1, K: 1e3, M: 1e6, G: 1e9, T: 1e12, P: 1e15 }[m[2]];
  return Math.round(parseFloat(m[1]) * mult);
}

function toast(msg, kind = 'good') {
  const el = document.createElement('div');
  el.className = 'toast ' + kind;
  el.innerHTML = `<i data-i="${kind === 'bad' ? 'alert' : 'check'}"></i><span>${esc(msg)}</span>`;
  hydrateIcons(el);
  $('#toasts').appendChild(el);
  setTimeout(() => { el.style.transition = 'opacity .3s'; el.style.opacity = 0; setTimeout(() => el.remove(), 300); }, kind === 'bad' ? 6000 : 3000);
}

// an action that failed without its own message still tells the user
window.addEventListener('unhandledrejection', e => { if (e.reason && e.reason.stale) { e.preventDefault(); return; } if (e.reason && e.reason.message) toast(e.reason.message, 'bad'); });

// run an async action on a button with a spinner and error toast
async function busy(btn, fn) {
  if (btn && btn.disabled) return;
  const old = btn ? btn.innerHTML : '';
  if (btn) { btn.disabled = true; btn.innerHTML = '<span class="spinner sm"></span>'; }
  try { return await fn(); }
  catch (e) { if (!e.stale) toast(e.message, 'bad'); }
  finally { if (btn && btn.isConnected) { btn.disabled = false; btn.innerHTML = old; } }
}

// ---------- modal ----------
function modal({ title, body, foot, size, onClose, icon: ic }) {
  const bg = document.createElement('div');
  bg.className = 'modal-bg';
  bg.innerHTML = `<div class="modal ${size || ''}">
    <div class="modal-head">${ic ? `<i data-i="${ic}"></i>` : ''}<h2>${esc(title)}</h2><button class="icon-btn" data-close><i data-i="x"></i></button></div>
    <div class="modal-body">${body || ''}</div>
    ${foot !== false ? `<div class="modal-foot">${foot || ''}</div>` : ''}
  </div>`;
  const close = () => { bg.remove(); document.removeEventListener('keydown', onKey); onClose && onClose(); };
  // Esc closes only the window on top, not every window under it
  const onKey = e => { if (e.key === 'Escape' && $('#modalRoot').lastElementChild === bg) { e.stopImmediatePropagation(); close(); } };
  document.addEventListener('keydown', onKey);
  // Enter in a field is the same as the main button (a field with its own Enter comes first)
  bg.addEventListener('keydown', e => {
    if (e.key !== 'Enter' || e.defaultPrevented || e.isComposing || !e.target.matches('input:not([type=checkbox]):not([type=radio]):not([type=file])')) return;
    e.preventDefault();
    const b = $('.modal-foot .btn.primary:not([disabled]):not([hidden]), .modal-foot #cfOk:not([disabled])', bg);
    if (b) b.click();
  });
  bg.closeModal = close; bg.ofPage = typeof App === 'undefined' ? null : App.page;
  const opened = Date.now(); // the second click of a double click may not close it again
  bg.addEventListener('mousedown', e => { if (e.target === bg && Date.now() - opened > 500) bg.dataset.down = 1; });
  bg.addEventListener('mouseup', e => { if (e.target === bg && bg.dataset.down) close(); delete bg.dataset.down; });
  $$('[data-close]', bg).forEach(b => b.onclick = close);
  $('#modalRoot').appendChild(bg);
  hydrateIcons(bg);
  const first = $('input:not([type=checkbox]):not([readonly]),select,textarea', bg);
  if (first) setTimeout(() => first.focus(), 30);
  return { el: bg, close, $: s => $(s, bg), $$: s => $$(s, bg) };
}

// confirm dialog; if typeName is set the user must type it
function confirmBox({ title, text, ok: okText, danger, typeName }) {
  return new Promise(res => {
    let done = false;
    const m = modal({
      title, icon: danger ? 'alert' : 'info',
      body: `<p class="muted" style="margin-top:0;line-height:1.5">${text}</p>
        ${typeName ? `<label class="f"><span>${t('Type')} <b class="mono">${esc(typeName)}</b> ${t('to confirm')}</span><input type="text" id="cfType" autocomplete="off"></label>` : ''}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn ${danger ? 'danger solid' : 'primary'}" id="cfOk" ${typeName ? 'disabled' : ''}>${esc(okText || t('OK'))}</button>`,
      onClose: () => { if (!done) res(false); }
    });
    if (typeName) m.$('#cfType').oninput = e => m.$('#cfOk').disabled = e.target.value !== typeName;
    m.$('#cfOk').onclick = () => { done = true; m.close(); res(typeName ? m.$('#cfType')?.value || typeName : true); };
  });
}

function sw(id, label, sub, checked) {
  return `<label class="switch"><input type="checkbox" id="${id}" ${checked ? 'checked' : ''}><span class="sw"></span><span class="lbl"><b>${label}</b>${sub ? `<small>${sub}</small>` : ''}</span></label>`;
}

function field(label, input, help) {
  return `<label class="f"><span>${label}</span>${input}${help ? `<small>${help}</small>` : ''}</label>`;
}

function emptyState(ic, title, text, btn) {
  return `<div class="empty"><div class="ic"><i data-i="${ic}"></i></div><b>${title}</b><p>${text}</p>${btn || ''}</div>`;
}

function usageBar(used, total, cls = '') {
  const p = total ? Math.min(100, used / total * 100) : 0;
  const k = p > 90 ? 'bad' : p > 80 ? 'warn' : '';
  return `<div class="bar ${k} ${cls}"><div style="width:${p.toFixed(1)}%"></div></div>`;
}

function healthPill(h) {
  const k = h === 'ONLINE' ? 'good' : (h === 'DEGRADED' ? 'warn' : 'bad');
  return `<span class="pill ${k}"><span class="dot ${k}"></span>${t(h === 'ONLINE' ? 'Healthy' : h === 'DEGRADED' ? 'Degraded' : h)}</span>`;
}

// copy to the clipboard; the old way works on http, the new way needs https and permission
function copyText(txt) {
  const old = () => {
    const ta = document.createElement('textarea'); ta.value = txt; ta.style.cssText = 'position:fixed;opacity:0';
    document.body.appendChild(ta); ta.select();
    let done = false; try { done = document.execCommand('copy'); } catch (e) { }
    ta.remove();
    toast(done ? t('Copied') : t('Select the text and copy it yourself'), done ? '' : 'bad');
  };
  if (navigator.clipboard && window.isSecureContext) navigator.clipboard.writeText(txt).then(() => toast(t('Copied')), old);
  else old();
}
document.addEventListener('click', e => { const c = e.target.closest('.copy'); if (c) copyText(c.dataset.copy || c.textContent.trim()); });

// the path as links: each part opens that folder (attr is where the path goes)
function crumbs(path, attr, label = (x, i) => x) {
  const parts = path.split('/').filter(Boolean);
  return parts.map((x, i) => `<a data-${attr}="${esc('/' + parts.slice(0, i + 1).join('/'))}">${esc(label(x, i))}</a>`).join('<span class="dim"> / </span>');
}

// ---------- folder and file picker ----------
function pickFolder(start, cb) { pickPath(start && start.startsWith('/mnt') ? start : '/mnt', '', cb); }
function pickFile(start, ext, cb) { pickPath(start && start.startsWith('/mnt') ? start.replace(/\/[^/]*\.[a-z0-9]+$/i, '') : '/mnt', ext, cb); }
function pickPath(cur, ext, cb) {
  const m = modal({
    title: ext ? t('Choose a file') : t('Choose a folder'), icon: 'folder', size: 'lg',
    body: `<div class="crumbs" id="fpCrumbs"></div><div class="folder-list" id="fpList"></div>
      ${ext ? `<p class="muted small">${t('Put ISO files in a share first, then pick them here.')}</p>` : `<div class="input-row mt"><input type="text" id="fpNew" placeholder="${t('New folder name')}"><button class="btn" id="fpMk"><i data-i="plus"></i>${t('Create')}</button></div>`}`,
    foot: `<span class="left muted small mono" id="fpCur"></span><button class="btn" data-close>${t('Cancel')}</button>${ext ? '' : `<button class="btn primary" id="fpOk">${t('Choose this folder')}</button>`}`
  });
  async function load(p) {
    try {
      const r = await api('browse?path=' + encodeURIComponent(p) + (ext ? '&ext=' + encodeURIComponent(ext) : ''));
      cur = r.path;
      m.$('#fpCrumbs').innerHTML = crumbs(cur, 'p');
      const up = cur !== '/mnt' ? `<div data-p="${esc(cur.split('/').slice(0, -1).join('/') || '/mnt')}"><i data-i="back"></i>..</div>` : '';
      const dirs = r.dirs.map(d => `<div data-p="${esc(cur + '/' + d)}"><i data-i="folder"></i>${esc(d)}</div>`).join('');
      const files = ext ? (r.files || []).map(f => `<div data-f="${esc(cur + '/' + f)}"><i data-i="disk"></i><b>${esc(f)}</b></div>`).join('') : '';
      m.$('#fpList').innerHTML = up + dirs + files || `<div class="muted" style="cursor:default">${t('No folders here')}</div>`;
      m.$('#fpCur').textContent = cur;
      if (!ext) m.$('#fpOk').disabled = cur === '/mnt';
      hydrateIcons(m.el);
      m.$$('[data-p]').forEach(el => el.onclick = () => load(el.dataset.p));
      m.$$('[data-f]').forEach(el => el.onclick = () => { cb(el.dataset.f); m.close(); });
    } catch (e) { toast(e.message, 'bad'); }
  }
  if (!ext) {
    m.$('#fpMk').onclick = () => {
      const n = m.$('#fpNew').value.trim();
      if (!n || n.includes('/') || n.includes('\\')) return;
      cb(cur + '/' + n); m.close();
    };
    m.$('#fpNew').onkeydown = e => { if (e.key === 'Enter') { e.preventDefault(); m.$('#fpMk').click(); } };
    m.$('#fpOk').onclick = () => { cb(cur); m.close(); };
  }
  load(cur);
}

// ---------- sparkline ----------
function spark(canvas, values, max, color) {
  const dpr = window.devicePixelRatio || 1;
  const w = canvas.clientWidth, h = canvas.clientHeight;
  if (!w || !h) return;
  canvas.width = w * dpr; canvas.height = h * dpr;
  const c = canvas.getContext('2d');
  c.scale(dpr, dpr);
  if (values.length < 2) return;
  const m = max || Math.max(1, ...values) * 1.15;
  const step = w / (values.length - 1);
  const pts = values.map((v, i) => [i * step, h - 4 - (v / m) * (h - 8)]);
  const g = c.createLinearGradient(0, 0, 0, h);
  g.addColorStop(0, color + '55'); g.addColorStop(1, color + '00');
  c.beginPath(); c.moveTo(0, h);
  pts.forEach(p => c.lineTo(p[0], p[1]));
  c.lineTo(w, h); c.closePath(); c.fillStyle = g; c.fill();
  c.beginPath();
  pts.forEach((p, i) => i ? c.lineTo(p[0], p[1]) : c.moveTo(p[0], p[1]));
  c.strokeStyle = color; c.lineWidth = 1.6; c.lineJoin = 'round'; c.stroke();
}

function accentColor() { return getComputedStyle(document.documentElement).getPropertyValue('--acc').trim() || '#8b5cf6'; }

// ---------- jobs ----------
const Jobs = {
  list: [], timer: null, open: {}, waiters: {},
  async poll() {
    clearTimeout(this.timer);
    try { this.list = await api('jobs'); } catch (e) { if (App.loggedIn) this.timer = setTimeout(() => this.poll(), 5000); return; }
    const running = this.list.filter(j => j.status === 'running').length;
    const c = $('#jobsCount'); c.hidden = !running; c.textContent = running;
    for (const j of this.list) {
      if (j.status !== 'running' && this.waiters[j.id]) { const w = this.waiters[j.id]; delete this.waiters[j.id]; w(j); }
    }
    if (!$('#drawer').hidden) this.render();
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.poll(), running || Object.keys(this.waiters).length ? 1500 : 6000);
  },
  // watch a job; resolves when done. Shows the drawer.
  watch(job, { show = true } = {}) {
    if (show) { this.open[job.id] = true; this.show(); }
    return new Promise(res => { this.waiters[job.id] = res; this.poll(); });
  },
  show() { clearTimeout(this.hideTimer); $('#drawer').hidden = false; this.render(); },
  render() {
    const el = $('#jobList');
    if (!this.list.length) { el.innerHTML = `<div class="empty small"><b>${t('No tasks yet')}</b><p>${t('Installs, updates and other long jobs show up here.')}</p></div>`; return; }
    el.innerHTML = this.list.map(j => {
      const st = j.status === 'running' ? '<span class="spinner sm"></span>' : j.status === 'done' ? '<i data-i="check" class="ok-t"></i>' : '<i data-i="alert" class="bad-t"></i>';
      return `<div class="job"><div class="job-top" data-j="${j.id}">${st}<b>${esc(tJob(j.title))}</b><span class="dim small">${ago(j.started)}</span></div>
        ${this.open[j.id] ? `<pre>${esc((j.log || []).join('\n'))}</pre>` : ''}</div>`;
    }).join('');
    hydrateIcons(el);
    $$('.job-top', el).forEach(x => x.onclick = () => { this.open[x.dataset.j] = !this.open[x.dataset.j]; this.render(); });
    $$('pre', el).forEach(p => p.scrollTop = p.scrollHeight);
  }
};

async function runJob(promise, okMsg) {
  const job = await promise;
  if (!job || !job.id) return true;
  const res = await Jobs.watch(job);
  if (res.status === 'done') {
    if (okMsg) toast(okMsg);
    // the Tasks panel closes by itself after a good result, unless another task still runs
    clearTimeout(Jobs.hideTimer);
    Jobs.hideTimer = setTimeout(() => { if (!Jobs.list.some(j => j.status === 'running')) $('#drawer').hidden = true; }, 2500);
    return true;
  }
  toast(t('Task failed') + ': ' + tJob(res.title), 'bad');
  return false;
}

// ---------- logo (follows accent colour and light/dark) ----------
let logoN = 0;
function logoSVG(size) {
  const id = 'lm' + (++logoN);
  return `<svg class="logo" width="${size}" height="${size}" viewBox="0 0 100 100" aria-hidden="true">
  <defs><mask id="${id}"><rect width="100" height="100" fill="#fff"/><path d="M8 75 A47 19 -32 0 0 92 25" fill="none" stroke="#000" stroke-width="13" stroke-linecap="round"/></mask></defs>
  <path d="M8 75 A47 19 -32 0 1 92 25" fill="none" stroke="var(--acc)" stroke-width="6.5" stroke-linecap="round"/>
  <g mask="url(#${id})" fill="var(--logo-bar)"><rect x="25" y="25" width="50" height="14.5" rx="4.5"/><rect x="25" y="42.75" width="50" height="14.5" rx="4.5"/><rect x="25" y="60.5" width="50" height="14.5" rx="4.5"/></g>
  <g fill="var(--acc)"><circle cx="66" cy="32.25" r="3.3"/><circle cx="66" cy="50" r="3.3"/></g>
  <path d="M8 75 A47 19 -32 0 0 92 25" fill="none" stroke="var(--acc)" stroke-width="6.5" stroke-linecap="round"/></svg>`;
}

// ---------- look: theme (dark / light / auto) and accent colour ----------
const ACCENTS = {
  violet: ['#8b5cf6', '#a78bfa'], indigo: ['#6366f1', '#a5b4fc'], blue: ['#3b82f6', '#93c5fd'], sky: ['#0ea5e9', '#7dd3fc'],
  cyan: ['#06b6d4', '#67e8f9'], teal: ['#14b8a6', '#5eead4'], green: ['#22c55e', '#86efac'], lime: ['#84cc16', '#bef264'],
  yellow: ['#eab308', '#fde047'], orange: ['#f97316', '#fdba74'], red: ['#ef4444', '#fca5a5'], pink: ['#ec4899', '#f9a8d4'],
  rose: ['#f43f5e', '#fda4af'], slate: ['#64748b', '#cbd5e1'],
};
const LOOK = { theme: 'dark', accent: 'violet' };
const darkQuery = window.matchMedia('(prefers-color-scheme: dark)');
function applyLook(theme, accent) {
  if (theme) LOOK.theme = theme;
  if (accent && ACCENTS[accent]) LOOK.accent = accent;
  const mode = LOOK.theme === 'auto' ? (darkQuery.matches ? 'dark' : 'light') : LOOK.theme;
  const root = document.documentElement;
  root.dataset.theme = mode;
  const [a, a2] = ACCENTS[LOOK.accent] || ACCENTS.violet;
  const rgb = [1, 3, 5].map(i => parseInt(a.slice(i, i + 2), 16)).join(',');
  root.style.setProperty('--acc', a);
  root.style.setProperty('--acc2', mode === 'light' ? a : a2);
  root.style.setProperty('--acc-bg', `rgba(${rgb},${mode === 'light' ? .12 : .15})`);
  const tc = document.querySelector('meta[name=theme-color]'); if (tc) tc.content = mode === 'light' ? '#f4f4f7' : '#0b0b10';
  root.style.setProperty('--on-acc', ['yellow', 'lime'].includes(LOOK.accent) ? '#18181b' : '#fff');
  try { localStorage.setItem('nasLook', JSON.stringify(LOOK)); } catch (e) { }
}
darkQuery.addEventListener('change', () => { if (LOOK.theme === 'auto') applyLook(); });
// apply the last look right away so there is no flash before the server answers
try { const l = JSON.parse(localStorage.getItem('nasLook') || '{}'); applyLook(l.theme, l.accent); } catch (e) { applyLook(); }
