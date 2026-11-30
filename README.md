# Orbit NAS

A small, fast NAS system for your own computer, server, VM or Proxmox container.
Think Unraid or TrueNAS, but light: one program of about 8 MB on top of Debian.

Orbit is still young. Use it for fun and test it before you trust it with your only copy of anything.

![Overview](docs/screenshots/overview.png)

| | |
|---|---|
| ![Pools](docs/screenshots/pools.png) | ![Shares](docs/screenshots/shares.png) |
| ![App store](docs/screenshots/app-store.png) | ![Settings in light mode](docs/screenshots/settings-light.png) |

## What it does

- **Storage with ZFS.** Pick your disks, pick the protection (single disk, mirror, RAIDZ1/2/3, more groups) and see right away how much space you get and how many disks may break.
- **Single disks** with ZFS, ext4, XFS or Btrfs, for a backup or USB disk.
- **Datasets and snapshots.** Size limits, compression, and automatic snapshots every hour, day or week. Go back to an older snapshot with one click.
- **Shares for every computer.** SMB for Windows, macOS and Linux, NFS for Linux and media players. Per user read or write access, guest shares, a recycle bin and Time Machine for Macs. Your NAS shows up in Windows Explorer and the macOS Finder by itself.
- **Files in the browser.** Browse, upload (also whole folders), download as zip, move, copy, rename, edit text files and preview photos, videos, PDFs and text. A gallery view shows your photos as thumbnails. A recycle bin page puts deleted files back. A Clean up page shows what takes the most space and finds double files. Make a share link so others can download a file without an account, also from outside your home: Orbit can use a free Cloudflare tunnel, so you do not have to open ports and only the share links can be reached.
- **Apps.** An app store with Jellyfin, Plex, Immich, Nextcloud, Home Assistant, Vaultwarden and more. Or paste your own Docker Compose file. Orbit sees when an app has a new version: update one, update all, or let an app update itself at night. Before every update Orbit keeps the old version (and on a ZFS pool a snapshot of the app data), so you can undo an update with one click.
- **Virtual machines (beta).** Run Windows, Linux or other systems with KVM and see their screen right in the browser. Snapshots, clones and USB or PCI devices (like a graphics card) for a VM. Not in a container.
- **Remote desktop.** Control other computers in your network from the browser with the Guacamole app (VNC, RDP, SSH).
- **Safe login.** Optional two-step login with a code from an app like Google Authenticator, plus recovery codes.
- **Easy to find your way.** A Get started list for the first steps, and one search box (Ctrl+K) for pages, settings, apps and files.
- **Power schedule.** Turn the NAS off at night and on again in the morning, and wake other computers with Wake-on-LAN.
- **The basics.** Disk health (SMART), live charts, system updates, services, logs, network settings (with automatic undo if you lock yourself out) and restart or shut down.
- **Works on your phone.** Every page fits a small screen.
- **English, Dutch, German, French and Spanish.** Dark, light or automatic theme with 14 colours.

## Install

Pick what fits you. All three end the same way: open the address on the screen and create your admin account, just like a new Synology.

### 1. On a PC or server (USB stick)

1. Download the newest `orbit-<version>-amd64.iso` from the [releases page](https://github.com/F4ir/Orbit-NAS/releases). The stick installs the newest Orbit version by itself, so an older ISO is fine.
2. Put it on a USB stick with [balenaEtcher](https://etcher.balena.io) or [Rufus](https://rufus.ie).
3. Start the PC from the stick and choose **Install Orbit NAS**.
4. Pick the disk for the system (a small SSD is perfect), confirm, and set a console password.
5. After the restart Orbit installs itself (10 to 30 minutes, the PC needs internet). The screen then shows the address to open.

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

In a container Proxmox keeps the disks and ZFS, and Orbit shares your storage and runs apps. The script can make a new disk for your files or use a folder or ZFS dataset that is already on the host. NFS, disk health and snapshots are then done by Proxmox.

### Already have Debian 13?

```
curl -fsSL https://github.com/F4ir/Orbit-NAS/releases/latest/download/install.sh | sudo bash
```

## Updates

Orbit checks for a new version every few hours (or press *Check now* in *Updates & power*) and installs it with one click. Your settings, shares and apps stay. The *System updates* there are the normal Debian security updates.

## Forgot your password?

Log in on the NAS itself (screen and keyboard, or SSH) and run:

```
sudo nasos reset-admin
```

The next visit to the web page asks for a new admin account. Your pools, shares, users and apps stay as they are.

## Secure connection

The web page also runs on https (port 443) with a certificate the NAS makes itself. Your browser warns about that the first time, which is normal. In *Settings > Login* you can make the NAS always use https.

## Build it yourself

You need Go 1.24 or newer.

```
./dist/build.sh
sudo bash build/install.sh build/nasos
```

The web interface is plain HTML, CSS and JavaScript in `web/` and is built into the binary. `dev/` has the test scripts.

## License

MIT

Included: [noVNC](https://github.com/novnc/noVNC) (MPL 2.0) in `web/novnc` for the VM screen, and [qrcode-generator](https://github.com/kazuhikoarase/qrcode-generator) by Kazuhiko Arase (MIT) in `web/vendor` for the two-step login QR code.
