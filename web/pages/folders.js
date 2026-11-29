// Storage page for a NAS that runs in a container: the host owns the disks,
// we show the storage that the host gives us (mounts under /mnt).
Pages.folders = {
  async show(el) {
    App.actions(`<button class="btn" id="fHelp"><i data-i="info"></i>${t('How to add storage')}</button><button class="btn primary" id="fNew"><i data-i="plus"></i>${t('New folder')}</button>`);
    let r;
    try { r = await api('volumes'); } catch (e) { render(el, emptyState('alert', t('Could not load'), esc(e.message))); return; }
    $('#fHelp').onclick = () => this.help();
    $('#fNew').onclick = () => this.newFolder('/mnt');
    const mounts = r.volumes.filter(v => !v.root);
    const local = r.volumes.filter(v => v.root);
    render(el, `<div class="alert info"><i data-i="info"></i><div class="grow">${t('This NAS runs in a container. The host (for example Proxmox) manages the disks and ZFS. Here you share the storage and run apps.')}</div></div>
      ${mounts.length ? `<div class="stack">${mounts.map((v, i) => `<div class="card">
        <div class="pool-head"><div class="ic"><i data-i="pool"></i></div>
          <div style="flex:1;min-width:0"><div class="row wrap"><h3>${esc(v.path)}</h3>${v.writable ? `<span class="pill good"><span class="dot good"></span>${t('Ready')}</span>` : `<span class="pill warn"><span class="dot warn"></span>${t('Read only')}</span>`}</div>
          <div class="muted small mono">${esc(v.source)} · ${esc(v.fs)}</div></div>
          <button class="btn sm" data-share="${i}"><i data-i="share"></i>${t('Share')}</button>
          <button class="btn sm" data-sub="${i}"><i data-i="plus"></i>${t('Folder')}</button></div>
        <div class="pool-nums"><div><b>${fmtBytes(v.used)}</b><span>${t('Used')}</span></div><div><b>${fmtBytes(v.free)}</b><span>${t('Free')}</span></div><div><b>${fmtBytes(v.size)}</b><span>${t('Size')}</span></div></div>
        ${usageBar(v.used, v.size, 'lg')}
        ${v.writable ? '' : `<div class="alert warn mt"><i data-i="lock"></i><div class="grow">${t('The NAS cannot write here. Run this on the host to fix it:')}<div class="copy mono mt" style="margin-top:6px">chown 100000:100000 ${esc(v.source.startsWith('/') ? v.source : '<' + t('folder on the host') + '>')} && chmod 2777 ${esc(v.source.startsWith('/') ? v.source : '<' + t('folder on the host') + '>')}</div></div></div>`}
      </div>`).join('')}</div>`
      : emptyState('pool', t('No storage from the host yet'), t('Give this container a disk or folder from the host. Then it shows up here and you can share it.'), `<button class="btn primary" id="fHelp2"><i data-i="info"></i>${t('How to add storage')}</button>`)}
      <div class="card mt"><h3><i data-i="folder"></i>${t('Folders on the container disk')}<small>${fmtBytes(r.root.free)} ${t('free')}</small></h3>
        ${local.length ? local.map(v => `<div class="list-item"><div class="ic"><i data-i="folder"></i></div><div class="main"><b>${esc(v.path)}</b><small>${t('Good for app settings, not for many files')}</small></div><button class="btn sm" data-lshare="${esc(v.path)}"><i data-i="share"></i>${t('Share')}</button></div>`).join('')
          : `<div class="muted">${t('Apps can keep their settings here, for example in /mnt/apps.')}</div>`}
      </div>`);
    const h2 = $('#fHelp2'); if (h2) h2.onclick = () => this.help();
    $$('[data-share]', el).forEach(b => b.onclick = () => Pages.shares.edit(null, mounts[b.dataset.share].path));
    $$('[data-sub]', el).forEach(b => b.onclick = () => this.newFolder(mounts[b.dataset.sub].path));
    $$('[data-lshare]', el).forEach(b => b.onclick = () => Pages.shares.edit(null, b.dataset.lshare));
  },
  newFolder(base) {
    const m = modal({
      title: t('New folder'), icon: 'folder',
      body: field(t('Folder'), `<div class="input-row"><input type="text" id="nfPath" value="${esc(base === '/mnt' ? '/mnt/' : base + '/')}"><button class="btn" id="nfPick"><i data-i="folder"></i></button></div>`, t('Must start with /mnt/')),
      foot: `<button class="btn" data-close>${t('Cancel')}</button><button class="btn primary" id="nfOk">${t('Create')}</button>`
    });
    m.$('#nfPick').onclick = () => pickFolder(m.$('#nfPath').value, p => m.$('#nfPath').value = p + '/');
    m.$('#nfOk').onclick = () => busy(m.$('#nfOk'), async () => { await api('folders', { path: m.$('#nfPath').value }); m.close(); toast(t('Folder created')); App.reload(); });
  },
  help() {
    modal({
      title: t('How to add storage'), icon: 'info', size: 'lg',
      body: `<p class="muted" style="margin-top:0">${t('In Proxmox, give this container a disk or a folder. Do this with the container turned off.')}</p>
        <b>${t('Option 1: a new disk (easiest)')}</b>
        <p class="muted">${t('Proxmox > this container > Resources > Add > Mount Point. Choose a storage and size, and as path')} <span class="copy mono">/mnt/data</span>.</p>
        <b>${t('Option 2: an existing folder or ZFS dataset on the host')}</b>
        <p class="muted">${t('Run this on the Proxmox host. Replace 123 with the number of this container and /tank/data with your folder:')}</p>
        <pre class="log copy" data-copy="pct set 123 -mp0 /tank/data,mp=/mnt/data
chown 100000:100000 /tank/data && chmod 2777 /tank/data">pct set 123 -mp0 /tank/data,mp=/mnt/data
chown 100000:100000 /tank/data && chmod 2777 /tank/data</pre>
        <p class="muted small">${t('The second line lets the NAS write in the folder. Click the box to copy.')}</p>
        <b>${t('Snapshots and disk health')}</b>
        <p class="muted">${t('With ZFS on the host, make snapshots in Proxmox or with a tool like Sanoid on the host. Disk health is also checked on the host.')}</p>`,
      foot: `<button class="btn" data-close>${t('Close')}</button>`
    });
  }
};
