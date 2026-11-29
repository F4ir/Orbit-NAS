// Virtual machines (KVM via libvirt). Only on a computer, server or VM, not in a container.

function pickFile(start, ext, cb) {
  let cur = start && start.startsWith('/mnt') ? start.replace(/\/[^/]*\.[a-z0-9]+$/i, '') : '/mnt';
  const m = modal({
    title: t('Choose a file'), icon: 'folder', size: 'lg',
    body: `<div class="crumbs" id="pfCrumbs"></div><div class="folder-list" id="pfList"></div>
      <p class="muted small">${t('Put ISO files in a share first, then pick them here.')}</p>`,
    foot: `<button class="btn" data-close>${t('Cancel')}</button>`
  });
  async function load(p) {
    try {
      const r = await api('browse?ext=' + encodeURIComponent(ext) + '&path=' + encodeURIComponent(p));
      cur = r.path;
      const parts = cur.split('/').filter(Boolean);
      m.$('#pfCrumbs').innerHTML = parts.map((x, i) => `<a data-p="/${parts.slice(0, i + 1).join('/')}">${esc(x)}</a>`).join('<span class="dim">/</span>');
      const up = cur !== '/mnt' ? `<div data-p="${esc(cur.split('/').slice(0, -1).join('/') || '/mnt')}"><i data-i="back"></i>..</div>` : '';
      const dirs = r.dirs.map(d => `<div data-p="${esc(cur + '/' + d)}"><i data-i="folder"></i>${esc(d)}</div>`).join('');
      const files = (r.files || []).map(f => `<div data-f="${esc(cur + '/' + f)}"><i data-i="disk"></i><b>${esc(f)}</b></div>`).join('');
      m.$('#pfList').innerHTML = up + dirs + files || `<div class="muted" style="cursor:default">${t('No folders here')}</div>`;
      hydrateIcons(m.el);
      $$('[data-p]', m.el).forEach(el => el.onclick = () => load(el.dataset.p));
      $$('[data-f]', m.el).forEach(el => el.onclick = () => { cb(el.dataset.f); m.close(); });
    } catch (e) { toast(e.message, 'bad'); }
  }
  load(cur);
}

const fmtMem = mb => mb >= 1024 ? (mb / 1024).toFixed(mb % 1024 ? 1 : 0) + ' GB' : mb + ' MB';

