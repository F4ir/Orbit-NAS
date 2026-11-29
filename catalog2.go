package main

// More app store templates (added in 0.3.1).

var books = TVar{Key: "BOOKS", Label: "Books folder", Type: "path"}
var loginPass = TVar{Key: "PASS", Label: "Admin password", Type: "password", Help: "Write it down: you log in with it."}

func init() {
	catalog = append(catalog, []Template{
		// ---------- media ----------
		{ID: "emby", Name: "Emby", Category: "Media", Icon: "emby", Color: "#52b54b", WebVar: "PORT",
			Desc: "Media server for films, series and music with apps for every TV.", DescNL: "Mediaserver voor films, series en muziek met apps voor elke tv.",
			Vars: []TVar{port("8097"), media},
			Compose: `services:
  emby:
    image: lscr.io/linuxserver/emby:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
      - ${MEDIA}:/media
    ports:
      - ${PORT}:8096
${DRI}    restart: unless-stopped
`},
		{ID: "overseerr", Name: "Overseerr", Category: "Media", Icon: "overseerr", Color: "#5b4bd1", WebVar: "PORT",
			Desc: "Let family request films and series for Plex.", DescNL: "Laat familie films en series aanvragen voor Plex.",
			Vars: []TVar{port("5056")},
			Compose: `services:
  overseerr:
    image: lscr.io/linuxserver/overseerr:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
    ports:
      - ${PORT}:5055
    restart: unless-stopped
`},
		{ID: "tautulli", Name: "Tautulli", Category: "Media", Icon: "plex", Color: "#e5a00d", WebVar: "PORT",
			Desc: "See who watches what on your Plex server.", DescNL: "Zie wie wat kijkt op je Plex-server.",
			Vars: []TVar{port("8181")},
			Compose: `services:
  tautulli:
    image: lscr.io/linuxserver/tautulli:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
    ports:
      - ${PORT}:8181
    restart: unless-stopped
`},
		{ID: "kavita", Name: "Kavita", Category: "Media", Icon: "", Color: "#4ac694", WebVar: "PORT",
			Desc: "Read your books, comics and manga in the browser.", DescNL: "Lees je boeken, strips en manga in de browser.",
			Vars: []TVar{port("5001"), books},
			Compose: `services:
  kavita:
    image: jvmilazz0/kavita:latest
    container_name: ${NAME}
    environment:
      - TZ=${TZ}
    volumes:
      - ${APPDATA}/config:/kavita/config
      - ${BOOKS}:/books
    ports:
      - ${PORT}:5000
    restart: unless-stopped
`},
		{ID: "komga", Name: "Komga", Category: "Media", Icon: "", Color: "#005ed3", WebVar: "PORT",
			Desc: "Library and reader for comics and manga.", DescNL: "Bibliotheek en lezer voor strips en manga.",
			Vars: []TVar{port("25600"), {Key: "COMICS", Label: "Comics folder", Type: "path"}},
			Compose: `services:
  komga:
    image: gotson/komga:latest
    container_name: ${NAME}
    user: ${PUID}:${PGID}
    environment:
      - TZ=${TZ}
    volumes:
      - ${APPDATA}/config:/config
      - ${COMICS}:/data
    ports:
      - ${PORT}:25600
    restart: unless-stopped
`},
		{ID: "calibreweb", Name: "Calibre-Web", Category: "Media", Icon: "calibreweb", Color: "#45a1d8", WebVar: "PORT",
			Desc: "Browse, read and download your e-books.", DescNL: "Blader door, lees en download je e-books.",
			Vars: []TVar{port("8083"), books},
			Compose: `services:
  calibre-web:
    image: lscr.io/linuxserver/calibre-web:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
      - ${BOOKS}:/books
    ports:
      - ${PORT}:8083
    restart: unless-stopped
`},
		{ID: "metube", Name: "MeTube", Category: "Media", Icon: "youtube", Color: "#ff0000", WebVar: "PORT",
			Desc: "Download videos and music from YouTube and other sites.", DescNL: "Download video's en muziek van YouTube en andere sites.",
			Vars: []TVar{port("8098"), downloads},
			Compose: `services:
  metube:
    image: ghcr.io/alexta69/metube:latest
    container_name: ${NAME}
    environment:
      - UID=${PUID}
      - GID=${PGID}
    volumes:
      - ${DOWNLOADS}:/downloads
    ports:
      - ${PORT}:8081
    restart: unless-stopped
`},
		{ID: "handbrake", Name: "HandBrake", Category: "Media", Icon: "", Color: "#c0392b", WebVar: "PORT",
			Desc: "Convert videos to a smaller size or another format.", DescNL: "Zet video's om naar een kleiner bestand of ander formaat.",
			Vars: []TVar{port("5800"), media, {Key: "OUTPUT", Label: "Output folder", Type: "path"}},
			Compose: `services:
  handbrake:
    image: jlesage/handbrake:latest
    container_name: ${NAME}
    environment:
      - USER_ID=${PUID}
      - GROUP_ID=${PGID}
      - TZ=${TZ}
    volumes:
      - ${APPDATA}/config:/config
      - ${MEDIA}:/storage:ro
      - ${OUTPUT}:/output
    ports:
      - ${PORT}:5800
${DRI}    restart: unless-stopped
`},
		// ---------- photos ----------
		{ID: "photoprism", Name: "PhotoPrism", Category: "Photos", Icon: "photoprism", Color: "#7b5ed3", WebVar: "PORT",
			Desc: "Browse and organise your photos with smart search.", DescNL: "Bekijk en orden je foto's met slim zoeken.",
			Vars: []TVar{port("2342"), {Key: "PHOTOS", Label: "Photo library folder", Type: "path"}, loginPass},
			Compose: `services:
  photoprism:
    image: photoprism/photoprism:latest
    container_name: ${NAME}
    environment:
      - PHOTOPRISM_ADMIN_USER=admin
      - PHOTOPRISM_ADMIN_PASSWORD=${PASS}
      - PHOTOPRISM_DATABASE_DRIVER=sqlite
      - PHOTOPRISM_UID=${PUID}
      - PHOTOPRISM_GID=${PGID}
      - TZ=${TZ}
    volumes:
      - ${PHOTOS}:/photoprism/originals
      - ${APPDATA}/storage:/photoprism/storage
    ports:
      - ${PORT}:2342
    restart: unless-stopped
`},
		// ---------- downloads ----------
		{ID: "lidarr", Name: "Lidarr", Category: "Downloads", Icon: "", Color: "#00a65b", WebVar: "PORT",
			Desc: "Finds and downloads music from your favourite artists.", DescNL: "Zoekt en downloadt muziek van je favoriete artiesten.",
			Vars: []TVar{port("8686"), {Key: "MUSIC", Label: "Music folder", Type: "path"}, downloads},
			Compose: `services:
  lidarr:
    image: lscr.io/linuxserver/lidarr:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
      - ${MUSIC}:/music
      - ${DOWNLOADS}:/downloads
    ports:
      - ${PORT}:8686
    restart: unless-stopped
`},
		{ID: "bazarr", Name: "Bazarr", Category: "Downloads", Icon: "", Color: "#00b4d8", WebVar: "PORT",
			Desc: "Finds subtitles for your films and series.", DescNL: "Zoekt ondertitels voor je films en series.",
			Vars: []TVar{port("6767"), media},
			Compose: `services:
  bazarr:
    image: lscr.io/linuxserver/bazarr:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
      - ${MEDIA}:/media
    ports:
      - ${PORT}:6767
    restart: unless-stopped
`},
		{ID: "sabnzbd", Name: "SABnzbd", Category: "Downloads", Icon: "sabnzbd", Color: "#f5c518", WebVar: "PORT",
			Desc: "Downloads from Usenet.", DescNL: "Downloadt van Usenet.",
			Vars: []TVar{port("8086"), downloads},
			Compose: `services:
  sabnzbd:
    image: lscr.io/linuxserver/sabnzbd:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
      - ${DOWNLOADS}:/downloads
    ports:
      - ${PORT}:8080
    restart: unless-stopped
`},
		{ID: "jackett", Name: "Jackett", Category: "Downloads", Icon: "", Color: "#2a2a2a", WebVar: "PORT",
			Desc: "Connects torrent search sites to your download apps.", DescNL: "Koppelt torrent-zoeksites aan je download-apps.",
			Vars: []TVar{port("9117"), downloads},
			Compose: `services:
  jackett:
    image: lscr.io/linuxserver/jackett:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
      - ${DOWNLOADS}:/downloads
    ports:
      - ${PORT}:9117
    restart: unless-stopped
`},
		// ---------- files ----------
		{ID: "stirlingpdf", Name: "Stirling PDF", Category: "Files", Icon: "", Color: "#d93f3f", WebVar: "PORT",
			Desc: "Merge, split, sign and convert PDF files.", DescNL: "PDF's samenvoegen, splitsen, ondertekenen en omzetten.",
			Vars: []TVar{port("8091")},
			Compose: `services:
  stirling-pdf:
    image: stirlingtools/stirling-pdf:latest
    container_name: ${NAME}
    volumes:
      - ${APPDATA}/configs:/configs
    ports:
      - ${PORT}:8080
    restart: unless-stopped
`},
		{ID: "memos", Name: "Memos", Category: "Files", Icon: "", Color: "#2b9348", WebVar: "PORT",
			Desc: "Quick notes and ideas, like a private Twitter.", DescNL: "Snelle notities en ideeën, als een privé-Twitter.",
			Vars: []TVar{port("5230")},
			Compose: `services:
  memos:
    image: neosmemo/memos:stable
    container_name: ${NAME}
    volumes:
      - ${APPDATA}:/var/opt/memos
    ports:
      - ${PORT}:5230
    restart: unless-stopped
`},
		{ID: "linkding", Name: "Linkding", Category: "Files", Icon: "", Color: "#5856e0", WebVar: "PORT",
			Desc: "Save and find your bookmarks.", DescNL: "Bewaar en vind je bladwijzers.",
			Vars: []TVar{port("9090"), loginPass},
			Compose: `services:
  linkding:
    image: sissbruecker/linkding:latest
    container_name: ${NAME}
    environment:
      - LD_SUPERUSER_NAME=admin
      - LD_SUPERUSER_PASSWORD=${PASS}
    volumes:
      - ${APPDATA}/data:/etc/linkding/data
    ports:
      - ${PORT}:9090
    restart: unless-stopped
`},
		{ID: "freshrss", Name: "FreshRSS", Category: "Files", Icon: "", Color: "#0062be", WebVar: "PORT",
			Desc: "Read the news from all your favourite sites in one place.", DescNL: "Lees het nieuws van al je favoriete sites op één plek.",
			Vars: []TVar{port("8095")},
			Compose: `services:
  freshrss:
    image: lscr.io/linuxserver/freshrss:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
    ports:
      - ${PORT}:80
    restart: unless-stopped
`},
		{ID: "mealie", Name: "Mealie", Category: "Home", Icon: "", Color: "#e58325", WebVar: "PORT",
			Desc: "Your recipes, meal plans and shopping lists.", DescNL: "Je recepten, weekmenu's en boodschappenlijsten.",
			Vars: []TVar{port("9925")},
			Compose: `services:
  mealie:
    image: ghcr.io/mealie-recipes/mealie:latest
    container_name: ${NAME}
    environment:
      - PUID=${PUID}
      - PGID=${PGID}
      - TZ=${TZ}
      - ALLOW_SIGNUP=false
    volumes:
      - ${APPDATA}/data:/app/data
    ports:
      - ${PORT}:9000
    restart: unless-stopped
`},
		{ID: "actual", Name: "Actual Budget", Category: "Home", Icon: "", Color: "#8719e0", WebVar: "PORT",
			Desc: "Keep track of your money and make a budget.", DescNL: "Houd je geld bij en maak een budget.",
			Vars: []TVar{port("5006")},
			Compose: `services:
  actual:
    image: actualbudget/actual-server:latest
    container_name: ${NAME}
    volumes:
      - ${APPDATA}/data:/data
    ports:
      - ${PORT}:5006
    restart: unless-stopped
`},
		// ---------- home automation ----------
		{ID: "nodered", Name: "Node-RED", Category: "Home", Icon: "nodered", Color: "#8f0000", WebVar: "PORT",
			Desc: "Make automations by connecting blocks.", DescNL: "Maak automatiseringen door blokken te verbinden.",
			Vars: []TVar{port("1880")},
			Compose: `services:
  node-red:
    image: nodered/node-red:latest
    container_name: ${NAME}
    user: ${PUID}:${PGID}
    environment:
      - TZ=${TZ}
    volumes:
      - ${APPDATA}/data:/data
    ports:
      - ${PORT}:1880
    restart: unless-stopped
`},
		{ID: "mosquitto", Name: "Mosquitto (MQTT)", Category: "Home", Icon: "eclipsemosquitto", Color: "#3c5280", WebVar: "",
			Desc: "Message broker for smart home devices (MQTT).", DescNL: "Berichtenserver voor slimme apparaten (MQTT).",
			Vars: []TVar{{Key: "MQTT", Label: "MQTT port", Type: "port", Default: "1883"}},
			Compose: `services:
  mosquitto:
    image: eclipse-mosquitto:2
    container_name: ${NAME}
    command: mosquitto -c /mosquitto-no-auth.conf
    volumes:
      - ${APPDATA}/data:/mosquitto/data
    ports:
      - ${MQTT}:1883
    restart: unless-stopped
`},
		{ID: "esphome", Name: "ESPHome", Category: "Home", Icon: "esphome", Color: "#18bcf2", WebVar: "PORT",
			Desc: "Program your own smart devices with ESP chips.", DescNL: "Programmeer je eigen slimme apparaten met ESP-chips.",
			Vars: []TVar{{Key: "PORT", Label: "Web port (fixed)", Type: "port", Default: "6052"}},
			Compose: `services:
  esphome:
    image: ghcr.io/esphome/esphome:latest
    container_name: ${NAME}
    network_mode: host
    environment:
      - TZ=${TZ}
    volumes:
      - ${APPDATA}/config:/config
    restart: unless-stopped
`},
		// ---------- network ----------
		{ID: "tailscale", Name: "Tailscale", Category: "Network", Icon: "tailscale", Color: "#242424", Popular: true, WebVar: "",
			Desc: "Reach your NAS safely from anywhere, without opening ports.", DescNL: "Bereik je NAS veilig van overal, zonder poorten open te zetten.",
			Vars: []TVar{{Key: "AUTHKEY", Label: "Tailscale auth key", Type: "text", Help: "Make one at login.tailscale.com > Settings > Keys"}},
			Compose: `services:
  tailscale:
    image: tailscale/tailscale:latest
    container_name: ${NAME}
    hostname: ${NAME}
    network_mode: host
    environment:
      - TS_AUTHKEY=${AUTHKEY}
      - TS_STATE_DIR=/var/lib/tailscale
      - TS_USERSPACE=false
    volumes:
      - ${APPDATA}/state:/var/lib/tailscale
      - /dev/net/tun:/dev/net/tun
    cap_add: [NET_ADMIN, SYS_MODULE]
    restart: unless-stopped
`},
		{ID: "cloudflared", Name: "Cloudflare Tunnel", Category: "Network", Icon: "cloudflare", Color: "#f38020", WebVar: "",
			Desc: "Put your apps online with your own domain, without opening ports.", DescNL: "Zet je apps online met je eigen domein, zonder poorten open te zetten.",
			Vars: []TVar{{Key: "TOKEN", Label: "Tunnel token (from Cloudflare)", Type: "text", Help: "Cloudflare dashboard > Zero Trust > Networks > Tunnels"}},
			Compose: `services:
  cloudflared:
    image: cloudflare/cloudflared:latest
    container_name: ${NAME}
    network_mode: host
    command: tunnel --no-autoupdate run --token ${TOKEN}
    restart: unless-stopped
`},
		// ---------- tools ----------
		{ID: "homepage", Name: "Homepage", Category: "Tools", Icon: "", Color: "#1e293b", WebVar: "PORT",
			Desc: "A fast start page with all your apps and their status.", DescNL: "Een snelle startpagina met al je apps en hun status.",
			Vars: []TVar{port("3010")},
			Compose: `services:
  homepage:
    image: ghcr.io/gethomepage/homepage:latest
    container_name: ${NAME}
    environment:
      - PUID=${PUID}
      - PGID=${PGID}
      - HOMEPAGE_ALLOWED_HOSTS=*
    volumes:
      - ${APPDATA}/config:/app/config
      - /var/run/docker.sock:/var/run/docker.sock:ro
    ports:
      - ${PORT}:3000
    restart: unless-stopped
`},
		{ID: "heimdall", Name: "Heimdall", Category: "Tools", Icon: "", Color: "#2b3a42", WebVar: "PORT",
			Desc: "Simple start page with tiles for your apps.", DescNL: "Simpele startpagina met tegels voor je apps.",
			Vars: []TVar{port("8089")},
			Compose: `services:
  heimdall:
    image: lscr.io/linuxserver/heimdall:latest
    container_name: ${NAME}
    environment:
` + lsEnv + `    volumes:
      - ${APPDATA}/config:/config
    ports:
      - ${PORT}:80
    restart: unless-stopped
`},
		{ID: "grafana", Name: "Grafana", Category: "Tools", Icon: "grafana", Color: "#f46800", WebVar: "PORT",
			Desc: "Beautiful charts and dashboards for your data.", DescNL: "Mooie grafieken en dashboards voor je gegevens.",
			Vars: []TVar{port("3020"), loginPass},
			Compose: `services:
  grafana:
    image: grafana/grafana-oss:latest
    container_name: ${NAME}
    user: ${PUID}:${PGID}
    environment:
      - GF_SECURITY_ADMIN_PASSWORD=${PASS}
    volumes:
      - ${APPDATA}/data:/var/lib/grafana
    ports:
      - ${PORT}:3000
    restart: unless-stopped
`},
		{ID: "dozzle", Name: "Dozzle", Category: "Tools", Icon: "", Color: "#1f2937", WebVar: "PORT",
			Desc: "Watch the logs of all your containers live.", DescNL: "Bekijk de logboeken van al je containers live.",
			Vars: []TVar{port("8094")},
			Compose: `services:
  dozzle:
    image: amir20/dozzle:latest
    container_name: ${NAME}
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
    ports:
      - ${PORT}:8080
    restart: unless-stopped
`},
		{ID: "glances", Name: "Glances", Category: "Tools", Icon: "", Color: "#4c9a2a", WebVar: "PORT",
			Desc: "Detailed live view of everything your NAS is doing.", DescNL: "Gedetailleerd live overzicht van alles wat je NAS doet.",
			Vars: []TVar{port("61208")},
			Compose: `services:
  glances:
    image: nicolargo/glances:latest-full
    container_name: ${NAME}
    pid: host
    environment:
      - GLANCES_OPT=-w
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock:ro
    ports:
      - ${PORT}:61208
    restart: unless-stopped
`},
		{ID: "ittools", Name: "IT-Tools", Category: "Tools", Icon: "", Color: "#18a058", WebVar: "PORT",
			Desc: "Handy tools for developers and admins in one page.", DescNL: "Handige hulpmiddelen voor ontwikkelaars en beheerders op één pagina.",
			Vars: []TVar{port("8092")},
			Compose: `services:
  it-tools:
    image: corentinth/it-tools:latest
    container_name: ${NAME}
    ports:
      - ${PORT}:80
    restart: unless-stopped
`},
		{ID: "excalidraw", Name: "Excalidraw", Category: "Tools", Icon: "excalidraw", Color: "#6965db", WebVar: "PORT",
			Desc: "Whiteboard for quick drawings and diagrams.", DescNL: "Whiteboard voor snelle tekeningen en schema's.",
			Vars: []TVar{port("8093")},
			Compose: `services:
  excalidraw:
    image: excalidraw/excalidraw:latest
    container_name: ${NAME}
    ports:
      - ${PORT}:80
    restart: unless-stopped
`},
		{ID: "guacamole", Name: "Guacamole (remote desktop)", Category: "Tools", Icon: "apacheguacamole", Color: "#578b2e", Popular: true, WebVar: "PORT",
			Desc: "Control other computers in your network from the browser, with VNC, Remote Desktop (RDP) or SSH.", DescNL: "Bedien andere computers in je netwerk vanuit de browser, met VNC, Remote Desktop (RDP) of SSH.",
			Vars: []TVar{{Key: "PORT", Label: "Web port", Type: "port", Default: "8087", Help: "First login: guacadmin / guacadmin. Change it right away."}},
			Compose: `services:
  guacamole:
    image: flcontainers/guacamole:latest
    container_name: ${NAME}
    environment:
      - TZ=${TZ}
    volumes:
      - ${APPDATA}/config:/config
    ports:
      - ${PORT}:8080
    restart: unless-stopped
`},
		// ---------- AI ----------
		{ID: "openwebui", Name: "Open WebUI + Ollama", Category: "AI", Icon: "ollama", Color: "#111111", WebVar: "PORT",
			Desc: "Your own AI chat that runs on your NAS. Needs a strong CPU or GPU and lots of memory.", DescNL: "Je eigen AI-chat die op je NAS draait. Vraagt een sterke processor of videokaart en veel geheugen.",
			Vars: []TVar{port("3030")},
			Compose: `services:
  open-webui:
    image: ghcr.io/open-webui/open-webui:ollama
    container_name: ${NAME}
    volumes:
      - ${APPDATA}/ollama:/root/.ollama
      - ${APPDATA}/open-webui:/app/backend/data
    ports:
      - ${PORT}:8080
    restart: unless-stopped
`},
		// ---------- games ----------
		{ID: "valheim", Name: "Valheim server", Category: "Games", Icon: "", Color: "#3f5a45", WebVar: "",
			Desc: "Dedicated server for Valheim to play with friends.", DescNL: "Eigen server voor Valheim om met vrienden te spelen.",
			Vars: []TVar{{Key: "SERVER", Label: "Server name", Type: "text", Default: "Orbit Valheim"}, {Key: "WORLD", Label: "World name", Type: "text", Default: "Dedicated"},
				{Key: "GPASS", Label: "Server password (5+ characters)", Type: "password", Help: "Friends need it to join."}},
			Compose: `services:
  valheim:
    image: lloesche/valheim-server:latest
    container_name: ${NAME}
    environment:
      - SERVER_NAME=${SERVER}
      - WORLD_NAME=${WORLD}
      - SERVER_PASS=${GPASS}
      - TZ=${TZ}
    volumes:
      - ${APPDATA}/config:/config
      - ${APPDATA}/data:/opt/valheim
    ports:
      - 2456-2457:2456-2457/udp
    cap_add: [SYS_NICE]
    stop_grace_period: 2m
    restart: unless-stopped
`},
	}...)
}
