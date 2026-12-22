const tf2 = (a, b) => tf('{x} of {y} done', a, b);
Pages.overview = {
  hist: [],
  async show(el) {
    let o;
    try { o = await api('overview'); } catch (e) { render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    const hr = new Date().getHours();
    const greet = hr < 6 ? t('Good night') : hr < 12 ? t('Good morning') : hr < 18 ? t('Good afternoon') : t('Good evening');
    const temp = o.temps && o.temps[0] ? `${o.temps[0].c.toFixed(0)}°C` : '';
    const host = o.hostname;
    const ip = (o.ips || [])[0] || host;
    render(el, `
      <div class="row wrap" style="margin:6px 0 20px">
        <div><div style="font-size:22px;font-weight:650">${greet}</div>
        <div class="muted">${t('Everything about')} <b>${esc(host)}</b> ${t('at a glance')}.</div></div>
      </div>
      <div id="ovStart"></div>
      <div id="ovAlerts"></div>
      <div class="grid g4">
        <div class="card stat chart"><div class="k"><i data-i="cpu"></i>${t('Processor')}</div><div class="v" id="sCpu">-</div><div class="s">${o.cores} ${t('threads')}${temp ? ' · ' + temp : ''}</div><canvas id="cCpu"></canvas></div>
        <div class="card stat chart"><div class="k"><i data-i="memory"></i>${t('Memory')}</div><div class="v" id="sMem">-</div><div class="s">${fmtBytes(o.memTotal)} ${t('total')}</div><canvas id="cMem"></canvas></div>
        <div class="card stat chart"><div class="k"><i data-i="network"></i>${t('Network')}</div><div class="v" id="sNet">-</div><div class="s" id="sNet2">-</div><canvas id="cNet"></canvas></div>
        <div class="card stat chart"><div class="k"><i data-i="disk"></i>${t('Disk activity')}</div><div class="v" id="sIo">-</div><div class="s" id="sIo2">-</div><canvas id="cIo"></canvas></div>
      </div>
      <div class="grid g3 mt">
        <div class="card" style="grid-column:span 2">
          <h3><i data-i="pool"></i>${t('Storage')}<span class="right"><a href="#storage" class="btn sm ghost">${t('Manage')}<i data-i="chevron"></i></a></span></h3>
          <div id="ovPools"></div>
        </div>
        <div class="card">
          <h3><i data-i="info"></i>${t('System')}</h3>
          <dl class="kv">
            <dt>${t('Name')}</dt><dd>${esc(host)}</dd>
            <dt>${t('Address')}</dt><dd>${(o.ips || []).map(i => `<span class="copy">${esc(i)}</span>`).join('<br>') || '-'}</dd>
            <dt>${t('Uptime')}</dt><dd>${fmtUptime(o.uptime)}</dd>
            <dt>${t('Processor')}</dt><dd>${esc(o.cpu)}</dd>
            <dt>${t('System')}</dt><dd>${BRAND} ${esc(o.version)}<br><span class="dim small">${esc(o.os)}</span></dd>
          </dl>
        </div>
      </div>
      <div class="grid g3 mt">
        <a class="card list-item" href="#shares" style="border-bottom:1px solid var(--line);text-decoration:none;color:inherit"><div class="ic"><i data-i="share"></i></div><div class="main"><b>${o.shares} ${t(o.shares === 1 ? 'share' : 'shares')}</b><small>${t('Folders for Windows, macOS and Linux')}</small></div><i data-i="chevron" class="dim"></i></a>
        <a class="card list-item" href="#apps" style="border-bottom:1px solid var(--line);text-decoration:none;color:inherit"><div class="ic"><i data-i="box"></i></div><div class="main"><b>${o.containers ? tf('{x} of {y} apps running', o.running, o.containers) : t('No apps yet')}</b><small>${o.containers ? t('Your apps') : t('Install apps from the app store')}</small></div><i data-i="chevron" class="dim"></i></a>
        <a class="card list-item" href="${FEAT.disks ? '#disks' : '#storage'}" style="border-bottom:1px solid var(--line);text-decoration:none;color:inherit"><div class="ic"><i data-i="disk"></i></div><div class="main">${FEAT.disks ? `<b>${o.disks} ${t(o.disks === 1 ? 'disk' : 'disks')}</b><small>${t('Health and temperature')}</small>` : `<b>${(o.volumes || []).length} ${t('storage folders')}</b><small>${t('Disks are managed by the host')}</small>`}</div><i data-i="chevron" class="dim"></i></a>
      </div>
      <div class="card mt">
        <h3><i data-i="globe"></i>${t('Connect from your computer')}</h3>
        <div class="connect">
          <div><span><i data-i="windows" style="width:14px;height:14px"></i> Windows</span><div class="copy">\\\\${esc(ip)}</div><small class="dim">${t('Type this in the File Explorer address bar')}</small></div>
          <div><span><i data-i="apple" style="width:14px;height:14px"></i> macOS</span><div class="copy">smb://${esc(ip)}</div><small class="dim">${t('Finder > Go > Connect to Server')}</small></div>
          <div><span><i data-i="linux" style="width:14px;height:14px"></i> Linux</span><div class="copy">smb://${esc(ip)}</div>${FEAT.nfs ? `<small class="dim">${t('Or NFS')}: <span class="copy">${esc(ip)}:/mnt/...</span></small>` : `<small class="dim">${t('Files app > Other locations')}</small>`}</div>
        </div>
      </div>`);
    this.start(o);
    const al = o.alerts || [];
    if (App.hello.update) al.unshift({ level: 'good', text: t('A new version of') + ' ' + BRAND + ' ' + t('is available.'), link: '#power' });
    if (FEAT.disks && !o.pools.length && !al.length) al.unshift({ level: 'info', text: t('You have no storage pool yet. Create one to start storing files.'), link: '#storage' });
    render($('#ovAlerts'), al.map(a => `<div class="alert ${a.level}"><i data-i="${a.level === 'info' ? 'info' : a.level === 'good' ? 'sparkle' : 'alert'}"></i><div class="grow">${esc(a.text)}</div>${a.link ? `<a class="btn sm" href="${esc(a.link)}">${t('Open')}</a>` : ''}</div>`).join(''));
    if (!FEAT.disks) {
      const vols = (o.volumes || []).filter(v => !v.root);
      render($('#ovPools'), vols.length ? vols.map(v => `<div style="margin-bottom:16px"><div class="row" style="margin-bottom:8px"><b>${esc(v.path)}</b>${v.writable ? '' : `<span class="pill warn">${t('Read only')}</span>`}<span class="spacer"></span><span class="muted small">${fmtBytes(v.used)} ${t('of')} ${fmtBytes(v.size)}</span></div>${usageBar(v.used, v.size, 'lg')}</div>`).join('')
        : `<div class="muted">${t('No storage from the host yet.')} <a href="#storage">${t('How to add storage')}</a></div>`);
    } else render($('#ovPools'), o.pools.length ? o.pools.map(p => {
      const total = p.used + p.avail;
      return `<div style="margin-bottom:16px"><div class="row" style="margin-bottom:8px"><b>${esc(p.name)}</b>${healthPill(p.health)}<span class="dim small">${esc(p.layout)}</span><span class="spacer"></span><span class="muted small">${fmtBytes(p.used)} ${t('of')} ${fmtBytes(total)}</span></div>${usageBar(p.used, total, 'lg')}</div>`;
    }).join('') : `<div class="muted">${t('No pools yet.')} <a href="#storage">${t('Create a pool')}</a></div>`);
    this.hist = [];
    await this.tick();
    App.every(2000, () => this.tick());
  },
  async tick() {
    const since = this.hist.length ? this.hist[this.hist.length - 1].t : Math.floor(Date.now() / 1000) - 180;
    let s;
    try { s = await api('stats?since=' + since); } catch (e) { return; }
    this.hist = this.hist.concat(s).slice(-90);
    const h = this.hist, last = h[h.length - 1];
    if (!last || !$('#sCpu')) return;
    const acc = accentColor();
    $('#sCpu').innerHTML = `${last.cpu.toFixed(0)}<small>%</small>`;
    $('#sMem').innerHTML = `${last.mem.toFixed(0)}<small>%</small>`;
    $('#sNet').innerHTML = `${fmtRate(last.rx + last.tx)}`;
    $('#sNet2').textContent = `↓ ${fmtRate(last.rx)}  ↑ ${fmtRate(last.tx)}`;
    $('#sIo').innerHTML = `${fmtRate(last.rd + last.wr)}`;
    $('#sIo2').textContent = `${t('read')} ${fmtRate(last.rd)} · ${t('write')} ${fmtRate(last.wr)}`;
    spark($('#cCpu'), h.map(x => x.cpu), 100, acc);
    spark($('#cMem'), h.map(x => x.mem), 100, '#60a5fa');
    spark($('#cNet'), h.map(x => x.rx + x.tx), 0, '#34d399');
    spark($('#cIo'), h.map(x => x.rd + x.wr), 0, '#fbbf24');
  },
  // "Get started": the first steps for a new NAS, with a button for each
  async start(o) {
    const box = $('#ovStart'); if (!box || App.hello.tourDone || App.hello.viewer) return;
    const [users, shares, apps, tf] = await Promise.all([api('users').then(u => u.filter(x => !x.admin)).catch(() => []), api('shares').catch(() => []), api('apps').catch(() => []), api('account/2fa').catch(() => ({}))]);
    if (!box.isConnected) return;
    const nShares = (Array.isArray(shares) ? shares : shares.shares || []).length;
    const storage = FEAT.disks ? o.pools.length > 0 || (o.mounts || []).length > 0 : (o.volumes || []).some(v => !v.root);
    const steps = [
      { done: !App.hello.defaultPw, icon: 'key', title: t('Choose your password'), text: App.hello.linuxSync ? t('One password for everything: this page, network drives and Linux (SSH). They always stay the same.') : t('For this page and for network drives.'), go: 'system', btn: t('Change password') },
      { done: storage, icon: 'pool', title: FEAT.disks ? t('Make storage') : t('Add storage'), text: FEAT.disks ? t('Choose your disks and how they protect each other. This is where your files live.') : t('Give this container a folder or disk from the host.'), go: 'storage', btn: FEAT.disks ? t('Create pool') : t('How to add storage') },
      { done: users.length > 0, icon: 'users', title: t('Add people'), text: t('Make a user for everyone who may open the files, for example yourself and your family.'), go: 'users', btn: t('Add user') },
      { done: nShares > 0, icon: 'share', title: t('Share a folder'), text: t('A shared folder shows up on your Windows, Mac or Linux computer, like a USB stick in the network.'), go: 'shares', btn: t('New share') },
      { done: apps.length > 0, icon: 'store', title: t('Install an app'), text: t('For example Jellyfin for films, Immich for photos or Nextcloud for your own cloud.'), go: 'store', btn: t('Open app store'), optional: true },
      { done: !!tf.on, icon: 'shield', title: t('Make the login safer'), text: t('Turn on two-step login: a code from your phone on top of your password.'), go: 'system', btn: t('Settings'), optional: true },
    ];
    const done = steps.filter(x => x.done).length, next = steps.find(x => !x.done);
    render(box, `<div class="card getstart mt" style="margin-bottom:16px">
      <div class="row wrap"><h3 style="margin:0"><i data-i="sparkle"></i>${t('Get started')}</h3><span class="dim small">${tf2(done, steps.length)}</span><span class="spacer"></span><button class="btn sm ghost" id="gsHide">${t('Hide')}</button></div>
      <div class="bar" style="margin:12px 0 6px"><div style="width:${done / steps.length * 100}%"></div></div>
      ${steps.map((x, i) => `<div class="gs-step ${x.done ? 'done' : ''} ${x === next ? 'next' : ''}">
        <span class="gs-n">${x.done ? '<i data-i="check"></i>' : i + 1}</span>
        <div style="flex:1;min-width:0"><b>${x.title}${x.optional ? ` <span class="dim small">(${t('optional')})</span>` : ''}</b><small class="muted">${x.text}</small></div>
        ${x.done ? '' : `<a class="btn sm ${x === next ? 'primary' : ''}" href="#${x.go}">${x.btn}</a>`}</div>`).join('')}
      ${!next ? `<div class="alert good mt"><i data-i="check"></i><div class="grow">${t('All done! Your NAS is ready.')}</div><button class="btn sm" id="gsDone">${t('Close')}</button></div>` : ''}
    </div>`);
    const hide = async () => { await api('system', { tourDone: true }); App.hello.tourDone = true; box.innerHTML = ''; toast(t('You can find these steps again in Settings.')); };
    $('#gsHide').onclick = hide; const d = $('#gsDone'); if (d) d.onclick = hide;
  },
};
