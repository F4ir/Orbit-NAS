# Orbit NAS

A small, fast NAS system for your own computer, server, VM or Proxmox container.
Think Unraid or TrueNAS, but light: one program of about 11 MB on top of Debian, with a clear web page that also works on your phone.

Try it on a spare disk first, and keep a second copy of everything you do not want to lose. No NAS replaces a backup, but Orbit can make that copy for you.

![Overview](docs/screenshots/overview.png)

| | |
|---|---|
| ![Storage](docs/screenshots/pools.png) | ![Sharing](docs/screenshots/shares.png) |
| ![Backup](docs/screenshots/backup.png) | ![App store](docs/screenshots/app-store.png) |
| ![Settings in light mode](docs/screenshots/settings-light.png) | ![Disk history](docs/screenshots/disk.png) |

## What it does

The menu has seven parts. Each part has its pages as tabs at the top.

**Overview**
- Live charts for processor, memory, network and disks, your storage at a glance, and how to connect from Windows, macOS and Linux.
- A *Get started* list walks you through the first steps.
- One search box (Ctrl+K) finds pages, settings, apps and files.

**Storage**: Pools, Disks, Datasets, Snapshots, Backup
- ZFS pools: pick your disks and the protection (single disk, mirror, RAIDZ1/2/3, more groups). Orbit suggests the safest choice and shows how much space you get and how many disks may break.
- Single disks with ZFS, ext4, XFS or Btrfs, for a backup or USB disk.
- Encrypted pools and datasets with your own password. They open by themselves after a restart, or only after you type the password.
- Disk health (SMART) with a graph of the temperature, a health test every month, replacing a broken disk, and a data check that finds and repairs errors.
- Datasets with size limits and compression, and snapshots: by hand or automatic every hour, day or week. Go back to an older snapshot with one click.
- Backups of your folders to a USB disk, another NAS or computer (SMB, SFTP), Nextcloud (WebDAV), Backblaze B2, S3, Google Drive, OneDrive or Dropbox. Old versions stay as long as you choose, and the copies can be encrypted so only you can read them.

**Sharing**: shared folders, people and share links on one page
- SMB for Windows, macOS and Linux, NFS for Linux and media players. Choose per person: none, read or change. Guest folders, a recycle bin, Time Machine for Macs and a size limit per person. Your NAS shows up in Windows Explorer and the macOS Finder by itself.
- The admin can open every shared folder with the same name and password as the web page.
- Orbit sets the rights on the disk, also for folders that already exist, for files you upload on the web page and for files that apps make. If something is wrong you see a *Fix rights* button.
- Share links: anyone with the link can download a file, without an account. Also from outside your home with a free Cloudflare tunnel, so you do not have to open ports and only the share links can be reached.

**Files**: Files, Recycle bin, Space used, Double files
- Browse, upload (also whole folders), download as zip, move, copy, rename and edit text files in the browser. A gallery shows your photos as thumbnails.
- The recycle bin puts deleted files back and empties itself after the number of days you choose.
- See what takes the most space, and find files that are on your NAS more than once. One copy always stays.

**Apps**: My apps, App store, Containers
- An app store with 62 apps, like Jellyfin, Plex, Immich, Nextcloud, Home Assistant, Vaultwarden, AdGuard Home and Pi-hole. Or paste your own Docker Compose file, with a `.env` file if you like.
- Change the settings of an app (Open button, compose file, `.env`) and edit its config files.
- Orbit sees when an app has a new version: update one, update all, or let an app update itself at night. Before every update Orbit keeps the old version (and on a ZFS pool a snapshot of the app data), so you can undo an update with one click.

**Virtual machines** (beta)
- Run Windows, Linux or other systems with KVM and use their screen right in the browser, keyboard and mouse included.
- Snapshots, clones and USB or PCI devices (like a graphics card) for a VM. Not in a container.

**System**: Settings, Network, Updates & power, Services & logs
- English, Dutch, German, French and Spanish. Dark, light or automatic theme with 14 colours.
- Messages on Discord, Telegram, mail or a webhook when something needs attention: a disk, a full pool, a failed backup, a power cut or wrong passwords.
- More accounts for the web page: one that may do everything, or one that may only look. Optional two-step login with a code from an app like Google Authenticator, plus recovery codes.
- Put Orbit on the home screen of your phone and it opens like an app.
- Network settings with automatic undo if you lock yourself out. Tailscale is built in, so you can reach the NAS when you are not at home without opening ports.
- A UPS on USB or on another NAS: Orbit turns the NAS off safely before the battery is empty.
- Updates for Orbit and for Debian, restart and shut down, a power schedule (off at night, on in the morning) and Wake-on-LAN for other computers.
- See who changed what, plus services and logs for when you want to look under the hood.

