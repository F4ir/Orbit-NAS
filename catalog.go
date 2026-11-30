package main

import "net/http"

type TVar struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"` // port, path, text, secret (hidden, made for you), password (shown, made for you)
	Default  string `json:"default"`
	Optional bool   `json:"optional"`
	Help     string `json:"help"`
}

type Template struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Desc     string `json:"desc"`
	DescNL   string `json:"descNL"`
	Icon     string `json:"icon"`  // simple-icons slug
	Color    string `json:"color"` // brand colour
	WebVar   string `json:"webVar"`
	WebPath  string `json:"webPath"`
	Scheme   string `json:"scheme"` // "https" when the app only speaks https
	Vars     []TVar `json:"vars"`
	Compose  string `json:"-"`
	Popular  bool   `json:"popular"`
}

func templateByID(id string) *Template {
	for i := range catalog {
		if catalog[i].ID == id {
			return &catalog[i]
		}
	}
	return nil
}

func apiCatalog(w http.ResponseWriter, r *http.Request) { ok(w, catalog) }

func port(def string) TVar { return TVar{Key: "PORT", Label: "Web port", Type: "port", Default: def} }

var media = TVar{Key: "MEDIA", Label: "Media folder", Type: "path", Help: "Folder with your films, series or music"}
var downloads = TVar{Key: "DOWNLOADS", Label: "Downloads folder", Type: "path"}

const lsEnv = `      - PUID=${PUID}
      - PGID=${PGID}
      - TZ=${TZ}
      - UMASK=002
`