Pages.vms = {
  async show(el) {
    let r;
    try { r = await api('vms'); } catch (e) { render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    this.data = r;
    if (r.container) { render(el, emptyState('monitor', t('Not available in a container'), t('Virtual machines need direct access to the processor. Make them in Proxmox instead.'))); return; }
    if (!r.installed || !r.active) {
      render(el, `${!r.kvm ? `<div class="alert warn"><i data-i="alert"></i><div>${t('This processor does not offer virtualization (KVM). Turn on VT-x / AMD-V in the BIOS. In a Proxmox VM, set the CPU type to "host".')}</div></div>` : ''}
        ${emptyState('monitor', t('Virtual machines'), t('Run Windows, Linux or other systems on your NAS. You see their screen right here in the browser. This installs about 300 MB of extra software.'), `<button class="btn primary" id="vmOn" ${r.kvm ? '' : 'disabled'}><i data-i="power"></i>${t('Turn on virtual machines')}</button>`)}`);
      const b = $('#vmOn'); if (b) b.onclick = () => busy(b, async () => { if (await runJob(api('vms/enable', {}), t('Virtual machines are on'))) App.reload(); });
      return;
    }
    App.actions(`<button class="btn primary" id="vmNew"><i data-i="plus"></i>${t('New VM')}</button>`);
    $('#vmNew').onclick = () => this.create();
    if (!r.vms.length) { render(el, emptyState('monitor', t('No VMs yet'), t('Make your first VM. You need an ISO file of the system you want to install, for example Ubuntu or Windows.'), `<button class="btn primary" id="vmNew2"><i data-i="plus"></i>${t('New VM')}</button>`)); $('#vmNew2').onclick = () => this.create(); return; }
    render(el, `<div class="apps-grid">${r.vms.map((v, i) => {
      const run = v.state === 'running';
      const st = run ? `<span class="pill good"><span class="dot good"></span>${t('Running')}</span>` : v.state === 'paused' ? `<span class="pill warn">${t('Paused')}</span>` : `<span class="pill"><span class="dot"></span>${t('Stopped')}</span>`;
      const disk = v.disks.find(d => d.device === 'disk');
      const cd = v.disks.find(d => d.device === 'cdrom');
      return `<div class="app-card"><div class="app-top"><div class="app-ic" style="background:var(--acc-bg);color:var(--acc2)"><i data-i="monitor"></i></div>
        <div style="flex:1;min-width:0"><b>${esc(v.name)}</b><small>${v.cpus} ${t('cores')} · ${fmtMem(v.memoryMB)}${disk && disk.size ? ' · ' + fmtBytes(disk.size, 0) : ''}</small></div>${st}</div>
        <div class="app-desc">${v.ips.length ? `<span class="copy mono">${esc(v.ips[0])}</span>` : ''}${cd && cd.source ? `<div class="dim small">ISO: ${esc(cd.source.split('/').pop())}</div>` : ''}${v.autostart ? `<div class="dim small">${t('Starts with the NAS')}</div>` : ''}</div>
        <div class="app-actions">
          ${run ? `<button class="btn sm primary" data-con="${i}"><i data-i="monitor"></i>${t('Screen')}</button><button class="btn sm" data-a="shutdown" data-n="${i}"><i data-i="stop"></i>${t('Shut down')}</button>`
               : `<button class="btn sm primary" data-a="start" data-n="${i}"><i data-i="play"></i>${t('Start')}</button>`}
          <span class="spacer"></span><button class="icon-btn" data-m="${i}"><i data-i="more"></i></button>
        </div></div>`;
    }).join('')}</div>
    <p class="muted small mt">${t('Tip: "Shut down" asks the system inside the VM to turn off. If it does not react, use "Force off" in the menu.')}</p>`);
    $$('[data-a]', el).forEach(b => b.onclick = () => busy(b, async () => { await api('vms/action', { name: r.vms[b.dataset.n].name, action: b.dataset.a }); toast(t('Done')); setTimeout(() => App.reload(), 1500); }));
    $$('[data-con]', el).forEach(b => b.onclick = () => this.console(r.vms[b.dataset.con].name));
    $$('[data-m]', el).forEach(b => b.onclick = () => this.menu(b, r.vms[b.dataset.m]));
    App.every(10000, async () => { if ($('#modalRoot').children.length || $('.pop-menu')) return; try { const n = await api('vms'); if (JSON.stringify(n.vms) !== JSON.stringify(this.data.vms)) this.show(el); } catch (e) { } });
  },

  console(name) { window.open('console.html?vm=' + encodeURIComponent(name), 'vm-' + name, 'width=1100,height=760'); },

  menu(btn, v) {
    const run = v.state === 'running';
    const act = async (a, msg, extra) => { try { await api('vms/action', { name: v.name, action: a, ...(extra || {}) }); toast(msg || t('Done')); setTimeout(() => App.reload(), 1200); } catch (e) { toast(e.message, 'bad'); } };
    const cd = v.disks.find(d => d.device === 'cdrom');
    popMenu(btn, [
      run ? { icon: 'restart', label: t('Restart'), run: () => act('reboot') } : null,
      run ? { icon: 'power', label: t('Force off'), danger: true, run: async () => { if (await confirmBox({ title: t('Force off'), text: t('Like pulling the plug. Unsaved work in the VM is lost.'), ok: t('Force off'), danger: true })) act('poweroff'); } } : null,
      !run ? { icon: 'edit', label: t('Processors and memory'), run: () => this.edit(v) } : null,
      cd ? { icon: 'disk', label: cd.source ? t('Eject ISO') : t('Insert ISO'), run: () => cd.source ? act('iso', t('ISO ejected'), { iso: '' }) : pickFile('/mnt', '.iso', p => act('iso', t('ISO inserted'), { iso: p })) } : null,
      { icon: 'clock', label: v.autostart ? t('Do not start with the NAS') : t('Start with the NAS'), run: () => act(v.autostart ? 'noautostart' : 'autostart') },
      { icon: 'camera', label: t('Snapshots'), run: () => this.snapshots(v) },
      { icon: 'copy', label: t('Clone'), disabled: run, run: () => this.clone(v) },
      { icon: 'cpu', label: t('USB and PCI devices'), run: () => this.devices(v) },
      '-',
      { icon: 'trash', label: t('Delete VM'), danger: true, run: () => {
        const m = modal({
          title: t('Delete VM') + ' ' + v.name, icon: 'trash',
          body: `<p class="muted" style="margin-top:0">${t('The VM is turned off and removed.')}</p>${sw('vmDelDisk', t('Also delete its disk'), t('Everything inside the VM is lost.'), false)}`,
          foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn danger solid" id="vmDelOk">${t('Delete')}</button>`
        });
        m.$('#vmDelOk').onclick = () => busy(m.$('#vmDelOk'), async () => { await api('vms/action', { name: v.name, action: 'delete', deleteDisks: m.$('#vmDelDisk').checked }); m.close(); toast(t('VM deleted')); App.reload(); });
      } },
    ]);
  },

  async snapshots(v) {
    let r;
    try { r = await api('vms/snapshots?name=' + encodeURIComponent(v.name)); } catch (e) { toast(e.message, 'bad'); return; }
    const run = v.state === 'running';
    const m = modal({ title: t('Snapshots') + ' · ' + v.name, icon: 'camera', size: 'lg',
      body: !r.supported ? `<div class="alert info"><i data-i="info"></i><div>${t('Snapshots work when the VM is stored on a ZFS pool. New VMs on a pool get them automatically.')}</div></div>`
        : `<p class="muted" style="margin-top:0">${t('A snapshot saves the whole VM (disk and settings). Going back needs the VM to be shut down.')}</p>
          ${run ? `<div class="alert warn"><i data-i="alert"></i><div>${t('The VM is running. A snapshot now is like pulling the plug at that moment. Shut it down first for the safest snapshot.')}</div></div>` : ''}
          ${r.snapshots.length ? r.snapshots.slice().reverse().map(s => `<div class="list-item"><div class="ic"><i data-i="camera"></i></div><div class="main"><b>${esc(s.snap)}</b><small>${fmtDate(s.created)} · ${fmtBytes(s.used)}</small></div>
            <button class="btn sm" data-rb="${esc(s.snap)}" ${run ? 'disabled' : ''}><i data-i="undo"></i>${t('Go back')}</button><button class="icon-btn" data-del="${esc(s.snap)}"><i data-i="trash"></i></button></div>`).join('')
            : `<div class="muted">${t('No snapshots yet')}</div>`}`,
      foot: `<button class="btn" data-close>${t('Close')}</button>${r.supported ? `<button class="btn primary" id="vsTake"><i data-i="camera"></i>${t('Take snapshot')}</button>` : ''}` });
    const act = (action, snap) => api('vms/snapshots', { name: v.name, action, snap });
    const t2 = m.$('#vsTake'); if (t2) t2.onclick = () => busy(t2, async () => { await act('take', ''); toast(t('Snapshot taken')); m.close(); this.snapshots(v); });
    m.$$('[data-rb]').forEach(b => b.onclick = async () => {
      if (!(await confirmBox({ title: t('Go back to this snapshot'), text: t('The VM goes back to how it was at that moment. Everything after that is lost.'), ok: t('Go back'), danger: true }))) return;
      try { await act('restore', b.dataset.rb); toast(t('Files restored')); m.close(); App.reload(); } catch (e) { toast(e.message, 'bad'); }
    });
    m.$$('[data-del]').forEach(b => b.onclick = () => busy(b, async () => { await act('delete', b.dataset.del); m.close(); this.snapshots(v); }));
  },

  clone(v) {
    const m = modal({ title: t('Clone') + ' ' + v.name, icon: 'copy',
      body: `<p class="muted" style="margin-top:0">${t('Makes a full copy of this VM with its own disk.')}</p>${field(t('Name of the copy'), `<input type="text" id="clName" value="${esc(v.name)}-2">`)}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="clOk">${t('Clone')}</button>` });
    m.$('#clOk').onclick = () => busy(m.$('#clOk'), async () => { const job = await api('vms/clone', { name: v.name, newName: m.$('#clName').value.trim() }); m.close(); if (await runJob(Promise.resolve(job), t('VM cloned'))) App.reload(); });
  },

  async devices(v) {
    let r;
    try { r = await api('vms/devices'); } catch (e) { toast(e.message, 'bad'); return; }
    const usb = r.devices.filter(d => d.type === 'usb'), pci = r.devices.filter(d => d.type === 'pci');
    const row = d => `<label class="switch"><input type="checkbox" data-dev="${esc(d.type)}|${esc(d.id)}" ${d.used === v.name ? 'checked' : ''} ${d.used && d.used !== v.name ? 'disabled' : ''}><span class="sw"></span><span class="lbl"><b>${esc(d.name)}</b><small class="mono">${esc(d.id)}${d.group ? ' · IOMMU ' + esc(d.group) : ''}${d.used && d.used !== v.name ? ' · ' + t('used by') + ' ' + esc(d.used) : ''}</small></span></label>`;
    const m = modal({ title: t('USB and PCI devices') + ' · ' + v.name, icon: 'cpu', size: 'lg',
      body: `<p class="muted" style="margin-top:0">${t('Give a device from the NAS to this VM, like a USB stick, a Zigbee dongle or a graphics card. While the VM has it, the NAS cannot use it.')}</p>
        <b>USB</b>${usb.length ? usb.map(row).join('') : `<div class="muted small">${t('No USB devices found')}</div>`}
        <hr class="sep"><b>PCI (${t('graphics card, sound, network, controllers')})</b>
        ${!r.iommu ? `<div class="alert warn mt"><i data-i="alert"></i><div>${t('IOMMU is off. Turn on VT-d / AMD-Vi in the BIOS to give PCI devices to a VM.')}</div></div>` : ''}
        ${pci.length ? pci.map(row).join('') : `<div class="muted small">${t('No devices found')}</div>`}
        <div class="alert info mt"><i data-i="info"></i><div>${t('PCI devices can only be changed while the VM is shut down. A graphics card often needs extra steps in the VM. This is still beta.')}</div></div>`,
      foot: `<button class="btn" data-close>${t('Close')}</button>` });
    m.$$('[data-dev]').forEach(c => c.onchange = async () => {
      const [type, id] = c.dataset.dev.split('|');
      try { await api('vms/devices', { name: v.name, type, id, attach: c.checked }); toast(t('Saved')); }
      catch (e) { c.checked = !c.checked; toast(e.message, 'bad'); }
    });
  },

  edit(v) {
    const m = modal({
      title: v.name, icon: 'edit',
      body: `<div class="grid g2">${field(t('Processors'), `<input type="number" id="veCpu" min="1" value="${v.cpus}">`)}${field(t('Memory (GB)'), `<input type="number" id="veMem" min="1" value="${Math.max(1, Math.round(v.memoryMB / 1024))}">`)}</div>`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="veOk">${t('Save')}</button>`
    });
    m.$('#veOk').onclick = () => busy(m.$('#veOk'), async () => { await api('vms/action', { name: v.name, action: 'edit', cpus: +m.$('#veCpu').value, memGB: +m.$('#veMem').value }); m.close(); toast(t('Saved')); App.reload(); });
  },

  async create() {
    let pools = [], sys = {};
    try { pools = (await api('pools')).pools; sys = await api('overview'); } catch (e) { }
    const folder = pools[0] ? `/mnt/${pools[0].name}/vms` : '/mnt';
    const maxCpu = sys.cores || 4, maxMem = Math.max(1, Math.floor((sys.memTotal || 8e9) / 1073741824));
    const ifaces = this.data.ifaces || [];
    const m = modal({
      title: t('New VM'), icon: 'monitor', size: 'lg',
      body: `<div class="grid g2">${field(t('Name'), '<input type="text" id="nvName" placeholder="windows11">')}
        ${field(t('System'), `<select id="nvOS"><option value="linux">Linux</option><option value="windows11">Windows 11</option><option value="windows">Windows 10</option><option value="other">${t('Other')}</option></select>`)}</div>
        ${field(t('ISO file'), `<div class="input-row"><input type="text" id="nvISO" placeholder="/mnt/data/isos/ubuntu.iso"><button class="btn" id="nvPick"><i data-i="folder"></i></button></div>`, t('Put ISO files in a share first, then pick them here.'))}
        <div class="grid g3">${field(t('Processors'), `<input type="number" id="nvCpu" min="1" max="${maxCpu}" value="${Math.min(2, maxCpu)}">`, t('This NAS has') + ' ' + maxCpu)}
        ${field(t('Memory (GB)'), `<input type="number" id="nvMem" min="1" max="${maxMem}" value="${Math.min(4, Math.max(1, maxMem - 2))}">`, t('This NAS has') + ' ' + maxMem + ' GB')}
        ${field(t('Disk (GB)'), '<input type="number" id="nvDisk" min="1" value="64">')}</div>
        ${field(t('Where the disk is stored'), `<div class="input-row"><input type="text" id="nvFolder" value="${esc(folder)}"><button class="btn" id="nvFPick"><i data-i="folder"></i></button></div>`)}
        ${field(t('Network'), `<select id="nvNet"><option value="nat">${t('Through the NAS (simple)')}</option>${ifaces.map(i => `<option value="lan:${esc(i)}">${t('Own address in your network')} (${esc(i)})</option>`).join('')}</select>`, t('With an own address other computers can reach the VM. The NAS itself then cannot.'))}
        ${sw('nvUefi', 'UEFI', t('Modern start-up. Leave on unless an old system needs BIOS.'), true)}
        ${sw('nvStart', t('Start right away'), t('The screen opens so you can install the system.'), true)}`,
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="nvOk"><i data-i="plus"></i>${t('Create VM')}</button>`
    });
    m.$('#nvPick').onclick = () => pickFile(m.$('#nvISO').value || '/mnt', '.iso', p => m.$('#nvISO').value = p);
    m.$('#nvFPick').onclick = () => pickFolder(m.$('#nvFolder').value, p => m.$('#nvFolder').value = p);
    m.$('#nvOS').onchange = e => { if (e.target.value === 'windows11') { m.$('#nvMem').value = Math.max(4, +m.$('#nvMem').value); m.$('#nvDisk').value = Math.max(64, +m.$('#nvDisk').value); } };
    m.$('#nvOk').onclick = () => busy(m.$('#nvOk'), async () => {
      const name = m.$('#nvName').value.trim(), start = m.$('#nvStart').checked;
      const job = await api('vms', { name, os: m.$('#nvOS').value, cpus: +m.$('#nvCpu').value, memGB: +m.$('#nvMem').value, diskGB: +m.$('#nvDisk').value,
        folder: m.$('#nvFolder').value.trim(), iso: m.$('#nvISO').value.trim(), network: m.$('#nvNet').value, uefi: m.$('#nvUefi').checked, start });
      m.close();
      if (await runJob(Promise.resolve(job), t('VM created'))) { App.reload(); if (start) setTimeout(() => this.console(name), 1500); }
    });
  }
};