## Install

Pick what fits you. All of them end the same way: open the address on the screen and create your admin account, just like a new Synology.

### 1. On a PC or server (USB stick)

1. Download the [Orbit installer ISO](https://github.com/F4ir/Orbit-NAS/releases/download/installer/orbit-installer-amd64.iso) (about 1 GB). It is always the same file: during the install it takes the newest Orbit version by itself.
2. Put it on a USB stick with [balenaEtcher](https://etcher.balena.io) or [Rufus](https://rufus.ie).
3. Start the PC from the stick. The Orbit installer starts by itself.
4. Pick the disk for the system (a small SSD is perfect) and confirm that it may be erased. That is all.
5. After the restart Orbit installs itself (10 to 30 minutes, the PC needs internet). It always takes the newest Orbit version. The screen then shows the address to open.

The installer only erases the disk you pick. Keep your data disks for the pools you make later in Orbit.

### 2. In Proxmox: a VM (full version)

Run this in the Proxmox shell. It asks a few questions (Enter = the suggested answer), makes the VM and installs Orbit:

```
bash -c "$(curl -fsSL https://github.com/F4ir/Orbit-NAS/releases/latest/download/proxmox-vm.sh)"
```

You can give the VM real disks (best for ZFS) or virtual disks.

### 3. In Proxmox: a container (light)

```
bash -c "$(curl -fsSL https://github.com/F4ir/Orbit-NAS/releases/latest/download/proxmox-ct.sh)"
```

In a container Proxmox keeps the disks and ZFS, and Orbit shares your storage and runs apps. The script can make a new disk for your files or use a folder or ZFS dataset that is already on the host. NFS, disk health, snapshots, virtual machines and turning the NAS on and off are then done by Proxmox.

### Already have Debian 13?

```
curl -fsSL https://github.com/F4ir/Orbit-NAS/releases/latest/download/install.sh | sudo bash
```

## Updates

Orbit checks for a new version every few hours (or press *Check now* in *System > Updates & power*) and installs it with one click. Your settings, shares and apps stay. The *System updates* there are the normal Debian security updates.

## One password for everything

The password of your first admin account is also the password of the network drives and of Linux (SSH). They always stay the same: change it on the web page or on the screen of the NAS, and it changes everywhere.

Before the first setup, Linux has a default login:

| | User | Password |
|---|---|---|
| Installer ISO | `orbit` | `orbit` |
| Proxmox VM script | `orbit` | `orbit` |
| Proxmox container | `root` | none, use the console in Proxmox |

**Do the setup on the web page right after the install.** The password you choose there replaces the default one, for `orbit` (SSH) and for `root`. As long as the default password is still in use, Orbit shows a warning on top of every page.

Did you install Orbit on your own Debian, or before version 0.8.1? Then your Linux password stays as it is. You can make it the same in *System > Settings > Linux login*. Two-step login only protects the web page, not SSH and network drives.

After a restart there is no login on the screen of the NAS itself (or the console in Proxmox). You can turn that on or off in the same place.

## Forgot your password?

Installed with the USB stick? Connect a screen and keyboard to the NAS and choose *Change password* on the Orbit screen.

Otherwise log in on the NAS (screen and keyboard, or SSH) and run:

```
sudo nasos reset-admin
```

The next visit to the web page asks for a new admin account. Your pools, shares, users and apps stay as they are. Browsers that were still logged in are logged out.

## Secure connection

The web page also runs on https (port 443) with a certificate the NAS makes itself. Your browser warns about that the first time, which is normal. In *System > Settings > Login* you can make the NAS always use https.

## Build it yourself

You need Go 1.27 or newer.

```
./dist/build.sh
sudo bash build/install.sh build/nasos
```

The web interface is plain HTML, CSS and JavaScript in `web/` and is built into the binary. `go test ./...` runs the tests; `dev/` has the other test scripts.

## License

MIT

Included: [noVNC](https://github.com/novnc/noVNC) (MPL 2.0) in `web/novnc` for the VM screen, and [qrcode-generator](https://github.com/kazuhikoarase/qrcode-generator) by Kazuhiko Arase (MIT) in `web/vendor` for the two-step login QR code.