var catalog = []Template{
	{ID: "jellyfin", Name: "Jellyfin", Category: "Media", Icon: "jellyfin", Color: "#00a4dc", Popular: true, WebVar: "PORT",
		Desc: "Stream your films, series and music to every screen.", DescNL: "Stream je films, series en muziek naar elk scherm.",
		Vars: []TVar{port("8096"), media},
		Compose: `services:
  jellyfin:
    image: lscr.io/linuxserver/jellyfin:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
      - ${MEDIA}:/media
    ports:
      - ${PORT}:8096
${DRI}    restart: unless-stopped
`},
	{ID: "plex", Name: "Plex", Category: "Media", Icon: "plex", Color: "#ebaf00", Popular: true, WebVar: "PORT", WebPath: "/web",
		Desc: "Popular media server with apps for every TV.", DescNL: "Bekende mediaserver met apps voor elke tv.",
		Vars: []TVar{port("32400"), media, {Key: "CLAIM", Label: "Claim code (plex.tv/claim)", Type: "text", Optional: true}},
		Compose: `services:
  plex:
    image: lscr.io/linuxserver/plex:latest
    container_name: ${NAME}
    network_mode: host
    environment:
` + lsEnv + `      - VERSION=docker
      - PLEX_CLAIM=${CLAIM}
    volumes:
      - ${APPDATA}/config:/config
      - ${MEDIA}:/media
${DRI}    restart: unless-stopped
`},
	{ID: "immich", Name: "Immich", Category: "Photos", Icon: "immich", Color: "#4250af", Popular: true, WebVar: "PORT",
		Desc: "Your own Google Photos: backup photos from your phone.", DescNL: "Je eigen Google Foto's: backup van je telefoonfoto's.",
		Vars: []TVar{port("2283"), {Key: "PHOTOS", Label: "Photo library folder", Type: "path"}, {Key: "DBPASS", Label: "Database password", Type: "secret"}},
		Compose: `services:
  immich-server:
    image: ghcr.io/immich-app/immich-server:release
    container_name: ${NAME}-server
    volumes:
      - ${PHOTOS}:/usr/src/app/upload
      - /etc/localtime:/etc/localtime:ro
    environment:
      - DB_PASSWORD=${DBPASS}
      - DB_USERNAME=postgres
      - DB_DATABASE_NAME=immich
      - DB_HOSTNAME=${NAME}-db
      - REDIS_HOSTNAME=${NAME}-redis
    ports:
      - ${PORT}:2283
    depends_on: [redis, database]
    restart: unless-stopped
  immich-machine-learning:
    image: ghcr.io/immich-app/immich-machine-learning:release
    container_name: ${NAME}-ml
    volumes:
      - ${APPDATA}/model-cache:/cache
    restart: unless-stopped
  redis:
    image: docker.io/valkey/valkey:8-bookworm
    container_name: ${NAME}-redis
    restart: unless-stopped
  database:
    image: ghcr.io/immich-app/postgres:14-vectorchord0.4.3-pgvectors0.2.0
    container_name: ${NAME}-db
    environment:
      - POSTGRES_PASSWORD=${DBPASS}
      - POSTGRES_USER=postgres
      - POSTGRES_DB=immich
      - POSTGRES_INITDB_ARGS=--data-checksums
    volumes:
      - ${APPDATA}/postgres:/var/lib/postgresql/data
    shm_size: 128mb
    restart: unless-stopped
`},
	{ID: "nextcloud", Name: "Nextcloud", Category: "Files", Icon: "nextcloud", Color: "#0082c9", Popular: true, WebVar: "PORT", Scheme: "https",
		Desc: "Your own cloud: files, calendar and contacts.", DescNL: "Je eigen cloud: bestanden, agenda en contacten.",
		Vars: []TVar{port("8443"), {Key: "DATA", Label: "Data folder", Type: "path"}},
		Compose: `services:
  nextcloud:
    image: lscr.io/linuxserver/nextcloud:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
      - ${DATA}:/data
    ports:
      - ${PORT}:443
    restart: unless-stopped
`},
	{ID: "homeassistant", Name: "Home Assistant", Category: "Home", Icon: "homeassistant", Color: "#18bcf2", Popular: true, WebVar: "PORT",
		Desc: "Control all your smart home devices in one place.", DescNL: "Bedien al je slimme apparaten op een plek.",
		Vars: []TVar{{Key: "PORT", Label: "Web port (fixed)", Type: "port", Default: "8123"}},
		Compose: `services:
  homeassistant:
    image: ghcr.io/home-assistant/home-assistant:stable
    container_name: ${NAME}
    network_mode: host
    environment:
      - TZ=${TZ}
    volumes:
      - ${APPDATA}/config:/config
      - /run/dbus:/run/dbus:ro
    restart: unless-stopped
`},
	{ID: "vaultwarden", Name: "Vaultwarden", Category: "Security", Icon: "vaultwarden", Color: "#175ddc", Popular: true, WebVar: "PORT",
		Desc: "Password manager that works with the Bitwarden apps.", DescNL: "Wachtwoordbeheer dat werkt met de Bitwarden-apps.",
		Vars: []TVar{port("8222")},
		Compose: `services:
  vaultwarden:
    image: vaultwarden/server:latest
    container_name: ${NAME}
    volumes:
      - ${APPDATA}:/data
    ports:
      - ${PORT}:80
    restart: unless-stopped
`},
	{ID: "adguard", Name: "AdGuard Home", Category: "Network", Icon: "adguard", Color: "#68bc71", Popular: true, WebVar: "PORT",
		Desc: "Blocks ads and trackers for every device at home.", DescNL: "Blokkeert reclame en trackers voor elk apparaat thuis.",
		Vars: []TVar{{Key: "PORT", Label: "Web port", Type: "port", Default: "3001", Help: "In the first setup of AdGuard, keep the web port on 3000, else this page stops working."}},
		Compose: `services:
  adguard:
    image: adguard/adguardhome:latest
    container_name: ${NAME}
    volumes:
      - ${APPDATA}/work:/opt/adguardhome/work
      - ${APPDATA}/conf:/opt/adguardhome/conf
    ports:
      - ${HOSTIP}:53:53/tcp
      - ${HOSTIP}:53:53/udp
      - ${PORT}:3000
    restart: unless-stopped
`},
	{ID: "pihole", Name: "Pi-hole", Category: "Network", Icon: "pihole", Color: "#96060c", WebVar: "PORT", WebPath: "/admin",
		Desc: "Network-wide ad blocker.", DescNL: "Reclameblokker voor je hele netwerk.",
		Vars: []TVar{port("8053"), {Key: "PASS", Label: "Admin password", Type: "password", Help: "Write it down: you log in with it."}},
		Compose: `services:
  pihole:
    image: pihole/pihole:latest
    container_name: ${NAME}
    environment:
      - TZ=${TZ}
      - FTLCONF_webserver_api_password=${PASS}
    volumes:
      - ${APPDATA}/etc:/etc/pihole
    ports:
      - ${HOSTIP}:53:53/tcp
      - ${HOSTIP}:53:53/udp
      - ${PORT}:80
    restart: unless-stopped
`},
	{ID: "qbittorrent", Name: "qBittorrent", Category: "Downloads", Icon: "qbittorrent", Color: "#2f67ba", Popular: true, WebVar: "PORT",
		Desc: "Torrent client with a web interface.", DescNL: "Torrent-programma met een webpagina.",
		Vars: []TVar{port("8080"), downloads},
		Compose: `services:
  qbittorrent:
    image: lscr.io/linuxserver/qbittorrent:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `      - WEBUI_PORT=${PORT}
    volumes:
      - ${APPDATA}/config:/config
      - ${DOWNLOADS}:/downloads
    ports:
      - ${PORT}:${PORT}
      - 6881:6881
      - 6881:6881/udp
    restart: unless-stopped
`},
	{ID: "transmission", Name: "Transmission", Category: "Downloads", Icon: "transmission", Color: "#b50d0d", WebVar: "PORT",
		Desc: "Simple, light torrent client.", DescNL: "Simpel en licht torrent-programma.",
		Vars: []TVar{port("9091"), downloads},
		Compose: `services:
  transmission:
    image: lscr.io/linuxserver/transmission:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
      - ${DOWNLOADS}:/downloads
    ports:
      - ${PORT}:9091
      - 51413:51413
      - 51413:51413/udp
    restart: unless-stopped
`},
	{ID: "sonarr", Name: "Sonarr", Category: "Downloads", Icon: "sonarr", Color: "#35c5f4", WebVar: "PORT",
		Desc: "Finds and downloads new episodes of your series.", DescNL: "Zoekt en downloadt nieuwe afleveringen van je series.",
		Vars: []TVar{port("8989"), media, downloads},
		Compose: `services:
  sonarr:
    image: lscr.io/linuxserver/sonarr:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
      - ${MEDIA}:/tv
      - ${DOWNLOADS}:/downloads
    ports:
      - ${PORT}:8989
    restart: unless-stopped
`},
	{ID: "radarr", Name: "Radarr", Category: "Downloads", Icon: "radarr", Color: "#ffc230", WebVar: "PORT",
		Desc: "Finds and downloads films for you.", DescNL: "Zoekt en downloadt films voor je.",
		Vars: []TVar{port("7878"), media, downloads},
		Compose: `services:
  radarr:
    image: lscr.io/linuxserver/radarr:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
      - ${MEDIA}:/movies
      - ${DOWNLOADS}:/downloads
    ports:
      - ${PORT}:7878
    restart: unless-stopped
`},
	{ID: "prowlarr", Name: "Prowlarr", Category: "Downloads", Icon: "prowlarr", Color: "#e66000", WebVar: "PORT",
		Desc: "Manages search sites for Sonarr and Radarr.", DescNL: "Beheert zoeksites voor Sonarr en Radarr.",
		Vars: []TVar{port("9696")},
		Compose: `services:
  prowlarr:
    image: lscr.io/linuxserver/prowlarr:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
    ports:
      - ${PORT}:9696
    restart: unless-stopped
`},
	{ID: "jellyseerr", Name: "Jellyseerr", Category: "Media", Icon: "jellyfin", Color: "#7b5cd6", WebVar: "PORT",
		Desc: "Let family request films and series.", DescNL: "Laat familie films en series aanvragen.",
		Vars: []TVar{port("5055")},
		Compose: `services:
  jellyseerr:
    image: fallenbagel/jellyseerr:latest
    container_name: ${NAME}
    environment:
      - TZ=${TZ}
    volumes:
      - ${APPDATA}/config:/app/config
    ports:
      - ${PORT}:5055
    restart: unless-stopped
`},
	{ID: "navidrome", Name: "Navidrome", Category: "Media", Icon: "navidrome", Color: "#0084ff", WebVar: "PORT",
		Desc: "Your own music streaming, like Spotify.", DescNL: "Je eigen muziek-streaming, zoals Spotify.",
		Vars: []TVar{port("4533"), {Key: "MUSIC", Label: "Music folder", Type: "path"}},
		Compose: `services:
  navidrome:
    image: deluan/navidrome:latest
    container_name: ${NAME}
    user: ${PUID}:${PGID}
    volumes:
      - ${APPDATA}:/data
      - ${MUSIC}:/music:ro
    ports:
      - ${PORT}:4533
    restart: unless-stopped
`},
	{ID: "audiobookshelf", Name: "Audiobookshelf", Category: "Media", Icon: "audiobookshelf", Color: "#875d27", WebVar: "PORT",
		Desc: "Audiobooks and podcasts on every device.", DescNL: "Luisterboeken en podcasts op elk apparaat.",
		Vars: []TVar{port("13378"), {Key: "BOOKS", Label: "Audiobooks folder", Type: "path"}},
		Compose: `services:
  audiobookshelf:
    image: ghcr.io/advplyr/audiobookshelf:latest
    container_name: ${NAME}
    volumes:
      - ${BOOKS}:/audiobooks
      - ${APPDATA}/config:/config
      - ${APPDATA}/metadata:/metadata
    ports:
      - ${PORT}:80
    restart: unless-stopped
`},
	{ID: "syncthing", Name: "Syncthing", Category: "Files", Icon: "syncthing", Color: "#0891d1", WebVar: "PORT",
		Desc: "Keep folders in sync between your devices.", DescNL: "Houd mappen gelijk tussen je apparaten.",
		Vars: []TVar{port("8384"), {Key: "SYNC", Label: "Sync folder", Type: "path"}},
		Compose: `services:
  syncthing:
    image: lscr.io/linuxserver/syncthing:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
      - ${SYNC}:/data
    ports:
      - ${PORT}:8384
      - 22000:22000
      - 22000:22000/udp
      - 21027:21027/udp
    restart: unless-stopped
`},
	{ID: "filebrowser", Name: "File Browser", Category: "Files", Icon: "files", Color: "#40c4ff", WebVar: "PORT",
		Desc: "Manage your files in the browser.", DescNL: "Beheer je bestanden in de browser.",
		Vars: []TVar{port("8085"), {Key: "ROOT", Label: "Folder to show", Type: "path"}},
		Compose: `services:
  filebrowser:
    image: filebrowser/filebrowser:latest
    container_name: ${NAME}
    user: ${PUID}:${PGID}
    volumes:
      - ${ROOT}:/srv
      - ${APPDATA}/database:/database
      - ${APPDATA}/config:/config
    ports:
      - ${PORT}:80
    restart: unless-stopped
`},
	{ID: "paperless", Name: "Paperless-ngx", Category: "Files", Icon: "paperlessngx", Color: "#17541f", WebVar: "PORT",
		Desc: "Scan, index and search all your paper documents.", DescNL: "Scan en doorzoek al je papieren documenten.",
		Vars: []TVar{port("8000"), {Key: "DOCS", Label: "Documents folder", Type: "path"}, {Key: "USER", Label: "Login name", Type: "text", Default: "admin"},
			{Key: "PASS", Label: "Admin password", Type: "password", Help: "Write it down: you log in with it."}, {Key: "KEY", Label: "Secret key", Type: "secret"}},
		Compose: `services:
  broker:
    image: docker.io/library/redis:7
    container_name: ${NAME}-redis
    restart: unless-stopped
  webserver:
    image: ghcr.io/paperless-ngx/paperless-ngx:latest
    container_name: ${NAME}
    depends_on: [broker]
    environment:
      - PAPERLESS_REDIS=redis://${NAME}-redis:6379
      - USERMAP_GID=${PGID}
      - PAPERLESS_TIME_ZONE=${TZ}
      - PAPERLESS_SECRET_KEY=${KEY}${KEY}${KEY}${KEY}
      - PAPERLESS_ADMIN_USER=${USER}
      - PAPERLESS_ADMIN_PASSWORD=${PASS}
    volumes:
      - ${APPDATA}/data:/usr/src/paperless/data
      - ${DOCS}:/usr/src/paperless/media
      - ${APPDATA}/consume:/usr/src/paperless/consume
    ports:
      - ${PORT}:8000
    restart: unless-stopped
`},
	{ID: "uptimekuma", Name: "Uptime Kuma", Category: "Tools", Icon: "uptimekuma", Color: "#5cdd8b", WebVar: "PORT",
		Desc: "Checks if your sites and services are online.", DescNL: "Kijkt of je sites en diensten online zijn.",
		Vars: []TVar{port("3002")},
		Compose: `services:
  uptime-kuma:
    image: louislam/uptime-kuma:1
    container_name: ${NAME}
    volumes:
      - ${APPDATA}:/app/data
    ports:
      - ${PORT}:3001
    restart: unless-stopped
`},
	{ID: "portainer", Name: "Portainer", Category: "Tools", Icon: "portainer", Color: "#13bef9", WebVar: "PORT", Scheme: "https",
		Desc: "Advanced Docker manager.", DescNL: "Uitgebreid Docker-beheer.",
		Vars: []TVar{{Key: "PORT", Label: "Web port (https)", Type: "port", Default: "9443"}},
		Compose: `services:
  portainer:
    image: portainer/portainer-ce:latest
    container_name: ${NAME}
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - ${APPDATA}:/data
    ports:
      - ${PORT}:9443
    restart: unless-stopped
`},
	{ID: "npm", Name: "Nginx Proxy Manager", Category: "Network", Icon: "nginxproxymanager", Color: "#f15833", WebVar: "PORT",
		Desc: "Reach your apps with your own domain and HTTPS.", DescNL: "Bereik je apps met je eigen domein en HTTPS.",
		Vars: []TVar{port("81"), {Key: "HTTP_PORT", Label: "Proxy port (http)", Type: "port", Default: "8880"}, {Key: "HTTPS_PORT", Label: "Proxy port (https)", Type: "port", Default: "4443"}},
		Compose: `services:
  npm:
    image: jc21/nginx-proxy-manager:latest
    container_name: ${NAME}
    volumes:
      - ${APPDATA}/data:/data
      - ${APPDATA}/letsencrypt:/etc/letsencrypt
    ports:
      - ${HTTP_PORT}:80
      - ${HTTPS_PORT}:443
      - ${PORT}:81
    restart: unless-stopped
`},
	{ID: "wireguard", Name: "WireGuard (wg-easy)", Category: "Network", Icon: "wireguard", Color: "#88171a", WebVar: "PORT",
		Desc: "VPN to reach your NAS from anywhere.", DescNL: "VPN om overal bij je NAS te kunnen.",
		Vars: []TVar{port("51821"), {Key: "HOST", Label: "Your public address or domain", Type: "text"}},
		Compose: `services:
  wg-easy:
    image: ghcr.io/wg-easy/wg-easy:latest
    container_name: ${NAME}
    environment:
      - WG_HOST=${HOST}
    volumes:
      - ${APPDATA}:/etc/wireguard
    ports:
      - 51820:51820/udp
      - ${PORT}:51821/tcp
    cap_add: [NET_ADMIN, SYS_MODULE]
    sysctls:
      - net.ipv4.ip_forward=1
      - net.ipv4.conf.all.src_valid_mark=1
    restart: unless-stopped
`},
	{ID: "gitea", Name: "Gitea", Category: "Tools", Icon: "gitea", Color: "#609926", WebVar: "PORT",
		Desc: "Your own GitHub for code.", DescNL: "Je eigen GitHub voor code.",
		Vars: []TVar{port("3003")},
		Compose: `services:
  gitea:
    image: gitea/gitea:latest
    container_name: ${NAME}
    environment:
      - USER_UID=${PUID}
      - USER_GID=${PGID}
    volumes:
      - ${APPDATA}:/data
    ports:
      - ${PORT}:3000
      - 2222:22
    restart: unless-stopped
`},
	{ID: "homarr", Name: "Homarr", Category: "Tools", Icon: "homarr", Color: "#fa5252", WebVar: "PORT",
		Desc: "A start page with all your apps.", DescNL: "Een startpagina met al je apps.",
		Vars: []TVar{port("7575"), {Key: "KEY", Label: "Secret key", Type: "secret"}},
		Compose: `services:
  homarr:
    image: ghcr.io/homarr-labs/homarr:latest
    container_name: ${NAME}
    environment:
      - SECRET_ENCRYPTION_KEY=${KEY}${KEY}${KEY}${KEY}
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - ${APPDATA}:/appdata
    ports:
      - ${PORT}:7575
    restart: unless-stopped
`},
	{ID: "minecraft", Name: "Minecraft server", Category: "Games", Icon: "minecraft", Color: "#62b47a", WebVar: "",
		Desc: "Java Minecraft server (Paper, Fabric, Vanilla).", DescNL: "Java Minecraft-server (Paper, Fabric, Vanilla).",
		Vars: []TVar{{Key: "GPORT", Label: "Game port", Type: "port", Default: "25565"}, {Key: "TYPE", Label: "Type (PAPER, FABRIC, VANILLA)", Type: "text", Default: "PAPER"}, {Key: "VERSION", Label: "Version", Type: "text", Default: "LATEST"}, {Key: "MEM", Label: "Memory", Type: "text", Default: "4G"}},
		Compose: `services:
  minecraft:
    image: itzg/minecraft-server:latest
    container_name: ${NAME}
    environment:
      - EULA=TRUE
      - TYPE=${TYPE}
      - VERSION=${VERSION}
      - MEMORY=${MEM}
      - TZ=${TZ}
    volumes:
      - ${APPDATA}:/data
    ports:
      - ${GPORT}:25565
    tty: true
    stdin_open: true
    restart: unless-stopped
`},
	{ID: "duplicati", Name: "Duplicati", Category: "Backup", Icon: "duplicati", Color: "#1f6fb4", WebVar: "PORT",
		Desc: "Encrypted backups to the cloud or another NAS.", DescNL: "Versleutelde backups naar de cloud of een andere NAS.",
		Vars: []TVar{port("8200"), {Key: "SOURCE", Label: "Folder to back up", Type: "path"}, {Key: "KEY", Label: "Settings key", Type: "secret"}},
		Compose: `services:
  duplicati:
    image: lscr.io/linuxserver/duplicati:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `      - SETTINGS_ENCRYPTION_KEY=${KEY}
    volumes:
      - ${APPDATA}/config:/config
      - ${SOURCE}:/source
    ports:
      - ${PORT}:8200
    restart: unless-stopped
`},
	{ID: "code", Name: "VS Code (browser)", Category: "Tools", Icon: "vscodium", Color: "#2f80ed", WebVar: "PORT",
		Desc: "Code editor in your browser.", DescNL: "Code-editor in je browser.",
		Vars: []TVar{port("8444"), {Key: "PROJECTS", Label: "Projects folder", Type: "path"}, {Key: "PASS", Label: "Password", Type: "password", Help: "Write it down: you log in with it."}},
		Compose: `services:
  code-server:
    image: lscr.io/linuxserver/code-server:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `      - PASSWORD=${PASS}
    volumes:
      - ${APPDATA}/config:/config
      - ${PROJECTS}:/projects
    ports:
      - ${PORT}:8443
    restart: unless-stopped
`},
}
