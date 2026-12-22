// English is the source language. Other languages map English -> translation.
let LANG = 'en';
const LANGS = { en: 'English', nl: 'Nederlands', de: 'Deutsch', fr: 'Français', es: 'Español' };
function setLang(l) { LANG = LANGS[l] ? l : 'en'; document.documentElement.lang = LANG; }
function t(s) { if (LANG === 'en') return s; const d = I18N[LANG]; return (d && d[s]) || s; }

// t with {x} and {y} filled in
function tf(key, x, y) { return t(key).replace('{x}', x ?? '').replace('{y}', y ?? ''); }

// backend error messages
function tErr(s) {
  if (LANG === 'en' || !s) return s;
  const d = I18N[LANG] || {};
  if (d[s]) return d[s];
  let m;
  if ((m = s.match(/^too many attempts, try again in (.+)$/))) return tf('too many attempts, try again in {x}', m[1]);
  if ((m = s.match(/^(.+) is in use \((.+)\)$/))) return tf('{x} is in use ({y})', m[1], m[2]);
  if ((m = s.match(/^(.+) needs at least (\d+) disks$/))) return tf('{x} needs at least {y} disks', m[1], m[2]);
  if ((m = s.match(/^share (.+) (?:is on this pool|uses this dataset|uses this disk|uses this folder), remove it first$/))) return tf('Share {x} still uses this, remove it first', m[1]);
  if ((m = s.match(/^(.+) (\d+) is already in use, choose another$/))) return tf('{x} {y} is already in use, choose another', t(m[1]), m[2]);
  if ((m = s.match(/^upload stopped: (.+)$/s))) return t('Upload stopped') + ': ' + tErr(m[1]);
  if ((m = s.match(/^(.+): this name already exists$/s))) return m[1] + ': ' + t('this name already exists');
  if ((m = s.match(/^iSCSI disk (.+) is on this pool, remove it first$/))) return tf('iSCSI disk {x} is on this pool, remove it first', m[1]);
  if ((m = s.match(/^VM (.+) uses this, remove it first$/))) return tf('VM {x} still uses this, remove it first', m[1]);
  if ((m = s.match(/^VM (.+) uses this, turn it off first$/))) return tf('VM {x} still uses this, turn it off first', m[1]);
  if ((m = s.match(/^The test did not arrive: (.+)$/s))) return t('The test did not arrive') + ': ' + tErr(m[1]);
  if ((m = s.match(/^(the mail server cannot be reached|the mail server does not answer well|no secure connection with the mail server|the mail server refuses the name or password|rclone cannot be downloaded|rclone does not run here): (.+)$/s))) return t(m[1]) + ': ' + m[2];
  if ((m = s.match(/^(.+) is required$/))) return tf('{x} is required', t(m[1]));
  return s;
}
function tJob(s) {
  if (LANG === 'en') return s;
  const map = [[/^Create pool (.+)$/, 'Create pool {x}'], [/^Install (.+)$/, 'Install {x}'], [/^Start (.+)$/, 'Start {x}'], [/^Stop (.+)$/, 'Stop {x}'],
    [/^Restart (.+)$/, 'Restart {x}'], [/^Update Orbit to (.+)$/, 'Update Orbit to {x}'], [/^Update (.+)$/, 'Update {x}'], [/^Remove (.+)$/, 'Remove {x}'],
    [/^Set rights (?!of shared)(.+)$/, 'Set rights {x}'], [/^Lock (.+)$/, 'Lock {x}'], [/^Open (.+)$/, 'Open {x}'], [/^Backup (.+)$/, 'Backup {x}'], [/^Put back (.+)$/, 'Put back {x}'], [/^Apply (.+)$/, 'Apply {x}'], [/^Create VM (.+)$/, 'Create VM {x}'], [/^Clone VM (.+)$/, 'Clone VM {x}'], [/^Undo update of (.+)$/, 'Undo update of {x}'], [/^Format (.+) as (.+)$/, 'Format {x} as {y}']];
  if (['Import pool', 'Restore settings', 'Turn on iSCSI', 'Set up the UPS', 'System update', 'Turn on virtual machines', 'Move files', 'Copy files', 'Measure space', 'Find double files', 'Set rights of shared folders'].includes(s)) return t(s);
  for (const [re, k] of map) { const m = s.match(re); if (m) return tf(k, m[1], m[2]); }
  return s;
}
const STATE_EN = { ONLINE: 'OK', DEGRADED: 'Degraded', FAULTED: 'Broken', OFFLINE: 'Offline', UNAVAIL: 'Missing', REMOVED: 'Removed', AVAIL: 'Ready', INUSE: 'In use', SUSPENDED: 'Stopped' };
function tState(s) { return s === 'ONLINE' ? t('OK') : LANG === 'en' ? (STATE_EN[s] || s) : t(s); }
// turns the ZFS scan line into plain words
function tScan(s) {
  const day = d => { const x = Date.parse(d.replace(/^\w+ /, '')); return isNaN(x) ? d : fmtDate(x / 1000); };
  const left = s.match(/([\d.]+%) done(?:, (\S+) to go)?/);
  let m;
  if (/^scrub in progress/.test(s)) return left ? tf('Checking all data: {x} done, about {y} left', left[1], left[2] || '?') : t('Checking all data...');
  if (/^resilver in progress/.test(s)) return left ? tf('Repairing: copying data to the new disk, {x} done, about {y} left', left[1], left[2] || '?') : t('Repairing...');
  if ((m = s.match(/^scrub repaired (\S+) in (\S+) with (\d+) errors on (.+)$/))) return m[3] === '0' ? tf('Last data check: {x}. No problems found.', day(m[4])) : tf('Last data check: {x}. {y} problems found.', day(m[4]), m[3]);
  if ((m = s.match(/^resilvered (\S+) in (\S+) with (\d+) errors on (.+)$/))) return m[3] === '0' ? tf('Last repair: {x}. Finished without problems.', day(m[4])) : tf('Last repair: {x}. {y} problems found.', day(m[4]), m[3]);
  if ((m = s.match(/^scrub canceled on (.+)$/))) return tf('Data check stopped on {x}', day(m[1]));
  return s;
}

const I18N = {};
I18N.nl = {
  "* = everyone, or for example 192.168.1.0/24": "* = iedereen, of bijvoorbeeld 192.168.1.0/24",
  "1. Choose disks": "1. Kies schijven", "2. Choose protection": "2. Kies bescherming", "About": "Over", "Access time": "Toegangstijd",
  "access to": "toegang tot", "Add": "Toevoegen", "Add anyway": "Toch toevoegen",

  "Add disks": "Schijven toevoegen", "Add disks to": "Schijven toevoegen aan", "Add mirror disk": "Spiegelschijf toevoegen", "Address": "Adres",
  "Adds a new group of disks. The pool gets bigger. Tip: use the same protection as the rest of the pool.": "Voegt een nieuwe groep schijven toe. De pool wordt groter. Tip: kies dezelfde bescherming als de rest van de pool.",
  "Add user": "Gebruiker toevoegen", "Admin password": "Beheerderswachtwoord", "Advanced options": "Geavanceerde opties",
  "A fast SSD that speeds up reading often used files (L2ARC).": "Een snelle SSD die vaak gebruikte bestanden sneller leest (L2ARC).",
  "A fast SSD that speeds up sync writes, for example for VMs and NFS (SLOG).": "Een snelle SSD die veilig schrijven versnelt, bijvoorbeeld voor VM's en NFS (SLOG).",
  "After 3 wrong passwords, login is blocked for 5 minutes.": "Na 3 keer een fout wachtwoord is inloggen 5 minuten geblokkeerd.",
  "ALL data on this pool is deleted forever. This cannot be undone.": "ALLE gegevens op deze pool worden voorgoed verwijderd. Dit kan niet ongedaan worden.",
  "All datasets": "Alle datasets", "All disks are in use. Wipe a disk on the Disks tab first, or connect a new disk.": "Alle schijven zijn in gebruik. Wis eerst een schijf bij Schijven, of sluit een nieuwe schijf aan.",
  "All files in {ds} go back to how they were on {date}. Changes made after that, and newer snapshots, are lost.": "Alle bestanden in {ds} gaan terug naar hoe ze waren op {date}. Wat daarna is veranderd, en nieuwere snapshots, is weg.",
  "Allowed network": "Toegestaan netwerk", "All snapshots": "Alle snapshots",
  "All space, no protection. One broken disk = data lost.": "Alle ruimte, geen bescherming. Eén kapotte schijf = alles weg.",
  "Also delete the app data": "Ook de app-gegevens verwijderen", "Always (safest)": "Altijd (veiligst)",
  "A network change is waiting for your OK. Without OK it is undone automatically.": "Een netwerkwijziging wacht op je OK. Zonder OK wordt hij vanzelf teruggedraaid.",
  "A pool combines your disks into one big, safe storage space. You have {n} unused disks.": "Een pool maakt van je schijven één grote, veilige opslag. Je hebt {n} ongebruikte schijven.",
  "App data goes to": "App-gegevens komen in", "App installed": "App geïnstalleerd", "Apply": "Toepassen", "Applying the new settings...": "Nieuwe instellingen worden toegepast...",
  "App removed": "App verwijderd", "Apps": "Apps", "Apps and databases": "Apps en databases", "Apps folder": "Apps-map",

  "Apps that are already installed stay in the old folder.": "Apps die al geïnstalleerd zijn blijven in de oude map.", "App store": "App-winkel", "App updated": "App bijgewerkt",

  "A snapshot is a photo of your files at one moment. If something is deleted or broken (for example by ransomware), you can go back. Snapshots use almost no space.": "Een snapshot is een foto van je bestanden op één moment. Is er iets weg of kapot (bijvoorbeeld door ransomware), dan ga je terug. Snapshots kosten bijna geen ruimte.",
  "A standby disk. ZFS uses it when a disk breaks.": "Een reserveschijf. ZFS gebruikt hem als een schijf kapot gaat.",
  "at a glance": "in één oogopslag", "At least 8 characters.": "Minstens 8 tekens.", "Audiobooks folder": "Map met luisterboeken", "Automatic (DHCP)": "Automatisch (DHCP)",
  "Automatic snapshots": "Automatische snapshots", "Back": "Terug", "Backup": "Backup", "Bad sectors": "Slechte sectoren", "Based on": "Gebaseerd op", "Bring online": "Online zetten",
  "Cancel": "Annuleren", "Cannot reach the NAS": "De NAS is niet bereikbaar", "change": "wijzigen", "Change": "Wijzigen", "Change password": "Wachtwoord wijzigen",
  "Check data": "Controleren", "Check now": "Nu zoeken", "Check the connection": "Controleer de verbinding", "Choose a folder": "Kies een map",
  "Choose the new disk. ZFS copies all data to it, then the old disk can be removed.": "Kies de nieuwe schijf. ZFS kopieert alles ernaartoe, daarna kan de oude schijf eruit.",
  "Choose this folder": "Deze map kiezen", "Claim code (plex.tv/claim)": "Claim-code (plex.tv/claim)", "Clear error counters": "Fouttellers wissen", "Close": "Sluiten",
  "Colour": "Kleur", "Compression": "Compressie", "Connect disks to your NAS to create a pool.": "Sluit schijven aan om een pool te maken.",
  "Connected": "Verbonden", "Connect from your computer": "Verbinden vanaf je computer", "Container": "Container", "containers": "containers",
  "Containers from your apps show up here.": "Containers van je apps staan hier.", "Continue": "Verder", "Copied": "Gekopieerd",
  "Could not load": "Laden lukt niet", "Create": "Maken", "Create a pool": "Maak een pool", "Create a pool first": "Maak eerst een pool",
  "Create a pool first. Datasets are folders inside a pool with their own settings, like a size limit and snapshots.": "Maak eerst een pool. Datasets zijn mappen in een pool met eigen instellingen, zoals een maximale grootte en snapshots.",
  "Created": "Gemaakt", "Create pool": "Pool maken", "Create your admin account": "Maak je beheerdersaccount", "Current password": "Huidig wachtwoord",
  "Custom app": "Eigen app", "d": "d", "Database password": "Databasewachtwoord", "Data check started": "Controle gestart", "Data folder": "Gegevensmap", "Dataset": "Dataset",
  "Dataset created": "Dataset gemaakt", "Dataset deleted": "Dataset verwijderd", "Datasets": "Datasets",
  "Datasets are folders inside a pool with their own settings: size limit, compression and snapshots.": "Datasets zijn mappen in een pool met eigen instellingen: maximale grootte, compressie en snapshots.",
  "days ago": "dagen geleden", "Delete": "Verwijderen", "Delete dataset": "Dataset verwijderen",
  "Delete forever": "Voorgoed verwijderen", "Delete pool": "Pool verwijderen", "Delete snapshot": "Snapshot verwijderen", "Delete user": "Gebruiker verwijderen", "Description": "Omschrijving",
  "Details": "Details", "Disabled (fastest, risky)": "Uit (snelst, riskant)", "Disconnect": "Loskoppelen", "Disconnect disk": "Schijf loskoppelen", "Disk": "Schijf",
  "Disk activity": "Schijfactiviteit", "Disk added as mirror": "Schijf toegevoegd als spiegel", "Disk disconnected": "Schijf losgekoppeld", "Disk health": "Schijfgezondheid",
  "Disk health monitor": "Schijfgezondheid bewaken", "Disk is offline": "Schijf is offline", "Disk is online": "Schijf is online", "Disk is ready": "Schijf is klaar",
  "Disk removed": "Schijf verwijderd", "disks": "schijven", "disk": "schijf", "Disks": "Schijven", "Disks added": "Schijven toegevoegd", "Disk wiped": "Schijf gewist",
  "Documents folder": "Map met documenten", "Done": "Klaar", "Downloads": "Downloads", "Downloads folder": "Downloadmap",
  "Edit": "Bewerken", "Edit share": "Gedeelde map bewerken",
  "(empty)": "(leeg)", "Empty = automatic": "Leeg = automatisch", "Empty = date and time": "Leeg = datum en tijd", "errors": "fouten", "Errors cleared": "Fouten gewist",
  "Every day": "Elke dag", "Every day at": "Elke dag om", "Every Sunday at": "Elke zondag om",
  "Every disk holds the same data. Very safe, fast.": "Elke schijf heeft dezelfde gegevens. Heel veilig, snel.", "Every hour": "Elk uur",
  "Everyone can read": "Iedereen kan lezen", "Everyone in the network": "Iedereen in het netwerk",
  "Everything about": "Alles over",
  "Everything on this disk is erased.": "Alles op deze schijf wordt gewist.", "Every week": "Elke week", "Export": "Exporteren", "Export (disconnect)": "Exporteren (loskoppelen)",
  "Export pool": "Pool exporteren", "Extra": "Extra", "Failing": "Gaat kapot", "fast, recommended": "snel, aangeraden", "fast with big files": "snel met grote bestanden",
  "Files": "Bestanden", "Files restored": "Bestanden teruggezet", "File system": "Bestandssysteem", "Fill in a name": "Vul een naam in",
  "Films and music (big files)": "Films en muziek (grote bestanden)", "Finder > Go > Connect to Server": "Finder > Ga > Verbind met server", "Finish": "Klaar",
  "Fixed address": "Vast adres", "Folder": "Map", "Folder missing": "Map ontbreekt", "Folders for Windows, macOS and Linux": "Mappen voor Windows, macOS en Linux",
  "Folder to back up": "Map om te backuppen", "Folder to show": "Map om te tonen", "Folder with your films, series or music": "Map met je films, series of muziek",
  "For advanced users. The app restarts with the new settings. A backup of the old file is kept.": "Voor gevorderden. De app herstart met de nieuwe instellingen. Het oude bestand wordt bewaard.",
  "For example 500G or 2T. Empty = no limit.": "Bijvoorbeeld 500G of 2T. Leeg = geen grens.",
  "Format disk": "Schijf formatteren",
  "For the Open button": "Voor de knop Openen", "For Windows, macOS and Linux. Use this in most cases.": "Voor Windows, macOS en Linux. Kies dit bijna altijd.",
  "Free": "Vrij", "Full health test": "Volledige test", "Full name": "Volledige naam", "Full test started (can take hours)": "Volledige test gestart (kan uren duren)",
  "Game port": "Spelpoort", "Games": "Games", "Gateway": "Gateway", "General": "Algemeen", "General files": "Gewone bestanden", "Go back": "Terugzetten",
  "Go back to this snapshot": "Terug naar deze snapshot", "Good": "Goed", "Good afternoon": "Goedemiddag", "Good evening": "Goedenavond", "Good morning": "Goedemorgen",
  "Good night": "Goedenacht", "Go to pools": "Naar pools", "group": "groep", "Groups": "Groepen", "h": "u", "Health": "Gezondheid", "Health and temperature": "Gezondheid en temperatuur",
  "Healthy": "Gezond", "Degraded": "Beschadigd", "Hidden": "Verborgen", "Home": "Thuis", "hours": "uur", "hours ago": "uur geleden", "How often": "Hoe vaak",

  "If the NAS cannot be reached after the change, it goes back to the old settings by itself after 90 seconds.": "Is de NAS na de wijziging niet bereikbaar, dan gaat hij na 90 seconden vanzelf terug naar de oude instellingen.",
  "If this disk breaks, ALL data in the pool is lost. Continue?": "Gaat deze schijf kapot, dan is ALLES in de pool weg. Doorgaan?", "Image": "Image", "Import": "Importeren",
  "Import pool": "Pool importeren", "Include sub datasets": "Ook onderliggende datasets", "Inside": "In", "Install": "Installeren", "Install again": "Nog een keer",
  "Install apps like Jellyfin, Immich or Home Assistant with one click from the app store.": "Installeer apps zoals Jellyfin, Immich of Home Assistant met één klik uit de app-winkel.",
  "Installed": "Geïnstalleerd", "Installs, updates and other long jobs show up here.": "Installaties, updates en andere lange taken staan hier.", "Install updates": "Updates installeren",
  "IP address with /24 at the end (normal home network)": "IP-adres met /24 erachter (gewoon thuisnetwerk)", "is installed": "is geïnstalleerd",
  "is turned off. Shares of this type are not reachable.": "staat uit. Mappen van dit type zijn niet bereikbaar.", "just now": "net", "keep": "bewaar", "Keep": "Houden",
  "Language": "Taal", "last": "laatst", "Last test": "Laatste test", "leave empty to keep": "leeg laten = niet wijzigen",
  "Leave on WORKGROUP unless you know you need something else.": "Laat op WORKGROUP staan, tenzij je zeker weet dat het anders moet.",
  "Letters, numbers and - only.": "Alleen letters, cijfers en -.", "Like RAID 5. One disk may break.": "Zoals RAID 5. Eén schijf mag kapot.",
  "Like RAID 6. Two disks may break.": "Zoals RAID 6. Twee schijven mogen kapot.", "Limit": "Grens", "Linux and macOS file sharing": "Bestanden delen met Linux en macOS",
  "Loading...": "Laden...", "Log in": "Inloggen", "Login": "Inloggen", "Log in to manage your NAS.": "Log in om je NAS te beheren.",
  "Logs": "Logboek", "Look": "Uiterlijk", "Lowercase letters and numbers, for example: anna": "Kleine letters en cijfers, bijvoorbeeld: anna",
  "Lowercase, used for the folder and containers": "Kleine letters, voor de map en containers", "m": "m", "Mac computers can back up to this share.": "Mac-computers kunnen een backup maken op deze map.",
  "macOS / Linux discovery (Bonjour)": "Zichtbaar voor macOS / Linux (Bonjour)", "Manage": "Beheren", "Media": "Media", "Media folder": "Mediamap",
  "Memory": "Geheugen", "min ago": "min geleden", "More groups = faster, less space": "Meer groepen = sneller, minder ruimte", "More space": "Meer ruimte", "moved": "verplaatst",
  "Music folder": "Muziekmap", "My apps": "Mijn apps", "name": "naam", "Name": "Naam",
  "{name} can no longer open the shares. Files stay where they are.": "{name} kan de mappen niet meer openen. Bestanden blijven staan.", "Name your NAS": "Geef je NAS een naam",
  "NAS name": "Naam van de NAS", "Needs": "Nodig", "NetBIOS names": "NetBIOS-namen", "Network": "Netwerk", "Network saved": "Netwerk opgeslagen", "New dataset": "Nieuwe dataset",
  "New dataset inside": "Nieuwe dataset hierin", "New folder name": "Naam nieuwe map", "New password": "Nieuw wachtwoord", "New password again": "Nieuw wachtwoord nog een keer",
  "New share": "Nieuwe gedeelde map", "New ZFS features are turned on. Older systems may not be able to read this pool after this.": "Nieuwe ZFS-functies worden aangezet. Oudere systemen kunnen deze pool daarna misschien niet meer lezen.",
  "Next": "Volgende", "NFS (Linux, macOS)": "NFS (Linux, macOS)", "No": "Nee", "No apps found.": "Geen apps gevonden.", "No apps yet": "Nog geen apps",
  "No cable": "Geen kabel", "No containers": "Geen containers", "No datasets": "Geen datasets", "No folders here": "Geen mappen hier", "none": "geen", "None": "Geen",
  "No password": "Geen wachtwoord",
  "No pools found": "Geen pools gevonden", "No pools yet": "Nog geen pools", "No pools yet.": "Nog geen pools.", "No protection": "Geen bescherming",
  "No protection: if one disk breaks, ALL data in the pool is lost.": "Geen bescherming: gaat één schijf kapot, dan is ALLES in de pool weg.",
  "No schedule yet. Tip: take a snapshot every day and keep 14.": "Nog geen planning. Tip: elke dag een snapshot en 14 bewaren.",
  "No SMART": "Geen SMART", "No snapshots yet": "Nog geen snapshots", "No tasks yet": "Nog geen taken", "not made here": "niet hier gemaakt", "not run yet": "nog niet gedraaid",
  "not set": "niet ingesteld", "Not shown in the network list, open it by name.": "Niet zichtbaar in de netwerklijst, open hem met de naam.", "No unused disks": "Geen ongebruikte schijven",
  "No unused disks available": "Geen ongebruikte schijven", "of": "van", "Off": "Uit", "Off (faster)": "Uit (sneller)", "OK": "OK",
  "Older ones are removed": "Oudere worden verwijderd", "On": "Aan", "Open": "Openen", "Open app store": "Open de app-winkel",
  "Open the NAS on its new address and press Keep there.": "Open de NAS op het nieuwe adres en druk daar op Houden.", "optional": "optioneel", "Optional": "Optioneel", "Or NFS": "Of NFS",
  "Overview": "Overzicht", "Overwrite old data": "Oude gegevens overschrijven", "Partitions": "Partities", "Partly running": "Deels actief", "Password": "Wachtwoord",
  "Password again": "Wachtwoord nog een keer", "Password changed": "Wachtwoord gewijzigd", "Password must be at least 8 characters": "Het wachtwoord moet minstens 8 tekens hebben",
  "Passwords and keys for this app are made for you.": "Wachtwoorden en sleutels voor deze app worden voor je gemaakt.",
  "Paste a Docker Compose file, like on Docker Hub or GitHub. Use ./data for files that should stay.": "Plak een Docker Compose-bestand, zoals op Docker Hub of GitHub. Gebruik ./data voor bestanden die moeten blijven.",
  "Path": "Pad", "per group": "per groep", "disk per group": "schijf per groep", "disks per group": "schijven per groep", "Photo library folder": "Fotomap", "Photos": "Foto's", "Please log in": "Log in", "Pool created": "Pool gemaakt", "Pool deleted": "Pool verwijderd",
  "Pool exported": "Pool geëxporteerd", "Pool imported": "Pool geïmporteerd", "Pool name": "Naam van de pool", "Pools": "Pools",
  "Pool upgraded": "Pool bijgewerkt", "port": "poort", "Ports": "Poorten", "Power": "Aan/uit", "Power on": "Aan geweest", "Processor": "Processor", "Projects folder": "Projectenmap",
  "Protection": "Bescherming", "Quick health test": "Snelle test", "Quick test started (about 2 minutes)": "Snelle test gestart (ongeveer 2 minuten)", "raw": "totaal",
  "read": "lezen", "Read cache": "Leescache", "Read health again": "Gezondheid opnieuw lezen", "Read only": "Alleen lezen",
  "recommended": "aangeraden", "recommended: snapshots, checks for errors": "aangeraden: snapshots, zoekt fouten", "Record size": "Blokgrootte", 
  "Refresh": "Vernieuwen", "Remove": "Verwijderen", "Remove app": "App verwijderen", "Remove container": "Container verwijderen", "Remove from mirror": "Uit spiegel halen",
  "Replace disk": "Schijf vervangen", "Replacing disk, this can take a while": "Schijf wordt vervangen, dit kan even duren",
  "Reserved space": "Gereserveerde ruimte", "Restart": "Herstarten", "Restarting...": "Herstarten...", "Restart needed to finish an update.": "Herstart nodig om een update af te maken.",
  "Running": "Actief", "Same as parent": "Zelfde als bovenliggende",
  "Save": "Opslaan", "Save and apply": "Opslaan en toepassen", "Saved": "Opgeslagen", "Search apps": "Apps zoeken", "Searching disks for pools...": "Schijven doorzoeken naar pools...",
  "seconds until undo": "seconden tot terugdraaien", "Secret key": "Geheime sleutel", "Sector size (ashift)": "Sectorgrootte (ashift)", "Security": "Beveiliging", "Select all": "Alles kiezen",
  "Serial": "Serienummer", "Services": "Diensten", "Settings": "Instellingen",
  "Settings and database of this app. Your own files in shares are not touched.": "Instellingen en database van deze app. Je eigen bestanden in gedeelde mappen blijven staan.",
  "Settings key": "Instellingensleutel", "Share app folder": "App-map delen", "Share removed": "Gedeelde map verwijderd", "Shares": "Gedeelde mappen",
  "share": "gedeelde map", "shares": "gedeelde mappen",
  "Share this folder": "Deze map delen", "Sharing": "Delen", "Sharing settings": "Instellingen voor delen", "Show in the network": "Zichtbaar in het netwerk",
  "Shows up as /mnt/name": "Komt in /mnt/naam", "Shut down": "Uitzetten", "simple, works everywhere on Linux": "simpel, werkt overal op Linux", "Single disk": "Losse schijf",
  "Size": "Grootte", "Size limit": "Maximale grootte", "Size: use a number like 500G or 2T": "Grootte: gebruik een getal zoals 500G of 2T", "Sleeping": "Slaapt",
  "smaller, more CPU": "kleiner, meer CPU", "Small for databases, 1M for big files.": "Klein voor databases, 1M voor grote bestanden.", "SMB (Windows, macOS)": "SMB (Windows, macOS)",
  "Snapshot": "Snapshot", "Snapshot deleted": "Snapshot verwijderd", "Snapshots": "Snapshots", "snapshots, flexible": "snapshots, flexibel", "Snapshot taken": "Snapshot gemaakt",
  "Some chosen disks still have old data. It will be erased.": "Op sommige gekozen schijven staan nog oude gegevens. Die worden gewist.",
  "Space kept free only for this dataset.": "Ruimte die alleen voor deze dataset vrij blijft.", "Spare": "Reserve", "Spares": "Reserves", "Special": "Speciaal", "SSH": "SSH",
  "Standard": "Standaard", "Start": "Starten", "Status": "Status", "Stay logged in for": "Ingelogd blijven", "Stop": "Stoppen", "Stopped": "Gestopt", "Stop SSH": "SSH stoppen",
  "Storage": "Opslag", "Stripe": "Stripe", "sub datasets": "onderliggende datasets", "Sync folder": "Sync-map", "Sync writes": "Veilig schrijven", "System": "Systeem",
  "System disk": "Systeemschijf", "Take offline": "Offline halen", "Take one now, or turn on automatic snapshots.": "Maak er nu een, of zet automatische snapshots aan.",
  "Take snapshot": "Snapshot maken", "Task failed": "Taak mislukt", "Temp": "Temp", "Temperature": "Temperatuur", "The app is stopped and removed.": "De app wordt gestopt en verwijderd.",
  "The chosen disk gets a full copy of this disk. Your data is then protected.": "De gekozen schijf krijgt een volledige kopie van deze schijf. Je gegevens zijn dan beschermd.",
  "The dataset, all files in it and its snapshots are deleted forever.": "De dataset, alle bestanden erin en de snapshots worden voorgoed verwijderd.",
  "The disk is unmounted. The data stays on it.": "De schijf wordt losgekoppeld. De gegevens blijven erop.",
  "The disks are not the same size. The smallest disk sets the size for all disks in a group.": "De schijven zijn niet even groot. De kleinste schijf bepaalt de grootte voor alle schijven in een groep.",
  "The name in the network. Letters, numbers and - only.": "De naam in het netwerk. Alleen letters, cijfers en -.", "The NAS is turned off.": "De NAS staat uit.",
  "The NAS restarts. This takes about a minute.": "De NAS herstart. Dit duurt ongeveer een minuut.", "The NAS turns off. Turn it on again with the power button.": "De NAS gaat uit. Zet hem weer aan met de aan-knop.",
  "The passwords are not the same": "De wachtwoorden zijn niet hetzelfde",
  "The pool is disconnected safely. Data stays on the disks, you can import it again later or in another NAS.": "De pool wordt veilig losgekoppeld. De gegevens blijven op de schijven, je kunt hem later weer importeren, ook in een andere NAS.",
  "There are no pools on the connected disks that can be imported.": "Er staan geen pools op de schijven die je kunt importeren.",
  "These pools were found on your disks, for example from another NAS.": "Deze pools staan op je schijven, bijvoorbeeld van een andere NAS.",
  "The share {name} is removed. The files in the folder stay where they are.": "De gedeelde map {name} wordt verwijderd. De bestanden blijven staan.",
  "This disk is taken out of the mirror. The other disk keeps the data.": "Deze schijf gaat uit de spiegel. De andere schijf houdt de gegevens.",
  "This name shows up on your computers in the network.": "Deze naam zie je op je computers in het netwerk.", "This page reconnects by itself.": "Deze pagina maakt vanzelf weer verbinding.",
  "threads": "threads", "Three disks may break. For big arrays.": "Drie schijven mogen kapot. Voor grote opstellingen.", "Time": "Tijd", "Time Machine": "Time Machine",
  "Time zone": "Tijdzone", "to confirm": "om te bevestigen", "Tools": "Hulpmiddelen", "total": "totaal", "TRIM (SSD)": "TRIM (SSD)", "TRIM started": "TRIM gestart",
  "Turned on": "Aan", "Turn on": "Aanzetten", "Type": "Type", "Type (PAPER, FABRIC, VANILLA)": "Soort (PAPER, FABRIC, VANILLA)",
  "Type this in the File Explorer address bar": "Typ dit in de adresbalk van Verkenner", "Undo": "Terugdraaien", "Undone": "Teruggedraaid", "unreadable": "onleesbaar",
  "Unused": "Ongebruikt", "Update": "Bijwerken", "Updates": "Updates", "updates available": "updates beschikbaar", "Updates installed": "Updates geïnstalleerd",
  "Updates & power": "Updates en aan/uit", "Upgrade": "Bijwerken", "Upgrade pool features": "Poolfuncties bijwerken", "Uptime": "Aan sinds", "Usable": "Bruikbaar",
  "Usable space": "Bruikbare ruimte", "Use as single disk": "Als losse schijf gebruiken", "Used": "Gebruikt", "Used for": "Gebruikt voor", "User added": "Gebruiker toegevoegd",
  "User deleted": "Gebruiker verwijderd", "Username": "Gebruikersnaam", "Users": "Gebruikers",

  "Use this disk on its own, without other disks. Good for backups, downloads or a USB disk.": "Gebruik deze schijf los, zonder andere schijven. Goed voor backups, downloads of een USB-schijf.",
  "Use when a disk still has an old pool on it.": "Gebruik dit als er nog een oude pool op een schijf staat.", "Usually your router": "Meestal je router", "Version": "Versie",
  "Virtual": "Virtueel", "waiting": "wachtend", "Warning": "Let op", "Warnings and errors": "Waarschuwingen en fouten", "Wear": "Slijtage", "Web port": "Webpoort",
  "Web port (fixed)": "Webpoort (vast)", "Web port (https)": "Webpoort (https)", "Web port (optional)": "Webpoort (optioneel)", "Welcome": "Welkom", "Welcome back": "Welkom terug",
  "Windows, macOS and Linux file sharing": "Bestanden delen met Windows, macOS en Linux",
  "Windows / macOS share (case insensitive)": "Windows / macOS-map (hoofdletters maken niet uit)", "Windows network discovery": "Zichtbaar in Windows-netwerk", "Wipe": "Wissen",
  "Wipe disk": "Schijf wissen", "Workgroup": "Werkgroep", "write": "schrijven", "Write log": "Schrijflog", "years": "jaar", "Yes, force": "Ja, forceren",
  "You can then only reach the system through this page or a screen.": "Je komt dan alleen nog bij het systeem via deze pagina of een scherm.",
  "You have no storage pool yet. Create one to start storing files.": "Je hebt nog geen pool. Maak er een om bestanden op te slaan.",

  "Your NAS is ready": "Je NAS is klaar",
  "Your NAS shows up in Windows Explorer and the macOS Finder by itself.": "Je NAS verschijnt vanzelf in Windows Verkenner en de macOS Finder.",
  "Your public address or domain": "Je openbare adres of domein", "Your system is up to date.": "Je systeem is bijgewerkt.", "You use this to log in to this page.": "Hiermee log je in op deze pagina.",
  "ZFS event daemon": "ZFS-meldingen", "ZFS is not loaded on this system. Pools are not available.": "ZFS is niet geladen. Pools werken nu niet.",
  "Let's set up your NAS. This takes one minute.": "We gaan je NAS instellen. Dit duurt één minuut.", "day": "dag", "days": "dagen",
  "disk may break": "schijf mag kapot", "disks may break": "schijven mogen kapot",
  "All": "Alles", "Popular": "Populair",
  "Docker": "Docker", "SMB": "SMB",
  "storage folders": "opslagmappen", "Disks are managed by the host": "Schijven worden beheerd door de host",
  "No storage from the host yet.": "Nog geen opslag van de host.", "How to add storage": "Opslag toevoegen",
  "This NAS runs in a container. The network is set on the host (for example in Proxmox).": "Deze NAS draait in een container. Het netwerk stel je in op de host (bijvoorbeeld in Proxmox).",
  "New folder": "Nieuwe map", "This NAS runs in a container. The host (for example Proxmox) manages the disks and ZFS. Here you share the storage and run apps.": "Deze NAS draait in een container. De host (bijvoorbeeld Proxmox) beheert de schijven en ZFS. Hier deel je de opslag en draai je apps.",
  "Ready": "Klaar", "Share": "Delen", "The NAS cannot write here. Run this on the host to fix it:": "De NAS kan hier niet schrijven. Voer dit uit op de host om het op te lossen:",
  "folder on the host": "map op de host", "No storage from the host yet": "Nog geen opslag van de host",
  "Give this container a disk or folder from the host. Then it shows up here and you can share it.": "Geef deze container een schijf of map van de host. Dan verschijnt hij hier en kun je hem delen.",
  "Folders on the container disk": "Mappen op de schijf van de container", "free": "vrij", "Good for app settings, not for many files": "Goed voor app-instellingen, niet voor veel bestanden",
  "Apps can keep their settings here, for example in /mnt/apps.": "Apps kunnen hier hun instellingen bewaren, bijvoorbeeld in /mnt/apps.", "Must start with /mnt/": "Moet beginnen met /mnt/",
  "Folder created": "Map gemaakt", "In Proxmox, give this container a disk or a folder. Do this with the container turned off.": "Geef deze container in Proxmox een schijf of map. Doe dit terwijl de container uit staat.",
  "Option 1: a new disk (easiest)": "Optie 1: een nieuwe schijf (makkelijkst)", "Proxmox > this container > Resources > Add > Mount Point. Choose a storage and size, and as path": "Proxmox > deze container > Resources > Add > Mount Point. Kies een opslag en grootte, en als pad",
  "Option 2: an existing folder or ZFS dataset on the host": "Optie 2: een bestaande map of ZFS-dataset op de host",
  "Run this on the Proxmox host. Replace 123 with the number of this container and /tank/data with your folder:": "Voer dit uit op de Proxmox-host. Vervang 123 door het nummer van deze container en /tank/data door je map:",
  "The second line lets the NAS write in the folder. Click the box to copy.": "De tweede regel laat de NAS in de map schrijven. Klik op het vak om te kopiëren.",
  "Snapshots and disk health": "Snapshots en schijfgezondheid",
  "With ZFS on the host, make snapshots in Proxmox or with a tool like Sanoid on the host. Disk health is also checked on the host.": "Met ZFS op de host maak je snapshots in Proxmox of met een tool zoals Sanoid op de host. Schijfgezondheid controleer je ook op de host.",
  "Files app > Other locations": "Bestanden > Andere locaties",
  "in a container the disks are managed by the host": "In een container beheert de host de schijven", "in a container the network is set on the host": "In een container stel je het netwerk in op de host",
  "Always use a secure connection (https)": "Altijd een beveiligde verbinding gebruiken (https)",
  "Your browser shows a warning the first time, because the certificate is made by the NAS itself. That is normal.": "Je browser geeft de eerste keer een waarschuwing, omdat de NAS het certificaat zelf maakt. Dat is normaal.",
  "Forgot your password?": "Wachtwoord vergeten?", "Log in on the NAS itself (screen and keyboard, or SSH) and run:": "Log in op de NAS zelf (scherm en toetsenbord, of SSH) en voer uit:",
  "Then open this page again and create a new admin account. Your files, shares and apps stay as they are.": "Open daarna deze pagina opnieuw en maak een nieuw beheerdersaccount. Je bestanden, gedeelde mappen en apps blijven zoals ze zijn.",
  "name, folder and description may not contain special characters": "Naam, map en omschrijving mogen geen speciale tekens bevatten",
  "this folder would be on the system disk, is the pool connected?": "Deze map zou op de systeemschijf komen. Is de pool aangesloten?",
  "zfs (old)": "oude ZFS-gegevens",
  // backend errors
  "wrong username or password": "Verkeerde gebruikersnaam of wachtwoord", "not logged in": "Niet ingelogd", "current password is wrong": "Huidig wachtwoord klopt niet",
  "password must be at least 8 characters": "Het wachtwoord moet minstens 8 tekens hebben", "invalid pool name": "Ongeldige poolnaam", "a pool with this name exists": "Er is al een pool met deze naam",
  "choose at least one disk": "Kies minstens één schijf", "type the pool name to confirm": "Typ de poolnaam om te bevestigen", "type the name to confirm": "Typ de naam om te bevestigen",
  "disk is in use, wipe it first": "De schijf is in gebruik, wis hem eerst",
  "the folder must be on a pool or disk (under /mnt)": "De map moet op een pool of schijf staan (in /mnt)", "turn on SMB or NFS": "Zet SMB of NFS aan",
  "a share with this name exists": "Er is al een gedeelde map met deze naam", "this name is reserved": "Deze naam is gereserveerd", "this name is already taken": "Deze naam bestaat al",
  "an app with this name exists": "Er is al een app met deze naam",
  "choose a folder on a pool (under /mnt)": "Kies een map op een pool (in /mnt)", "confirm or undo the last change first": "Bevestig of draai eerst de vorige wijziging terug",
  "address must look like 192.168.1.10/24": "Het adres moet eruitzien als 192.168.1.10/24", "bad gateway": "Ongeldige gateway", "invalid name": "Ongeldige naam",
  "share name: letters, numbers, space, . _ - (max 40)": "Naam: letters, cijfers, spatie, . _ - (max 40)", "username: lowercase letters, numbers, - and _": "Gebruikersnaam: kleine letters, cijfers, - en _",
  "username: lowercase letters, numbers, - and _ only": "Gebruikersnaam: alleen kleine letters, cijfers, - en _", "name: lowercase letters, numbers, - and _": "Naam: kleine letters, cijfers, - en _",
  "compose file needs a services: section": "Het compose-bestand heeft een services:-deel nodig", "unknown dataset": "Onbekende dataset", "setup already done": "Instellen is al gedaan", "a folder with this name already has files in it": "Er staat al een map met bestanden onder deze naam",
};
Object.assign(I18N.nl, {
  "A new version of": "Er is een nieuwe versie van", "A sleeping disk uses less power and stays cooler. Waking up takes a few seconds.": "Een slapende schijf gebruikt minder stroom en blijft koeler. Wakker worden duurt een paar seconden.",
  "AVAIL": "Klaar", "Always": "Altijd", "Apply {x}": "{x} toepassen", "Automatic": "Automatisch", "Automatic follows the setting of your computer or phone.": "Automatisch volgt de instelling van je computer of telefoon.",
  "Clock is in sync": "Klok loopt gelijk", "Clock not in sync": "Klok loopt niet gelijk", "Create pool {x}": "Pool {x} maken", "DEGRADED": "Beschadigd", "Dark": "Donker",
  "Disk {x} reports SMART errors": "Schijf {x} meldt SMART-fouten", "Empty = standard servers. More servers: separate with a space.": "Leeg = standaard servers. Meer servers: scheid ze met een spatie.",
  "FAULTED": "Kapot", "Format {x} as {y}": "{x} formatteren als {y}", "INUSE": "In gebruik", "Install {x}": "{x} installeren",
  "Leave on 1500 unless your network uses jumbo frames (9000).": "Laat op 1500 staan, tenzij je netwerk jumbo frames (9000) gebruikt.", "Light": "Licht",
  "Log in with a terminal, for advanced users.": "Inloggen met een terminal, voor gevorderden.", "Log in with password": "Inloggen met wachtwoord", "MTU must be 576-9216": "MTU moet 576 tot 9216 zijn",
  "NFS network: use * or an address like 192.168.1.0/24": "NFS-netwerk: gebruik * of een adres zoals 192.168.1.0/24", "Never": "Nooit", "OFFLINE": "Offline", "ONLINE": "Online",
  "Off = only with a key": "Uit = alleen met een sleutel", "Pool {x} is almost full": "Pool {x} is bijna vol", "Pool {x} is {y}": "Pool {x} is {y}", "REMOVED": "Verwijderd",
  "Remote access": "Toegang op afstand", "Remove {x}": "{x} verwijderen", "Restart {x}": "{x} herstarten", "SSH port": "SSH-poort", "SUSPENDED": "Gepauzeerd",
  "Saved. The page moves to the new port.": "Opgeslagen. De pagina gaat naar de nieuwe poort.",
  "Security and bug fixes for Debian, the operating system that runs under the NAS. Install them now and then.": "Beveiliging en reparaties voor Debian, het besturingssysteem onder de NAS. Installeer ze af en toe.",
  "Share {x} still uses this, remove it first": "Gedeelde map {x} gebruikt dit nog, verwijder die eerst", "Sleep after": "Slapen na", "Sleep when idle": "Slapen als ongebruikt",
  "Start {x}": "{x} starten", "Stop {x}": "{x} stoppen", "Sync now": "Nu gelijkzetten", "System update": "Systeemupdate", "System updates": "Systeemupdates", "Theme": "Thema",
  "Time servers (NTP)": "Tijdservers (NTP)", "UNAVAIL": "Weg", "Update Orbit to {x}": "Orbit bijwerken naar {x}", "Update failed": "Update mislukt", "Update {x}": "{x} bijwerken",
  "Updating...": "Bijwerken...", "Web port (http)": "Webpoort (http)", "You have": "Je hebt", "You have the newest version": "Je hebt de nieuwste versie",
  "Your settings, shares and apps stay. The page reloads by itself.": "Je instellingen, gedeelde mappen en apps blijven. De pagina laadt vanzelf opnieuw.",
  "app not found": "App niet gevonden", "ashift must be 9-16": "ashift moet 9 tot 16 zijn", "bad address": "Ongeldig adres", "bad device": "Ongeldige schijf", "bad id": "Ongeldig id",
  "bad name": "Ongeldige naam", "bad record size": "Ongeldige blokgrootte", "bad schedule": "Ongeldige planning", "bad value": "Ongeldige waarde", "choose disks": "Kies schijven",
  "disk not found": "Schijf niet gevonden", "http and https need different ports": "http en https hebben verschillende poorten nodig",
  "in a container this is set on the host": "In een container stel je dit in op de host", "invalid name: letters, numbers and - only": "Ongeldige naam: alleen letters, cijfers en -",
  "invalid snapshot name": "Ongeldige snapshotnaam", "is available": "is beschikbaar", "is available.": "is beschikbaar.", "keep must be 1-1000": "Bewaren moet 1 tot 1000 zijn",
  "kind must be short or long": "Kies kort of lang", "minutes": "minuten", "missing header": "Ongeldig verzoek", "name: letters, numbers, - and _ (max 16)": "Naam: letters, cijfers, - en _ (max 16)",
  "no UUID": "Geen UUID gevonden", "no connection to the update server": "Geen verbinding met de updateserver", "no new version available": "Geen nieuwe versie beschikbaar",
  "not a disk managed here": "Deze schijf wordt hier niet beheerd", "only /mnt can be browsed": "Alleen /mnt kan bekeken worden", "partition not found": "Partitie niet gevonden",
  "path is not a folder": "Dit pad is geen map", "port must be 1-65535": "De poort moet 1 tot 65535 zijn", "setup required": "Eerst instellen",
  "the download is damaged (checksum does not match), nothing was changed": "De download is beschadigd (controlegetal klopt niet), er is niets veranderd",
  "the new version does not start correctly, nothing was changed": "De nieuwe versie start niet goed, er is niets veranderd",
  "the update information is not valid": "De update-informatie klopt niet", "there is no previous version": "Er is geen vorige versie",
  "time server: use names like pool.ntp.org": "Tijdserver: gebruik namen zoals pool.ntp.org", "too many attempts, try again in {x}": "Te vaak fout, probeer het over {x} opnieuw",
  "unknown action": "Onbekende actie", "unknown app": "Onbekende app", "unknown compression": "Onbekende compressie", "unknown file system": "Onbekend bestandssysteem",
  "unknown kind": "Onbekende soort", "unknown network port": "Onbekende netwerkpoort", "unknown pool": "Onbekende pool", "unknown service": "Onbekende dienst",
  "unknown snapshot": "Onbekende snapshot", "unknown unit": "Onbekende dienst", "unknown user": "Onbekende gebruiker",
  "workgroup: letters, numbers and - (max 15)": "Werkgroep: letters, cijfers en - (max 15)", "{x} is in use ({y})": "{x} is in gebruik ({y})", "{x} is required": "{x} is verplicht",
  "{x} needs at least {y} disks": "{x} heeft minstens {y} schijven nodig", "{x} {y} is already in use, choose another": "{x} {y} is al in gebruik, kies een andere"
});
Object.assign(I18N.nl, { "{x} min ago": "{x} min geleden", "{x} hours ago": "{x} uur geleden", "{x} days ago": "{x} dagen geleden", "Tasks": "Taken", "Log out": "Uitloggen" });
// added in 0.3.1
Object.assign(I18N.nl, {
"AI": "AI",
"Books folder": "Map met boeken",
"Comics folder": "Map met strips",
"Output folder": "Map voor het resultaat",
"MQTT port": "MQTT-poort",
"Server name": "Servernaam",
"World name": "Naam van de wereld",
"Server password (5+ characters)": "Serverwachtwoord (5+ tekens)",
"Tailscale auth key": "Tailscale-sleutel (auth key)",
"Tunnel token (from Cloudflare)": "Tunnel-token (van Cloudflare)",
"Write it down: you log in with it.": "Schrijf het op: hiermee log je in.",
"Friends need it to join.": "Vrienden hebben het nodig om mee te doen.",
"Make one at login.tailscale.com > Settings > Keys": "Maak er een op login.tailscale.com > Settings > Keys",
"Cloudflare dashboard > Zero Trust > Networks > Tunnels": "Cloudflare-dashboard > Zero Trust > Networks > Tunnels"
});
// added in 0.4.0
Object.assign(I18N.nl, {
"Also delete its disk": "Ook de schijf verwijderen",
"Choose a file": "Kies een bestand",
"Create VM": "VM maken",
"Create VM {x}": "VM {x} maken",
"Delete VM": "VM verwijderen",
"Disk (GB)": "Schijf (GB)",
"Do not start with the NAS": "Niet starten met de NAS",
"Eject ISO": "ISO uitwerpen",
"Everything inside the VM is lost.": "Alles in de VM gaat verloren.",
"First login: guacadmin / guacadmin. Change it right away.": "Eerste keer inloggen: guacadmin / guacadmin. Verander het meteen.",
"Force off": "Geforceerd uitzetten",
"ISO ejected": "ISO uitgeworpen",
"ISO file": "ISO-bestand",
"ISO inserted": "ISO geplaatst",
"Insert ISO": "ISO plaatsen",
"Like pulling the plug. Unsaved work in the VM is lost.": "Zoals de stekker eruit trekken. Niet-opgeslagen werk in de VM gaat verloren.",
"Make your first VM. You need an ISO file of the system you want to install, for example Ubuntu or Windows.": "Maak je eerste VM. Je hebt een ISO-bestand nodig van het systeem dat je wilt installeren, bijvoorbeeld Ubuntu of Windows.",
"Memory (GB)": "Geheugen (GB)",
"Modern start-up. Leave on unless an old system needs BIOS.": "Moderne opstartmanier. Laat aan, tenzij een oud systeem BIOS nodig heeft.",
"New VM": "Nieuwe VM",
"No VMs yet": "Nog geen VM's",
"Not available in a container": "Niet beschikbaar in een container",
"Other": "Anders",
"Own address in your network": "Eigen adres in je netwerk",
"Paused": "Gepauzeerd",
"Processors": "Processoren",
"Processors and memory": "Processoren en geheugen",
"Put ISO files in a share first, then pick them here.": "Zet ISO-bestanden eerst in een gedeelde map en kies ze dan hier.",
"Run Windows, Linux or other systems on your NAS. You see their screen right here in the browser. This installs about 300 MB of extra software.": "Draai Windows, Linux of andere systemen op je NAS. Je ziet hun scherm hier in de browser. Dit installeert ongeveer 300 MB extra software.",
"Screen": "Scherm",
"Start right away": "Meteen starten",
"Start with the NAS": "Starten met de NAS",
"Starts with the NAS": "Start mee met de NAS",
"The VM is turned off and removed.": "De VM wordt uitgezet en verwijderd.",
"The screen opens so you can install the system.": "Het scherm gaat open zodat je het systeem kunt installeren.",
"This NAS has": "Deze NAS heeft",
"This processor does not offer virtualization (KVM). Turn on VT-x / AMD-V in the BIOS. In a Proxmox VM, set the CPU type to \"host\".": "Deze processor biedt geen virtualisatie (KVM). Zet VT-x / AMD-V aan in het BIOS. In een Proxmox-VM: zet het CPU-type op \"host\".",
"Through the NAS (simple)": "Via de NAS (simpel)",
"Tip: \"Shut down\" asks the system inside the VM to turn off. If it does not react, use \"Force off\" in the menu.": "Tip: \"Uitzetten\" vraagt het systeem in de VM om uit te gaan. Reageert het niet, gebruik dan \"Geforceerd uitzetten\" in het menu.",
"Turn on virtual machines": "Virtuele machines aanzetten",
"VM created": "VM gemaakt",
"VM deleted": "VM verwijderd",
"Virtual machines": "Virtuele machines",
"Virtual machines are on": "Virtuele machines staan aan",
"Virtual machines need direct access to the processor. Make them in Proxmox instead.": "Virtuele machines hebben directe toegang tot de processor nodig. Maak ze in Proxmox.",
"Where the disk is stored": "Waar de schijf wordt opgeslagen",
"With an own address other computers can reach the VM. The NAS itself then cannot.": "Met een eigen adres kunnen andere computers bij de VM. De NAS zelf dan niet.",
"a VM with this name exists": "Er is al een VM met deze naam",
"bad request": "Ongeldig verzoek",
"check processors and memory": "Controleer processoren en geheugen",
"check processors, memory and disk size": "Controleer processoren, geheugen en schijfgrootte",
"choose an .iso file under /mnt": "Kies een .iso-bestand in /mnt",
"cores": "kernen",
"name: letters, numbers, - and _": "Naam: letters, cijfers, - en _",
"the ISO file was not found": "Het ISO-bestand is niet gevonden",
"the VM is not running": "De VM draait niet",
"this VM has no CD drive": "Deze VM heeft geen cd-station",
"turn on virtual machines first": "Zet eerst virtuele machines aan",
"virtual machines do not work in a container": "Virtuele machines werken niet in een container",
"Full screen": "Volledig scherm",
"Reconnect": "Opnieuw verbinden",
"Connecting...": "Verbinden..."
});

// 0.5.0: files, app updates, VM extras
Object.assign(I18N.nl, {
"A snapshot saves the whole VM (disk and settings). Going back needs the VM to be shut down.": "Een snapshot bewaart de hele VM (schijf en instellingen). Terug gaan kan alleen als de VM uit staat.",
"All apps are up to date": "Alle apps zijn bijgewerkt",
"All storage": "Alle opslag",
"Always valid": "Altijd geldig",
"Anyone with the link can download this, without an account.": "Iedereen met de link kan dit downloaden, zonder account.",
"Apps updated": "Apps bijgewerkt",
"Check for updates": "Zoek naar updates",

"Clone": "Klonen",
"Copy": "Kopiëren",
"Create a pool or connect a disk first.": "Maak eerst een pool of sluit een schijf aan.",
"Deleted": "Verwijderd",
"Deleted files cannot be brought back here. A recycle bin or snapshot can still have them.": "Verwijderde bestanden komen hier niet terug. Een prullenbak of snapshot kan ze nog hebben.",
"Download": "Downloaden",
"Download as zip": "Downloaden als zip",
"Drop files here or press Upload.": "Sleep bestanden hierheen of druk op Uploaden.",
"Give a device from the NAS to this VM, like a USB stick, a Zigbee dongle or a graphics card. While the VM has it, the NAS cannot use it.": "Geef een apparaat van de NAS aan deze VM, zoals een USB-stick, een Zigbee-dongle of een videokaart. Zolang de VM het heeft, kan de NAS het niet gebruiken.",
"Go to the folder and press Paste here": "Ga naar de map en druk op Hier plakken",
"IOMMU is off. Turn on VT-d / AMD-Vi in the BIOS to give PCI devices to a VM.": "IOMMU staat uit. Zet VT-d / AMD-Vi aan in de BIOS om PCI-apparaten aan een VM te geven.",
"Links": "Links",
"Make link": "Link maken",

"Makes a full copy of this VM with its own disk.": "Maakt een volledige kopie van deze VM met een eigen schijf.",
"Move": "Verplaatsen",
"Name of the copy": "Naam van de kopie",
"No USB devices found": "Geen USB-apparaten gevonden",
"No devices found": "Geen apparaten gevonden",

"No storage yet": "Nog geen opslag",
"Open a pool or disk first": "Open eerst een pool of schijf",
"PCI devices can only be changed while the VM is shut down. A graphics card often needs extra steps in the VM. This is still beta.": "PCI-apparaten kun je alleen wijzigen als de VM uit staat. Een videokaart heeft in de VM vaak extra stappen nodig. Dit is nog beta.",
"Paste here": "Hier plakken",
"Rename": "Naam wijzigen",
"Share link": "Deellink",
"Share links": "Deellinks",
"Snapshots work when the VM is stored on a ZFS pool. New VMs on a pool get them automatically.": "Snapshots werken als de VM op een ZFS-pool staat. Nieuwe VM's op een pool krijgen ze vanzelf.",
"Stop updating automatically": "Niet meer vanzelf bijwerken",
"The VM goes back to how it was at that moment. Everything after that is lost.": "De VM gaat terug naar hoe hij op dat moment was. Alles daarna is weg.",
"The VM is running. A snapshot now is like pulling the plug at that moment. Shut it down first for the safest snapshot.": "De VM draait. Een snapshot nu is alsof je op dat moment de stekker eruit trekt. Zet hem eerst uit voor de veiligste snapshot.",
"This folder is empty": "Deze map is leeg",
"USB and PCI devices": "USB- en PCI-apparaten",
"Update all": "Alles bijwerken",
"Update automatically (at night)": "Vanzelf bijwerken ('s nachts)",
"Upload": "Uploaden",
"Upload stopped": "Upload gestopt",
"Uploaded": "Geüpload",
"VM cloned": "VM gekloond",
"VM not found": "VM niet gevonden",
"Valid for": "Geldig voor",
"Valid until": "Geldig tot",
"a folder cannot go inside itself": "een map kan niet in zichzelf",
"all apps are up to date": "alle apps zijn bijgewerkt",
"auto update": "vanzelf bijwerken",
"bad path": "ongeldig pad",
"bad upload": "ongeldige upload",
"file not found": "bestand niet gevonden",
"files": "bestanden",
"folder not found": "map niet gevonden",
"graphics card, sound, network, controllers": "videokaart, geluid, netwerk, controllers",
"items": "items",
"no digest": "geen digest",
"only /mnt can be used": "alleen /mnt kan gebruikt worden",
"registry wants a login": "registry wil een login",
"selected": "geselecteerd",
"shut down the VM first": "zet de VM eerst uit",
"snapshots need the VM on a ZFS pool": "snapshots hebben de VM op een ZFS-pool nodig",
"this VM has no disk": "deze VM heeft geen schijf",
"this item cannot be deleted here": "dit kan hier niet verwijderd worden",
"this name already exists": "deze naam bestaat al",
"used by": "gebruikt door",
"Clone VM {x}": "VM {x} klonen",
"Move files": "Bestanden verplaatsen",
"Copy files": "Bestanden kopiëren"
});

// 0.5.1: share links over the internet
Object.assign(I18N.nl, {
"Click to copy.": "Klik om te kopiëren.",
"Connecting... The first time Orbit downloads the tunnel program, this can take a minute.": "Verbinden... De eerste keer downloadt Orbit het tunnelprogramma, dat kan een minuut duren.",
"In Cloudflare Zero Trust make a tunnel, then add a public hostname (for example files.yourdomain.com) with service http://localhost:8790. Paste the tunnel token here.": "Maak in Cloudflare Zero Trust een tunnel en voeg een public hostname toe (bijvoorbeeld files.jouwdomein.nl) met service http://localhost:8790. Plak hier de tunnel-token.",
"Internet": "Internet",
"Online at": "Online op",
"Own domain: a fixed address with your Cloudflare tunnel": "Eigen domein: een vast adres met je Cloudflare-tunnel",
"Quick: free, no account, the address changes after a restart": "Snel: gratis, geen account, het adres verandert na een herstart",
"Saved. Leave empty to keep it.": "Opgeslagen. Laat leeg om hem te houden.",
"Share links then also work outside your home. Orbit uses a free Cloudflare tunnel for this: no router settings needed, and only the share links can be reached. The Orbit web page itself stays private.": "Deellinks werken dan ook buiten je huis. Orbit gebruikt hiervoor een gratis Cloudflare-tunnel: je hoeft niks in je router te doen, en alleen de deellinks zijn bereikbaar. De Orbit-pagina zelf blijft privé.",
"Share links work from the internet": "Deellinks werken via internet",
"Share over the internet": "Delen via internet",
"The internet address changes when the NAS restarts. Then copy the link again here.": "Het internetadres verandert als de NAS herstart. Kopieer de link dan hier opnieuw.",
"This link only works in your own network.": "Deze link werkt alleen in je eigen netwerk.",
"This link works from anywhere on the internet.": "Deze link werkt overal via internet.",
"Tunnel token": "Tunnel-token",
"Web address": "Webadres",
"fill in the tunnel token and the address": "vul de tunnel-token en het adres in",
"the tunnel stopped": "de tunnel is gestopt"
});
Object.assign(I18N.nl, {"Services & logs": "Diensten en logs"});
Object.assign(I18N.nl, {"These links work from anywhere on the internet.": "Deze links werken overal via internet.", "These links only work in your own network.": "Deze links werken alleen in je eigen netwerk."});

// 0.5.2: clearer texts
Object.assign(I18N.nl, {
"Advanced": "Geavanceerd",

"Apps and file copies stop while the NAS restarts or is off.": "Apps en kopieën van bestanden stoppen zolang de NAS herstart of uit staat.",
"Apps cannot run right now.": "Apps kunnen nu niet draaien.",
"Apps save their data in": "Apps bewaren hun gegevens in",
"Docker started": "Docker gestart",
"Docker, the program that runs the apps, is stopped.": "Docker, het programma dat de apps laat draaien, staat uit.",
"Install apps from the app store": "Installeer apps uit de app store",
"Mirror": "Spiegel",
"No folder for app data yet. It is chosen by itself when you install the first app.": "Nog geen map voor app-gegevens. Die wordt vanzelf gekozen bij je eerste app.",
"No network cards found": "Geen netwerkkaarten gevonden",
"Recommended": "Aanbevolen",
"Saved by compression": "Bespaard door compressie",
"Single disk, no protection": "Eén schijf, geen bescherming",
"Start Docker": "Docker starten",
"This page could not be loaded": "Deze pagina kon niet laden",
"Try again": "Opnieuw proberen",
"Your apps": "Je apps",
"make a pool or connect storage first, apps need a place for their data": "maak eerst een pool of sluit opslag aan, apps hebben een plek nodig voor hun gegevens",
"Checking all data...": "Alle gegevens worden gecontroleerd...",
"Repairing...": "Bezig met herstellen...",
"Checking all data: {x} done, about {y} left": "Alle gegevens controleren: {x} klaar, nog ongeveer {y}",
"Repairing: copying data to the new disk, {x} done, about {y} left": "Herstellen: gegevens naar de nieuwe schijf kopiëren, {x} klaar, nog ongeveer {y}",
"Last data check: {x}. No problems found.": "Laatste controle: {x}. Geen problemen gevonden.",
"Last data check: {x}. {y} problems found.": "Laatste controle: {x}. {y} problemen gevonden.",
"Last repair: {x}. Finished without problems.": "Laatste herstel: {x}. Klaar zonder problemen.",
"Last repair: {x}. {y} problems found.": "Laatste herstel: {x}. {y} problemen gevonden.",
"Data check stopped on {x}": "Controle gestopt op {x}",
"{x} of {y} apps running": "{x} van {y} apps draaien",
"Missing": "Weg",
"Broken": "Kapot"
});

// 0.5.3: app settings
Object.assign(I18N.nl, {
"App files": "App-bestanden",
"App settings": "App-instellingen",
"Config files": "Config-bestanden",
"Empty = no Open button": "Leeg = geen Openen-knop",
"Lowercase letters, numbers, - and _": "Kleine letters, cijfers, - en _",
"Most apps keep their own config files in their app folder. Open the folder to see and edit them.": "De meeste apps bewaren hun eigen config-bestanden in hun app-map. Open de map om ze te bekijken en aan te passen.",
"Only when the app itself makes a secure page.": "Alleen als de app zelf een beveiligde pagina maakt.",
"Open app folder": "App-map openen",
"Open button": "Openen-knop",
"Path (optional)": "Pad (optioneel)",
"Proxy port (http)": "Proxy-poort (http)",
"Proxy port (https)": "Proxy-poort (https)",
"The app uses https": "De app gebruikt https",
"Tip: restart the app after you change its config file.": "Tip: herstart de app nadat je het config-bestand hebt aangepast.",
"Turn on when the page says \"plain HTTP request was sent to HTTPS port\".": "Zet aan als de pagina zegt \"plain HTTP request was sent to HTTPS port\".",
"Use them in compose.yml as ${PASSWORD}.": "Gebruik ze in compose.yml als ${PASSWORD}.",
"Variables (.env file, optional)": "Variabelen (.env-bestand, optioneel)",
"Variables for the compose file, one per line, like PASSWORD=secret. Use them in compose.yml as ${PASSWORD}.": "Variabelen voor het compose-bestand, één per regel, zoals PASSWORD=geheim. Gebruik ze in compose.yml als ${PASSWORD}.",
"Where the Open button of this app goes.": "Waar de Openen-knop van deze app naartoe gaat.",
"file is too big to edit here": "bestand is te groot om hier aan te passen",
"not a port number": "geen poortnummer"
});
Object.assign(I18N.nl, {"In the first setup of AdGuard, keep the web port on 3000, else this page stops working.": "Laat bij de eerste setup van AdGuard de webpoort op 3000 staan, anders werkt deze pagina niet meer."});
Object.assign(I18N.nl, {"Send key": "Toets sturen", "file": "bestand"});

// 0.5.5: recycle bin
Object.assign(I18N.nl, {
"1 hour ago": "1 uur geleden",
"Delete for good": "Definitief verwijderen",
"Empty": "Leegmaken",
"Empty automatically": "Vanzelf leegmaken",
"Empty recycle bin": "Prullenbak leegmaken",
"Files deleted from a share land here first.": "Bestanden die je in een gedeelde map verwijdert, komen eerst hier.",
"Files deleted from your computer go to the Recycle bin page first, so you can put them back.": "Bestanden die je vanaf je computer verwijdert, gaan eerst naar de pagina Prullenbak, zodat je ze kunt terugzetten.",
"Files that are longer in the recycle bin than this are removed for good, so your disk does not fill up.": "Bestanden die langer in de prullenbak liggen, worden definitief verwijderd, zodat je schijf niet volloopt.",
"Keep deleted files for": "Verwijderde bestanden bewaren",
"No recycle bin yet": "Nog geen prullenbak",
"Put back": "Terugzetten",
"Recycle bin emptied": "Prullenbak leeggemaakt",
"They stay until you empty the bin.": "Ze blijven staan tot je de prullenbak leegmaakt.",
"Turn on the recycle bin for a share (Sharing > Edit > More options). Files deleted from your computer then land here first.": "Zet de prullenbak aan bij een gedeelde map (Delen > Bewerken > Meer opties). Bestanden die je vanaf je computer verwijdert, komen dan eerst hier.",
"choose a number of days": "kies een aantal dagen",
"deleted": "verwijderd",
"item not found": "niet gevonden",
"main folder": "hoofdmap",
"year": "jaar",
"yesterday": "gisteren",
"Recycle bin": "Prullenbak",
"They are removed for good after {x} days.": "Na {x} dagen worden ze definitief verwijderd.",
"And {x} more.": "En nog {x}.",
"{x} put back": "{x} teruggezet",
"{x} items are deleted for good. This cannot be undone.": "{x} items worden definitief verwijderd. Dit kan niet ongedaan worden.",
"Everything in the recycle bin of {x} is deleted for good. This cannot be undone.": "Alles in de prullenbak van {x} wordt definitief verwijderd. Dit kan niet ongedaan worden."
});
Object.assign(I18N.nl, {"Login name": "Inlognaam"});

// 0.5.7: two-step login
Object.assign(I18N.nl, {
"After this, your password alone is enough to log in.": "Daarna is je wachtwoord alleen genoeg om in te loggen.",
"After your password, Orbit also asks for a code from an app on your phone. Then a stolen password alone is not enough.": "Na je wachtwoord vraagt Orbit ook om een code uit een app op je telefoon. Dan is een gestolen wachtwoord alleen niet genoeg.",
"Cannot scan? Type this key in the app:": "Lukt scannen niet? Typ deze sleutel in de app:",
"Code from your app": "Code uit je app",
"I saved them": "Ik heb ze bewaard",
"Lost your phone? Each code lets you log in once. Keep them somewhere safe, for example in your password manager.": "Telefoon kwijt? Met elke code kun je één keer inloggen. Bewaar ze op een veilige plek, bijvoorbeeld in je wachtwoordmanager.",
"Open your authenticator app. Lost your phone? Use one of your recovery codes.": "Open je authenticator-app. Telefoon kwijt? Gebruik een van je herstelcodes.",
"Save these recovery codes": "Bewaar deze herstelcodes",
"Scan this code": "Scan deze code",
"Turn off": "Uitzetten",
"Turn off two-step login": "Inloggen met code uitzetten",
"Turn on two-step login": "Inloggen met code aanzetten",
"Two-step login": "Inloggen met code",
"Two-step login is off": "Inloggen met code staat uit",
"Two-step login is on.": "Inloggen met code staat aan.",
"Type the code the app shows": "Typ de code die de app laat zien",
"Use an authenticator app, like Google Authenticator, Microsoft Authenticator, Bitwarden or 2FAS.": "Gebruik een authenticator-app, zoals Google Authenticator, Microsoft Authenticator, Bitwarden of 2FAS.",
"start again": "begin opnieuw",
"wrong code": "verkeerde code",
"wrong code, check the time on your phone": "verkeerde code, controleer de tijd op je telefoon",
"{x} recovery codes left": "nog {x} herstelcodes over"
});

// 0.6.0: first steps, search, gallery, undo, schedule
Object.assign(I18N.nl, {
"A VM is started by its host, not by itself.": "Een VM wordt gestart door zijn host, niet door zichzelf.",
"A shared folder shows up on your Windows, Mac or Linux computer, like a USB stick in the network.": "Een gedeelde map verschijnt op je Windows-, Mac- of Linux-computer, als een USB-stick in het netwerk.",
"Add computer": "Computer toevoegen",
"Add people": "Mensen toevoegen",
"Add storage": "Opslag toevoegen",
"All done! Your NAS is ready.": "Alles klaar! Je NAS is klaar voor gebruik.",
"Choose your disks and how they protect each other. This is where your files live.": "Kies je schijven en hoe ze elkaar beschermen. Hier komen je bestanden.",
"Empty = stays off until you press the power button.": "Leeg = blijft uit tot je op de aan-knop drukt.",
"For example Jellyfin for films, Immich for photos or Nextcloud for your own cloud.": "Bijvoorbeeld Jellyfin voor films, Immich voor foto's of Nextcloud voor je eigen cloud.",
"Fri": "vr",
"Mon": "ma",
"Tue": "di",
"Wed": "wo",
"Thu": "do",
"Sat": "za",
"Sun": "zo",
"Gallery": "Galerij",
"Get started": "Aan de slag",
"Give this container a folder or disk from the host.": "Geef deze container een map of schijf van de host.",
"Hide": "Verbergen",
"Install an app": "Installeer een app",
"List": "Lijst",
"MAC address": "MAC-adres",
"Make a user for everyone who may open the files, for example yourself and your family.": "Maak een gebruiker voor iedereen die de bestanden mag openen, bijvoorbeeld jezelf en je familie.",
"Make storage": "Opslag maken",
"Make the login safer": "Maak het inloggen veiliger",
"No computers yet.": "Nog geen computers.",
"Nothing found": "Niets gevonden",
"On Windows: run ipconfig /all and look for Physical Address.": "Op Windows: voer ipconfig /all uit en zoek naar Fysiek adres.",
"Or pick one the NAS sees in the network:": "Of kies er een die de NAS in het netwerk ziet:",
"Pages": "Pagina's",
"Schedule": "Tijdschema",
"Search": "Zoeken",
"Search for a page, setting, app or file": "Zoek een pagina, instelling, app of bestand",
"Share a folder": "Deel een map",
"Show the first steps again": "Eerste stappen weer tonen",
"This NAS runs in a container. Turning it on and off is done by the host (for example Proxmox).": "Deze NAS draait in een container. Aan- en uitzetten doet de host (bijvoorbeeld Proxmox).",
"This computer cannot wake up by itself (no RTC wake support).": "Deze computer kan niet vanzelf aangaan (geen RTC-wake).",
"Tip: press Ctrl+K anywhere to search.": "Tip: druk overal op Ctrl+K om te zoeken.",
"Turn off at": "Uitzetten om",
"Turn on a computer in your network from here (Wake-on-LAN). It must be allowed in that computer's BIOS and network settings.": "Zet hier een computer in je netwerk aan (Wake-on-LAN). Dit moet aan staan in de BIOS en netwerkinstellingen van die computer.",
"Turn on at": "Aanzetten om",
"Turn on two-step login: a code from your phone on top of your password.": "Zet inloggen met code aan: een code van je telefoon naast je wachtwoord.",
"Turn the NAS off at night to save power, and on again in the morning.": "Zet de NAS 's nachts uit om stroom te besparen, en 's ochtends weer aan.",
"Undo last update": "Laatste update ongedaan maken",
"Undo update": "Update ongedaan maken",
"Undo update of {x}": "Update van {x} ongedaan maken",
"Update undone": "Update ongedaan gemaakt",
"Use the schedule": "Tijdschema gebruiken",
"Waits until running tasks are done.": "Wacht tot lopende taken klaar zijn.",
"Wake other computers": "Andere computers aanzetten",
"Wake signal sent": "Aan-signaal verstuurd",
"Waking up uses the clock of the motherboard. On some computers this has to be allowed in the BIOS (often called RTC wake or Resume by alarm).": "Aangaan gebruikt de klok van het moederbord. Bij sommige computers moet dit aan in de BIOS (vaak RTC wake of Resume by alarm).",
"You can find these steps again in Settings.": "Je vindt deze stappen terug bij Instellingen.",
"app folder moved, cannot put the data back": "app-map is verplaatst, gegevens kunnen niet terug",
"bad day": "ongeldige dag",
"choose a time like 23:30": "kies een tijd zoals 23:30",
"choose at least one day": "kies minstens één dag",
"could not send": "versturen lukte niet",
"done": "klaar",
"give the computer a name": "geef de computer een naam",
"not a MAC address": "geen MAC-adres",
"the snapshot is gone": "de snapshot is weg",
"there is no update to undo": "er is geen update om ongedaan te maken",
"The app goes back to its version and data from before the update of {x}. Changes made in the app since then are lost.": "De app gaat terug naar de versie en gegevens van vóór de update van {x}. Wat je sindsdien in de app hebt veranderd, is weg.",
"The app goes back to its version from before the update of {x}. Its data is not put back, that only works when apps are on a ZFS pool.": "De app gaat terug naar de versie van vóór de update van {x}. De gegevens gaan niet terug; dat kan alleen als apps op een ZFS-pool staan.",
"{x} of {y} done": "{x} van {y} klaar"
});

// 0.6.1: clean up
Object.assign(I18N.nl, {
"Clean up": "Opruimen",
"Delete ticked copies": "Aangevinkte kopieën verwijderen",
"Double files": "Dubbele bestanden",
"Find double files": "Dubbele bestanden zoeken",
"Measure again": "Opnieuw meten",
"Measure now": "Nu meten",
"Measuring...": "Bezig met meten...",
"No double files": "Geen dubbele bestanden",
"Open in Files": "Openen in Bestanden",
"Orbit looks for files that are on your NAS more than once (1 MB and bigger), so you can remove the extra copies. App data and the recycle bin are skipped.": "Orbit zoekt bestanden die meer dan één keer op je NAS staan (1 MB en groter), zodat je de extra kopieën kunt weghalen. App-gegevens en de prullenbak worden overgeslagen.",
"Orbit measures all folders and shows the biggest first. This can take a few minutes with a lot of files.": "Orbit meet alle mappen en laat de grootste eerst zien. Met veel bestanden kan dit een paar minuten duren.",
"Search again": "Opnieuw zoeken",
"Search now": "Nu zoeken",
"Searching...": "Bezig met zoeken...",
"Tick all copies, keep the oldest": "Vink alle kopieën aan, houd de oudste",

"What takes up your space?": "Wat neemt je ruimte in?",
"already busy": "al bezig",
"keep at least one copy of each file": "houd minstens één kopie van elk bestand",
"measured": "gemeten",
"oldest": "oudste",
"And smaller items: {x}": "En kleinere items: {x}",
"Orbit checked {x} files and found no copies.": "Orbit heeft {x} bestanden gecontroleerd en geen kopieën gevonden.",
"Showing the {x} biggest. Delete these first, then search again.": "De {x} grootste worden getoond. Verwijder deze eerst en zoek dan opnieuw.",
"{x} can be freed": "{x} kan vrijkomen",
"{x} copies are deleted for good. The other copy of each file stays.": "{x} kopieën worden definitief verwijderd. De andere kopie van elk bestand blijft.",
"{x} copies ticked, frees {y}": "{x} kopieën aangevinkt, maakt {y} vrij",
"{x} files have one or more copies. Tick the copies you do not need. One copy always stays.": "{x} bestanden hebben een of meer kopieën. Vink de kopieën aan die je niet nodig hebt. Eén kopie blijft altijd staan.",
"{x} freed": "{x} vrijgemaakt",
"Measure space": "Ruimte meten"
});
Object.assign(I18N.nl, {"Containers": "Containers", "Shared folders": "Gedeelde mappen", "Space used": "Ruimtegebruik"});
Object.assign(I18N.nl, {"Choose a folder...": "Kies een map...", "Downloading the app, this can take a few minutes.": "De app wordt gedownload, dit kan een paar minuten duren.", "Installing...": "Bezig met installeren...", "Select the text and copy it yourself": "Selecteer de tekst en kopieer hem zelf", "Where": "Waar"});
Object.assign(I18N.nl, {"Single disks": "Losse schijven", "{x} file has one or more copies. Tick the copies you do not need. One copy always stays.": "{x} bestand heeft een of meer kopieën. Vink de kopieën aan die je niet nodig hebt. Eén kopie blijft altijd staan."});
Object.assign(I18N.nl, {"Keys": "Toetsen", "Function keys": "Functietoetsen", "Send Ctrl+Alt+Del": "Ctrl+Alt+Del sturen", "Exit full screen": "Volledig scherm sluiten", "The VM is off": "De VM staat uit", "Start the VM to see its screen.": "Start de VM om het scherm te zien.", "No connection to the screen": "Geen verbinding met het scherm", "The VM is running, but the screen did not answer. Try again.": "De VM draait, maar het scherm gaf geen antwoord. Probeer het opnieuw.", "Sure? Click again": "Zeker? Klik nog eens"});
Object.assign(I18N.nl, {"Add a person": "Persoon toevoegen", "Add a person for everyone who should open the folders with their own name and password.": "Voeg iedereen toe die de mappen met een eigen naam en wachtwoord moet kunnen openen.", "Admin": "Beheerder", "All shared folders, with the password of this page": "Alle gedeelde mappen, met het wachtwoord van deze pagina", "Cannot open shared folders yet": "Kan nog geen gedeelde mappen openen", "Connect": "Verbinden", "Connect to {name}": "Verbinden met {name}", "Edit shared folder": "Gedeelde map bewerken", "Edit {name}": "{name} bewerken", "Everyone can read and change": "Iedereen kan lezen en wijzigen", "Everyone in the network may look and change, no password": "Iedereen in het netwerk mag kijken en wijzigen, zonder wachtwoord", "Everyone in the network may look, chosen people may change": "Iedereen in het netwerk mag kijken, gekozen personen mogen wijzigen", "Fix rights": "Rechten herstellen", "Folder is shared": "Map is gedeeld", "For Linux servers and media players. No password: every computer in the allowed network can open it.": "Voor Linux-servers en mediaspelers. Zonder wachtwoord: elke computer in het toegestane netwerk kan erbij.", "For servers and media players. NFS asks no password.": "Voor servers en mediaspelers. NFS vraagt geen wachtwoord.", "In Finder: Go, Connect to Server.": "In Finder: Ga, Verbind met server.", "Linux computers in the network (NFS)": "Linux-computers in het netwerk (NFS)", "Log in with the name and password of a person in Orbit, or of the admin.": "Log in met de naam en het wachtwoord van een persoon in Orbit, of van de beheerder.", "More": "Meer", "More options": "Meer opties", "New shared folder": "Nieuwe gedeelde map", "No shared folders yet": "Nog geen gedeelde mappen", "Only people I choose": "Alleen personen die ik kies", "Only the admin": "Alleen de beheerder", "Open File Explorer, paste this in the address bar and press Enter.": "Open Verkenner, plak dit in de adresbalk en druk op Enter.", "Open Files": "Bestanden openen", "Orbit makes sure that the people you chose can really read and change everything in {name}. Files stay as they are. App data and private files are left alone.": "Orbit zorgt dat de personen die je koos echt alles in {name} kunnen lezen en wijzigen. Bestanden blijven zoals ze zijn. App-gegevens en privébestanden blijven met rust.", "Paste this in the address bar of your file manager.": "Plak dit in de adresbalk van je bestandsbeheer.", "People": "Personen", "Send a file to someone without an account. Make a link in Files, in the menu of a file or folder.": "Stuur iemand een bestand, zonder account. Maak een link in Bestanden, in het menu van een bestand of map.", "Share folder": "Map delen", "Shared folders for the admin": "Gedeelde mappen voor de beheerder", "Stop sharing": "Niet meer delen", "Turn off shared folders for the admin": "Gedeelde mappen voor de beheerder uitzetten", "Who may open it": "Wie mag erbij", "Windows can use only one name at a time for a NAS. To use another name, first disconnect the old one: open Command Prompt and run": "Windows kan maar één naam tegelijk gebruiken voor een NAS. Wil je een andere naam gebruiken, verbreek dan eerst de oude: open Opdrachtprompt en voer dit uit:", "You can then open all shared folders on your computer with your admin name and password. Two-step login codes are not asked there.": "Je kunt dan alle gedeelde mappen op je computer openen met je beheerdersnaam en wachtwoord. Daar wordt niet om een code in twee stappen gevraagd.", "Your password": "Je wachtwoord", "change:": "wijzigen:", "no shared folders": "geen gedeelde mappen", "share not found": "gedeelde map niet gevonden", "this is the name of the admin account": "dit is de naam van het beheerdersaccount", "this name belongs to the system and cannot be used for network drives": "deze naam is van het systeem en kan niet voor netwerkschijven gebruikt worden", "Read": "Lezen", "works everywhere": "werkt overal", "only in your own network": "alleen in je eigen netwerk", "Set rights {x}": "Rechten zetten: {x}", "Set rights of shared folders": "Rechten van gedeelde mappen zetten", "shared folder": "gedeelde map", "people": "personen", "rights": "rechten"});
Object.assign(I18N.nl, {"Linux login": "Linux-login", "Change Linux password": "Linux-wachtwoord wijzigen", "No login on the screen of the NAS": "Geen login op het scherm van de NAS", "After a restart the screen and keyboard on the NAS (or the console in Proxmox) work right away. Everyone who can reach them can then do everything.": "Na een herstart werken het scherm en toetsenbord van de NAS (of de console in Proxmox) meteen. Iedereen die daarbij kan, kan dan alles doen.", "Account": "Account", "not for SSH": "niet voor SSH", "Your admin password": "Je beheerderswachtwoord", "To be sure it is you.": "Om zeker te weten dat jij het bent.", "this password cannot be used": "dit wachtwoord kan niet gebruikt worden", "terminal": "terminal", "screen": "scherm"});
Object.assign(I18N.nl, {"One password for everything: this page, network drives and Linux (SSH). They always stay the same.": "Eén wachtwoord voor alles: deze pagina, netwerkschijven en Linux (SSH). Ze blijven altijd gelijk.", "Linux accounts:": "Linux-accounts:", "For this page and for network drives.": "Voor deze pagina en voor netwerkschijven.", "Change the default password": "Wijzig het standaardwachtwoord", "Linux (SSH) still has the password that everyone can find. Choose your own now.": "Linux (SSH) heeft nog het wachtwoord dat iedereen kan vinden. Kies nu je eigen wachtwoord.", "Same password as this page": "Zelfde wachtwoord als deze pagina", "The Linux accounts {x} always get the password of {y}.": "De Linux-accounts {x} krijgen altijd het wachtwoord van {y}.", "The password of {x} changes to your admin password now.": "Het wachtwoord van {x} wordt nu je beheerderswachtwoord.", "Choose your password": "Kies je wachtwoord", "this password is the same as the admin password, change that one": "dit wachtwoord is hetzelfde als het beheerderswachtwoord, wijzig dat"});
Object.assign(I18N.nl, {"a file has changed since the search, search again": "een bestand is veranderd sinds het zoeken, zoek opnieuw", "picture is too big": "de afbeelding is te groot"});
Object.assign(I18N.nl, {"the pool or disk of this folder is not connected": "De pool of schijf van deze map is niet verbonden", "The folder of share {x} is missing": "De map van {x} is weg", "Not connected": "Niet verbonden"});
Object.assign(I18N.nl, {"open a pool or disk first": "Open eerst een pool of schijf", "This pool has stopped because too many disks are gone.": "Deze pool is gestopt omdat er te veel schijven weg zijn.", "Connect the disks again and restart the NAS.": "Sluit de schijven weer aan en start de NAS opnieuw op.", "Some files on this pool are damaged.": "Sommige bestanden op deze pool zijn kapot.", "Put the damaged files back from a copy, then check the data again.": "Zet de kapotte bestanden terug vanaf een kopie en controleer de data daarna opnieuw.", "A disk is being filled with data. You can keep using the pool.": "Een schijf wordt met data gevuld. Je kunt de pool gewoon blijven gebruiken.", "You took a disk offline. Your files are still there.": "Je hebt een schijf offline gehaald. Je bestanden zijn er nog.", "Press the dots next to the disk and choose Bring online.": "Druk op de puntjes naast de schijf en kies Online zetten.", "A disk is missing or broken. Your files are still there.": "Een schijf is weg of kapot. Je bestanden zijn er nog.", "A disk is missing or broken.": "Een schijf is weg of kapot.", "Connect the disk again, or press the dots next to it and choose Replace disk.": "Sluit de schijf weer aan, of druk op de puntjes ernaast en kies Schijf vervangen.", "A disk made mistakes. ZFS repaired them where possible.": "Een schijf maakte fouten. ZFS heeft ze waar mogelijk hersteld.", "Check the cable. Does it happen again? Then replace the disk.": "Controleer de kabel. Gebeurt het weer? Vervang dan de schijf.", "New ZFS features are available for this pool. You do not have to do anything.": "Er zijn nieuwe ZFS-functies voor deze pool. Je hoeft niets te doen."});
Object.assign(I18N.nl, {"use the same protection as the rest of the pool": "Gebruik dezelfde bescherming als de rest van de pool", "the pool cannot do without this disk": "De pool kan niet zonder deze schijf", "this disk is too small": "Deze schijf is te klein", "this disk is not in the pool anymore": "Deze schijf zit niet meer in de pool", "no data check is running": "Er loopt geen controle", "a data check is already running": "Er loopt al een controle", "a disk is being filled with data, wait until that is ready": "Een schijf wordt met data gevuld, wacht tot dat klaar is", "this is less than what is already stored in it": "Dit is minder dan wat er al in staat", "there is not enough free space for this": "Hier is niet genoeg vrije ruimte voor", "something else was made from this snapshot, delete that first": "Er is iets anders van deze snapshot gemaakt, verwijder dat eerst", "this is still in use, stop the apps and programs that use it first": "Dit is nog in gebruik, stop eerst de apps en programma’s die het gebruiken", "these disks do not support TRIM": "Deze schijven ondersteunen geen TRIM", "this pool has stopped because too many disks are gone": "Deze pool is gestopt omdat er te veel schijven weg zijn"});
Object.assign(I18N.nl, {"this disk is read-only": "Deze schijf is alleen-lezen", "this name is too long": "Deze naam is te lang", "this file or folder does not exist anymore": "Dit bestand of deze map bestaat niet meer", "the disk could not be read or written": "De schijf kon niet gelezen of geschreven worden", "this file or folder may not be changed": "Dit bestand of deze map mag niet veranderd worden", "a file with this name is in the way": "Er staat een bestand met deze naam in de weg", "a folder with this name is in the way": "Er staat een map met deze naam in de weg"});
Object.assign(I18N.nl, {"Replace": "Vervangen", "Replace files": "Bestanden vervangen", "These names already exist here. Files with the same name are replaced.": "Deze namen bestaan hier al. Bestanden met dezelfde naam worden vervangen.", "This is not a text file": "Dit is geen tekstbestand", "the apps are in this folder": "De apps staan in deze map", "this is a dataset or disk, change it on the Storage page": "Dit is een dataset of schijf, pas dat aan op de pagina Opslag"});
Object.assign(I18N.nl, {"the path of a shared folder may not contain % or a backslash": "De map van een share mag geen % of \\ in de naam hebben"});
Object.assign(I18N.nl, {"this app is busy with another task, wait until that is done": "Deze app is nog met iets anders bezig, wacht tot dat klaar is", "the folder name may not contain :": "De mapnaam mag geen : hebben"});
Object.assign(I18N.nl, {"Not installed completely": "Niet helemaal geïnstalleerd"});
Object.assign(I18N.nl, {"the VM is off": "De VM staat uit", "the VM is already on": "De VM staat al aan", "there is not enough free memory for this VM": "Er is niet genoeg vrij geheugen voor deze VM", "this snapshot does not exist anymore": "Deze snapshot bestaat niet meer", "the NAS does not have that much memory": "Zoveel geheugen heeft de NAS niet"});
Object.assign(I18N.nl, {"this port cannot be used, choose another": "Deze poort kan niet, kies een andere", "this port is already in use, choose another": "Deze poort is al in gebruik, kies een andere"});
Object.assign(I18N.nl, {"the gateway must be in the same network as the address": "De gateway moet in hetzelfde netwerk zitten als het adres", "choose two different times": "Kies twee verschillende tijden"});
Object.assign(I18N.nl, {"Trying again...": "Opnieuw proberen..."});
Object.assign(I18N.nl, {"VM {x} still uses this, remove it first": "VM {x} gebruikt dit nog, verwijder die eerst"});
Object.assign(I18N.nl, {"Files in a shared folder with a recycle bin go to the recycle bin first. Other files are deleted for good.": "Bestanden in een gedeelde map met prullenbak gaan eerst naar de prullenbak. Andere bestanden zijn dan echt weg.", "Moved to the recycle bin": "Naar de prullenbak verplaatst"});
Object.assign(I18N.nl, {"Delete datasets": "Datasets verwijderen", "These folders are datasets. They do not go to the recycle bin: they and their snapshots are deleted for good.": "Deze mappen zijn datasets. Die gaan niet naar de prullenbak: ze worden met hun snapshots definitief verwijderd.", "these are datasets, they are deleted for good": "Dit zijn datasets, ze worden definitief verwijderd"});
Object.assign(I18N.nl, {"Also delete its disks and folder": "Ook de schijven en de map verwijderen", "Everything inside the VM is lost. ISO files stay.": "Alles in de VM is dan weg. ISO-bestanden blijven staan."});
Object.assign(I18N.nl, {"12 to 16 characters, Windows asks this.": "12 tot 16 tekens, Windows vraagt dat.", "A disk for one computer": "Een schijf voor één computer", "At Target, type this address and press Quick Connect:": "Typ bij Doel dit adres en druk op Snel verbinden:", "Can only get bigger.": "Kan alleen groter worden.", "Choose this disk and press Connect:": "Kies deze schijf en druk op Verbinden:", "Choose this disk, press Connect, then Advanced. Turn on CHAP log on and type the user name and password of the disk.": "Kies deze schijf, druk op Verbinden en dan op Geavanceerd. Zet CHAP-aanmelding aan en typ de gebruikersnaam en het wachtwoord van de schijf.", "Delete disk": "Schijf verwijderen", "Disk made": "Schijf gemaakt", "Disks over the network (iSCSI)": "Schijven via het netwerk (iSCSI)", "Everything on this disk is deleted for good. This cannot be undone.": "Alles op deze schijf wordt definitief verwijderd. Dit kan niet ongedaan worden.", "In use by": "In gebruik door", "Lowercase letters, numbers and -": "Kleine letters, cijfers en -", "Make a pool first": "Maak eerst een pool", "Make disk": "Schijf maken", "New disk": "Nieuwe schijf", "New disk over the network": "Nieuwe schijf via het netwerk", "Off: the whole size is kept free on the pool right away, so it can never be full.": "Uit: de hele grootte wordt meteen vrijgehouden op de pool, zodat hij nooit vol raakt.", "Only computers with this password can connect.": "Alleen computers met dit wachtwoord kunnen verbinden.", "Pool": "Pool", "Press Start, type iSCSI and open iSCSI Initiator. Answer Yes if Windows asks to start the service.": "Druk op Start, typ iSCSI en open iSCSI-initiator. Kies Ja als Windows vraagt of de service mag starten.", "Size (GB)": "Grootte (GB)", "The first time only: open Disk Management, Windows asks to set up the new disk. Then make a volume on it, it gets a drive letter.": "Alleen de eerste keer: open Schijfbeheer, Windows vraagt de nieuwe schijf in te stellen. Maak er dan een volume op, die krijgt een stationsletter.", "Turn on iSCSI": "iSCSI aanzetten", "Use a disk on one computer at a time. Two computers at once damage the files on it.": "Gebruik een schijf op één computer tegelijk. Twee computers tegelijk maken de bestanden erop kapot.", "Use space only when needed": "Alleen ruimte gebruiken als het nodig is", "User name": "Gebruikersnaam", "Windows sees it as its own disk, for example for games or programs that do not work on a shared folder.": "Windows ziet hem als een eigen schijf, bijvoorbeeld voor games of programma's die niet werken op een gedeelde map.", "a computer still uses this disk, disconnect it there first": "Een computer gebruikt deze schijf nog, verbreek daar eerst de verbinding", "a disk can only get bigger, the computer would lose data": "Een schijf kan alleen groter worden, anders raakt de computer data kwijt", "choose a size of at least 1 GB": "Kies een grootte van minstens 1 GB", "iSCSI disk {x} is on this pool, remove it first": "iSCSI-schijf {x} staat op deze pool, verwijder die eerst", "iSCSI does not work in a container": "iSCSI werkt niet in een container", "iSCSI is on": "iSCSI staat aan", "name: lowercase letters, numbers and - (max 31)": "Naam: kleine letters, cijfers en - (max 31)", "not shared, is the pool connected?": "niet gedeeld, is de pool verbonden?", "the password must have 12 to 16 characters, without spaces or quotes": "Het wachtwoord moet 12 tot 16 tekens hebben, zonder spaties of aanhalingstekens", "turn on iSCSI first": "Zet eerst iSCSI aan", "unknown disk": "Onbekende schijf", "used": "gebruikt", "user name: letters, numbers, . _ -": "Gebruikersnaam: letters, cijfers, . _ -"});
Object.assign(I18N.nl, {"Settings backup": "Instellingen bewaren", "Every night Orbit keeps a copy of all settings on your pool: shares, people, apps, VMs and more. After a new install Orbit finds it and puts everything back. Your files are not in it, they stay on the pool.": "Elke nacht bewaart Orbit een kopie van alle instellingen op je pool: shares, mensen, apps, VM's en meer. Na een nieuwe installatie vindt Orbit die en zet alles terug. Je bestanden zitten er niet in, die blijven op de pool.", "Last copy": "Laatste kopie", "No copy yet, the first one is made in a few minutes": "Nog geen kopie, de eerste wordt over een paar minuten gemaakt", "Download a copy": "Kopie downloaden", "Put settings back": "Instellingen terugzetten", "The file holds the passwords of your people, so it is locked. Choose a password, you need it to put the settings back.": "In het bestand staan de wachtwoorden van je mensen, daarom wordt het op slot gezet. Kies een wachtwoord, dat heb je nodig om de instellingen terug te zetten.", "Download": "Downloaden", "Downloaded": "Gedownload", "Copies on your disks": "Kopieën op je schijven", "A downloaded file": "Een gedownload bestand", "No copies were found on the disks. Choose a downloaded file.": "Er zijn geen kopieën gevonden op de schijven. Kies een gedownload bestand.", "Settings file": "Instellingenbestand", "Password of the file": "Wachtwoord van het bestand", "Shares, people, apps, VMs and the admin account become as they were in the copy. Afterwards you log in with the name and password of that time.": "Shares, mensen, apps, VM's en het beheerdersaccount worden zoals in de kopie. Daarna log je in met de naam en het wachtwoord van toen.", "Put back": "Terugzetten", "Choose a settings file": "Kies een instellingenbestand", "Settings are back": "Instellingen staan terug", "Log in again": "Log opnieuw in", "I had Orbit before: put my settings back": "Ik had al Orbit: zet mijn instellingen terug", "Putting your settings back": "Je instellingen worden teruggezet", "This takes a minute. Then you log in with the name and password of before.": "Dit duurt een minuut. Daarna log je in met de naam en het wachtwoord van vroeger.", "this is not a settings file of Orbit": "Dit is geen instellingenbestand van Orbit", "this file is from a newer Orbit, update first": "Dit bestand komt van een nieuwere Orbit, update eerst", "wrong password, or the file is damaged": "Verkeerd wachtwoord, of het bestand is beschadigd", "choose a settings file": "Kies een instellingenbestand", "this copy was not found": "Deze kopie is niet gevonden", "the settings are being put back already": "De instellingen worden al teruggezet", "Restore settings": "Instellingen terugzetten"});
Object.assign(I18N.nl, {"password must be at least 8 characters": "Het wachtwoord moet minstens 8 tekens hebben"});
Object.assign(I18N.nl, {"A UPS is a battery between the wall and your NAS. With its USB cable in the NAS, Orbit turns the NAS off safely before the battery is empty.": "Een UPS is een accu tussen het stopcontact en je NAS. Met de usb-kabel in de NAS zet Orbit de NAS veilig uit voordat de accu leeg is.", "A message from your own bot.": "Een bericht van je eigen bot.", "A new or empty folder.": "Een nieuwe of lege map.", "A shared folder (SMB), for example on a Synology or a Windows computer.": "Een gedeelde map (SMB), bijvoorbeeld op een Synology of een Windows-computer.", "A short cut then does nothing, a long one turns the NAS off safely.": "Een korte stroomstoring doet dan niets, bij een lange gaat de NAS veilig uit.", "A short health test on the first night of the month. The disks stay usable.": "Een korte gezondheidstest in de eerste nacht van de maand. De schijven blijven bruikbaar.", "Account deleted": "Account verwijderd", "Account saved": "Account opgeslagen", "Accounts": "Accounts", "Activity": "Activiteit", "Add a folder": "Map toevoegen", "Add a place": "Plek toevoegen", "Add account": "Account toevoegen", "After {x} minutes without power": "Na {x} minuten zonder stroom", "Also when you are not at home? Turn on Tailscale on the Network page.": "Ook als je niet thuis bent? Zet Tailscale aan op de pagina Netwerk.", "Amazon, Wasabi, Hetzner, Cloudflare, MinIO and others.": "Amazon, Wasabi, Hetzner, Cloudflare, MinIO en andere.", "Another NAS or computer": "Andere NAS of computer", "Another name than the people of the shared folders.": "Een andere naam dan de personen van de gedeelde mappen.", "Another pool or a USB disk.": "Een andere pool of een usb-schijf.", "Any computer with SSH, also a rented storage box.": "Elke computer met SSH, ook een gehuurde opslagruimte.", "App": "App", "App changed": "App gewijzigd", "App settings changed": "App-instellingen gewijzigd", "Ask the password after a restart": "Vraag het wachtwoord na een herstart", "Automatic snapshots changed": "Automatische snapshots gewijzigd", "Back up now": "Nu backup maken", "Back up now?": "Nu backup maken?", "Backblaze B2": "Backblaze B2", "Backup place deleted": "Backup-plek verwijderd", "Backup place saved": "Backup-plek opgeslagen", "Backup saved": "Backup opgeslagen", "Backup started": "Backup gestart", "Backup {x}": "Backup {x}", "Battery": "Accu", "Bucket": "Bucket", "Busy": "Bezig", "Chat number": "Chatnummer", "Cheap cloud storage made for backups.": "Goedkope cloudopslag, gemaakt voor backups.", "Choose Integrations, Webhooks, New webhook.": "Kies Integraties, Webhooks, Nieuwe webhook.", "Choose which folders to copy, and how often.": "Kies welke mappen je wilt kopiëren, en hoe vaak.", "Code": "Code", "Comparing files...": "Bestanden vergelijken...", "Copy the code from the terminal, everything between { and }, and paste it here.": "Kopieer de code uit de terminal, alles tussen { en }, en plak die hier.", "Dataset changed": "Dataset gewijzigd", "Delete account": "Account verwijderen", "Delete backup": "Backup verwijderen", "Delete place": "Plek verwijderen", "Deleted something by accident, or ransomware changed your files? The old version is still at the other side for this long.": "Per ongeluk iets verwijderd, of heeft ransomware je bestanden veranderd? De oude versie staat nog zo lang aan de andere kant.", "Disk formatted": "Schijf geformatteerd", "Disk in or on this NAS": "Schijf in of aan deze NAS", "Disk of a pool changed": "Schijf van een pool gewijzigd", "Disk settings changed": "Schijfinstellingen gewijzigd", "Disks added to a pool": "Schijven aan een pool toegevoegd", "Do not keep them": "Niet bewaren", "Download rclone on your computer from": "Download rclone op je computer via", "Empty = 22": "Leeg = 22", "Empty = Amazon": "Leeg = Amazon", "Empty = the usual one": "Leeg = de gewone poort", "Encrypt the copies with a password": "Kopieën versleutelen met een wachtwoord", "Encrypt with a password": "Versleutelen met een wachtwoord", "Encrypted": "Versleuteld", "Every Sunday": "Elke zondag", "Everything": "Alles", "Failed": "Mislukt", "File changed": "Bestand gewijzigd", "File renamed": "Bestand hernoemd", "Files deleted": "Bestanden verwijderd", "Files moved or copied": "Bestanden verplaatst of gekopieerd", "Files put back": "Bestanden teruggezet", "Files uploaded": "Bestanden geüpload", "First add a place for the copies: a USB disk, another NAS or the cloud.": "Voeg eerst een plek toe voor de kopieën: een usb-schijf, een andere NAS of de cloud.", "Folder there": "Map daar", "Folders to copy": "Mappen om te kopiëren", "For Gmail and Outlook: an app password.": "Voor Gmail en Outlook: een app-wachtwoord.", "For Gmail: smtp.gmail.com": "Voor Gmail: smtp.gmail.com", "For Home Assistant and other systems.": "Voor Home Assistant en andere systemen.", "Found": "Gevonden", "From": "Van", "Google Drive": "Google Drive", "Handy, and safe when a disk is stolen or sold. Off = safest: after every restart you type the password here first.": "Handig, en veilig als een schijf wordt gestolen of verkocht. Uit = het veiligst: na elke herstart vul je hier eerst het wachtwoord in.", "Health test started": "Gezondheidstest gestart", "History": "Geschiedenis", "How do you want to get messages?": "Hoe wil je berichten krijgen?", "In Discord: open the settings of a channel of your server.": "In Discord: open de instellingen van een kanaal van je server.", "In Nextcloud: Files, Settings at the bottom left, copy the WebDAV address.": "In Nextcloud: Bestanden, Instellingen linksonder, kopieer het WebDAV-adres.", "In Telegram: open @BotFather, send /newbot and follow the steps. You get a token.": "In Telegram: open @BotFather, stuur /newbot en volg de stappen. Je krijgt een token.", "In a channel of your own server.": "In een kanaal van je eigen server.", "Install Tailscale": "Tailscale installeren", "Install Tailscale on your phone or laptop with the same account. Then open": "Installeer Tailscale op je telefoon of laptop met hetzelfde account. Open daarna", "Is made when it does not exist. Empty = the main folder.": "Wordt gemaakt als die niet bestaat. Leeg = de hoofdmap.", "It works, the place is saved": "Het werkt, de plek is opgeslagen", "Keep deleted and changed files": "Verwijderde en gewijzigde bestanden bewaren", "Last try": "Laatste poging", "Linux password changed": "Linux-wachtwoord gewijzigd", "Linux server": "Linux-server", "Linux settings changed": "Linux-instellingen gewijzigd", "Lock now": "Nu op slot doen", "Lock {x}": "{x} op slot doen", "Locked": "Op slot", "Log in again before": "Opnieuw inloggen voor", "Log in on the page that opens.": "Log in op de pagina die opent.", "Logged in": "Ingelogd", "Lost their phone? A new password also turns off two-step login.": "Telefoon kwijt? Een nieuw wachtwoord zet ook inloggen met code uit.", "Made at Application Keys on the site.": "Maak je op de site bij Application Keys.", "Mail": "Mail", "Mail server (SMTP)": "Mailserver (SMTP)", "Make a private bucket on the site of Backblaze first.": "Maak eerst een privé-bucket op de site van Backblaze.", "Make it on the site of your provider first.": "Maak die eerst op de site van je aanbieder.", "May do everything": "Mag alles", "May only look": "Mag alleen kijken", "Messages": "Berichten", "Messages changed": "Berichten gewijzigd", "Microsoft cannot be reached": "Microsoft is niet bereikbaar", "Monthly health test of the disks": "Maandelijkse gezondheidstest van de schijven", "More addresses: separate with a comma.": "Meer adressen: scheiden met een komma.", "Most space for this person": "Maximale ruimte voor deze persoon", "Name of the UPS there": "Naam van de UPS daar", "Name or IP address of the other NAS or computer.": "Naam of IP-adres van de andere NAS of computer.", "Network changed": "Netwerk gewijzigd", "New Orbit version": "Nieuwe versie van Orbit", "New backup": "Nieuwe backup", "Nextcloud / WebDAV": "Nextcloud / WebDAV", "No backups yet": "Nog geen backups", "No known UPS was seen on USB yet. Connect the USB cable, or choose the type yourself.": "Nog geen bekende UPS op usb gezien. Sluit de usb-kabel aan, of kies zelf het type.", "No new bad spots since {x}": "Geen nieuwe slechte plekken sinds {x}", "No power, on battery": "Geen stroom, draait op de accu", "Nobody can read the files or their names without it, also not the cloud company. Only for a new place.": "Zonder het wachtwoord kan niemand de bestanden of hun namen lezen, ook het cloudbedrijf niet. Kan alleen bij een nieuwe plek.", "Nobody can read the files without it, for example when the NAS or a disk is stolen. This cannot be turned on later.": "Zonder het wachtwoord kan niemand de bestanden lezen, bijvoorbeeld als de NAS of een schijf wordt gestolen. Dit kan later niet meer aan.", "Nothing yet": "Nog niets", "Off after {x} minutes, or sooner when the battery is low": "Uit na {x} minuten, of eerder als de accu bijna leeg is", "Off when the battery is almost empty": "Uit als de accu bijna leeg is", "On another NAS": "Aan een andere NAS", "On another pool or disk than the files you copy.": "Op een andere pool of schijf dan de bestanden die je kopieert.", "On your phone": "Op je telefoon", "OneDrive does not accept this code. Make a new one, it is valid for one hour": "OneDrive accepteert deze code niet. Maak een nieuwe, hij is een uur geldig", "Only by hand": "Alleen met de hand", "Only its name, for example backup.": "Alleen de naam, bijvoorbeeld backup.", "Only when your provider asks for it.": "Alleen als je aanbieder erom vraagt.", "Open @userinfobot to see your own chat number.": "Open @userinfobot om je eigen chatnummer te zien.", "Open a terminal in that folder and run:": "Open een terminal in die map en voer uit:", "Open by itself after a restart": "Vanzelf openen na een herstart", "Open the page": "Pagina openen", "Open {name}": "{name} openen", "Open {x}": "{x} openen", "Orbit forgets how to reach {name}. The files on it stay.": "Orbit vergeet hoe {name} te bereiken is. De bestanden die erop staan blijven.", "Orbit sends a POST with JSON: title, message, level and time.": "Orbit stuurt een POST met JSON: title, message, level en time.", "Orbit tells you when something needs attention, for example a broken disk, a failed backup or a full pool. And again when it is solved.": "Orbit laat het je weten als iets aandacht nodig heeft, bijvoorbeeld een kapotte schijf, een mislukte backup of een volle pool. En nog een keer als het is opgelost.", "Orbit then has its own icon and opens like an app.": "Orbit heeft dan een eigen icoon en opent als een app.", "Orbit updated": "Orbit bijgewerkt", "Orbit writes down the temperature and health every hour. The graph appears here after a few hours.": "Orbit schrijft elk uur de temperatuur en gezondheid op. Na een paar uur staat hier de grafiek.", "Password for the copies": "Wachtwoord voor de kopieën", "Password of storage changed": "Wachtwoord van opslag gewijzigd", "Person deleted": "Persoon verwijderd", "Person saved": "Persoon opgeslagen", "Place": "Plek", "Places for the copies": "Plekken voor de kopieën", "Port": "Poort", "Power is on": "Stroom is aan", "Press Copy webhook URL and paste it here.": "Druk op Webhook-URL kopiëren en plak die hier.", "Put back {x}": "{x} terugzetten", "Put files back": "Bestanden terugzetten", "Reach the NAS from everywhere": "De NAS overal bereiken", "Recycle bin settings changed": "Instellingen prullenbak gewijzigd", "Region": "Regio", "Restart or shut down": "Herstarten of uitzetten", "Rights fixed": "Rechten hersteld", "Run on schedule": "Volgens het schema draaien", "S3 storage": "S3-opslag", "Scan this code with the camera of your phone, at home on your wifi.": "Scan deze code met de camera van je telefoon, thuis op je wifi.", "Scan this code, or open the page on this computer. Log in or make a free account and allow the NAS.": "Scan deze code, of open de pagina op deze computer. Log in of maak een gratis account en sta de NAS toe.", "Schedule changed": "Tijdschema gewijzigd", "Send a message about": "Stuur een bericht over", "Send a test": "Test sturen", "Send any message to your new bot.": "Stuur een willekeurig bericht naar je nieuwe bot.", "Send messages here": "Berichten hierheen sturen", "Server (endpoint)": "Server (endpoint)", "Service": "Dienst", "Set up a UPS": "UPS instellen", "Set up the UPS": "UPS instellen", "Settings changed": "Instellingen gewijzigd", "Settings downloaded": "Instellingen gedownload", "Settings put back": "Instellingen teruggezet", "Share link made": "Deellink gemaakt", "Share link removed": "Deellink verwijderd", "Share links on the internet": "Deellinks op internet", "Share, then Add to Home Screen.": "Deel, dan Zet op beginscherm.", "Shared folder": "Gedeelde map", "Shared folder removed": "Gedeelde map verwijderd", "Shared folder saved": "Gedeelde map opgeslagen", "Shared folders and apps on {name} stop until you open it again.": "Gedeelde mappen en apps op {name} stoppen tot je het weer opent.", "Sharing settings changed": "Instellingen voor delen gewijzigd", "Show more": "Meer tonen", "Snapshots and mirrors do not help when the NAS is stolen or burns down. Keep a copy of your important folders somewhere else.": "Snapshots en spiegels helpen niet als de NAS wordt gestolen of afbrandt. Bewaar een kopie van je belangrijke mappen ergens anders.", "So your internet stays usable during the backup.": "Zo blijft je internet bruikbaar tijdens de backup.", "Solved": "Opgelost", "Speed limit (MB per second)": "Snelheidslimiet (MB per seconde)", "Storage locked": "Opslag op slot gedaan", "Storage opened": "Opslag geopend", "System updates installed": "Systeemupdates geïnstalleerd", "Tailscale": "Tailscale", "Tailscale gives no login page. Does the NAS have internet?": "Tailscale geeft geen inlogpagina. Heeft de NAS internet?", "Tailscale is installed": "Tailscale is geïnstalleerd", "Tailscale is not installed": "Tailscale is niet geïnstalleerd", "Tailscale makes a private network between your NAS, phone and laptop. It is free for home use and you do not have to change your router. Nobody else can reach it.": "Tailscale maakt een privénetwerk tussen je NAS, telefoon en laptop. Het is gratis voor thuis en je hoeft niets aan je router te veranderen. Niemand anders kan erbij.", "Test all disks every month": "Alle schijven elke maand testen", "Test and save": "Testen en opslaan", "Test sent, look at your phone or mail": "Test verstuurd, kijk op je telefoon of in je mail", "The NAS has no network connection.": "De NAS heeft geen netwerkverbinding.", "The NAS is removed from your Tailscale network.": "De NAS wordt uit je Tailscale-netwerk gehaald.", "The UPS does not answer. Check the cable, or choose another driver.": "De UPS antwoordt niet. Controleer de kabel, of kies een andere driver.", "The UPS is connected to another NAS or computer that shares it (NUT, also on Synology).": "De UPS zit aan een andere NAS of computer die hem deelt (NUT, ook op Synology).", "The access of this account has ended. Make a new code and fill it in again.": "De toegang van dit account is verlopen. Maak een nieuwe code en vul die opnieuw in.", "The files are back": "De bestanden zijn terug", "The files are copied from the backup to a new folder. Nothing you have now is overwritten.": "De bestanden worden uit de backup naar een nieuwe map gekopieerd. Wat je nu hebt wordt niet overschreven.", "The first copy can take long, everything has to go over. You can keep using the NAS.": "De eerste kopie kan lang duren, alles moet over. Je kunt de NAS gewoon blijven gebruiken.", "The key is wrong.": "De sleutel klopt niet.", "The other side does not answer. Is it on, and is the address right?": "De andere kant antwoordt niet. Staat die aan, en klopt het adres?", "The other side is full.": "De andere kant is vol.", "The other side refuses the connection. Is it on, and is the address right?": "De andere kant weigert de verbinding. Staat die aan, en klopt het adres?", "The storage is open": "De opslag is open", "The test did not arrive": "De test kwam niet aan", "The three dots, then Add to Home screen.": "De drie puntjes, dan Toevoegen aan startscherm.", "The user name or password is wrong.": "De gebruikersnaam of het wachtwoord klopt niet.", "These clouds only let you log in on a computer with a browser. You do this once:": "Bij deze clouds kun je alleen inloggen op een computer met een browser. Dit doe je één keer:", "This account": "Dit account", "This address does not exist. Check the spelling.": "Dit adres bestaat niet. Controleer de spelling.", "This backup no longer runs. The copies that were made stay where they are.": "Deze backup draait niet meer. De kopieën die gemaakt zijn blijven staan.", "This bucket does not exist.": "Deze bucket bestaat niet.", "This shared folder does not exist on the other side.": "Deze gedeelde map bestaat niet aan de andere kant.", "This user may not write there.": "Deze gebruiker mag daar niet schrijven.", "Through your own mail account.": "Via je eigen mailaccount.", "To": "Aan", "To this folder": "Naar deze map", "Token": "Token", "Turn on messages": "Berichten aanzetten", "Turn the NAS off": "De NAS uitzetten", "Two-step login turned off": "Inloggen met code uitgezet", "Two-step login turned on": "Inloggen met code aangezet", "Type (driver)": "Type (driver)", "UPS": "UPS", "UPS changed": "UPS gewijzigd", "USB cable in this NAS": "Usb-kabel in deze NAS", "Used power": "Gebruikt vermogen", "Uses {x} now.": "Gebruikt nu {x}.", "VM": "VM", "VM changed": "VM gewijzigd", "VM snapshot": "Snapshot van VM", "VM {x} still uses this, turn it off first": "VM {x} gebruikt dit nog, zet die eerst uit", "Virtual machines turned on": "Virtuele machines aangezet", "Waiting until you are done...": "Wachten tot je klaar bent...", "WebDAV address": "WebDAV-adres", "Webhook address": "Webhook-adres", "Week": "Week", "What": "Wat", "When the battery is almost empty": "Als de accu bijna leeg is", "Where do the copies go?": "Waar gaan de kopieën naartoe?", "Who may log in on this page. People for the shared folders are on the Sharing page.": "Wie op deze pagina mag inloggen. Personen voor de gedeelde mappen staan op de pagina Delen.", "Who may only look sees storage, disks, apps and warnings. No files, passwords or logs, and no buttons to change something.": "Wie alleen mag kijken ziet opslag, schijven, apps en waarschuwingen. Geen bestanden, wachtwoorden of logs, en geen knoppen om iets te veranderen.", "With two-step login: make an app password there.": "Met inloggen in twee stappen: maak daar een app-wachtwoord.", "Without power": "Zonder stroom", "Write this password down and keep it outside the NAS. Without it the copies are lost.": "Schrijf dit wachtwoord op en bewaar het buiten de NAS. Zonder dit wachtwoord ben je de kopieën kwijt.", "Write this password down and keep it outside the NAS. Without it the files are lost, nobody can get them back.": "Schrijf dit wachtwoord op en bewaar het buiten de NAS. Zonder dit wachtwoord ben je de bestanden kwijt, niemand kan ze terughalen.", "Wrong password": "Fout wachtwoord", "Wrong passwords": "Foute wachtwoorden", "Year": "Jaar", "You": "Jij", "You can look, but not change anything.": "Je kunt kijken, maar niets wijzigen.", "Your own cloud or the one of a friend.": "Je eigen cloud of die van een vriend.", "Your own password": "Je eigen wachtwoord", "a backup still uses this place, delete that first": "een backup gebruikt deze plek nog, verwijder die eerst", "a chosen folder does not exist": "een gekozen map bestaat niet", "about {x} minutes": "ongeveer {x} minuten", "choose 0 to 600 minutes": "kies 0 tot 600 minuten", "choose a folder on a pool or disk": "kies een map op een pool of schijf", "choose a password for the lock": "kies een wachtwoord voor de kopieën", "choose an empty or new folder, then nothing is overwritten": "kies een lege of nieuwe map, dan wordt er niets overschreven", "choose at least one folder": "kies minstens één map", "choose how the connection is secured": "kies hoe de verbinding is beveiligd", "choose what this person may do": "kies wat deze persoon mag", "choose where the backup goes": "kies waar de backup heen gaat", "encrypted": "versleuteld", "fill in all fields": "vul alle velden in", "fill in the address of the NAS or computer with the UPS": "vul het adres in van de NAS of computer met de UPS", "fill in the chat number": "vul het chatnummer in", "fill in the mail server and its port": "vul de mailserver en de poort in", "fill in the user name and password of the UPS server": "vul de gebruikersnaam en het wachtwoord van de UPS-server in", "give it a name": "geef het een naam", "in a container only a UPS on another computer works": "in een container werkt alleen een UPS aan een andere computer", "last 7 days": "laatste 7 dagen", "last good copy": "laatste goede kopie", "make a new backup for that, the files of this one stay where they are": "maak daar een nieuwe backup voor, de bestanden van deze blijven waar ze zijn", "make a new place for that, the files on the old one stay as they are": "maak daar een nieuwe plek voor, de bestanden op de oude blijven zoals ze zijn", "name: letters, numbers, spaces, - and _": "naam: letters, cijfers, spaties, - en _", "no copy yet": "nog geen kopie", "no limit": "geen limiet", "no secure connection with the mail server": "geen veilige verbinding met de mailserver", "not found": "niet gevonden", "only the first account can turn this on, Linux gets its password": "alleen het eerste account kan dit aanzetten, Linux krijgt dat wachtwoord", "open it first": "open het eerst", "paste the webhook address of Discord, it starts with https://discord.com/api/webhooks/": "plak het webhook-adres van Discord, het begint met https://discord.com/api/webhooks/", "put back": "teruggezet", "rclone cannot be downloaded": "rclone kan niet worden gedownload", "rclone cannot be downloaded: strange version": "rclone kan niet worden gedownload: vreemde versie", "rclone does not run here": "rclone werkt hier niet", "something still uses this folder, close it first": "iets gebruikt deze map nog, sluit dat eerst", "stopped": "gestopt", "the backup cannot go into a folder that is backed up itself, choose another disk": "de backup kan niet in een map die zelf wordt gebackupt, kies een andere schijf", "the download of rclone is damaged, try again": "de download van rclone is beschadigd, probeer het opnieuw", "the driver or port is not right": "de driver of poort klopt niet", "the folder is not right": "de map klopt niet", "the mail server cannot be reached": "de mailserver is niet bereikbaar", "the mail server does not answer well": "de mailserver antwoordt niet goed", "the mail server refuses the name or password": "de mailserver weigert de naam of het wachtwoord", "the name of the shared folder or bucket has no slashes": "in de naam van de gedeelde map of bucket staan geen schuine strepen", "the place of this backup is gone": "de plek van deze backup is weg", "the port is a number": "de poort is een getal", "the receiver is not a mail address": "de ontvanger is geen mailadres", "the sender is not a mail address": "de afzender is geen mailadres", "the settings are saved, but the UPS does not answer yet. Check the cable, or choose another driver": "de instellingen zijn opgeslagen, maar de UPS antwoordt nog niet. Controleer de kabel, of kies een andere driver", "the token of the bot looks like 123456789:ABC...": "het token van de bot ziet eruit als 123456789:ABC...", "this address is not right": "dit adres klopt niet", "this backup is busy": "deze backup is bezig", "this code is not complete, copy everything between { and }": "deze code is niet compleet, kopieer alles tussen { en }", "this is not encrypted": "dit is niet versleuteld", "this is not open": "dit is niet open", "this is the first account, it always stays an admin": "dit is het eerste account, dat blijft altijd beheerder", "this name is already used for a person of the shared folders or by the system, choose another": "deze naam is al van een persoon van de gedeelde mappen of van het systeem, kies een andere", "this password is wrong": "dit wachtwoord klopt niet", "this system is not known to Tailscale": "Tailscale kent dit systeem niet", "this text cannot be used": "deze tekst kan niet worden gebruikt", "two chosen folders have the same name, make a backup for each": "twee gekozen mappen hebben dezelfde naam, maak voor elk een backup", "two-step login": "inloggen met code", "who changed what": "wie heeft wat gewijzigd", "you can look, but not change anything": "je kunt kijken, maar niets wijzigen", "you cannot change your own account here": "je kunt je eigen account hier niet wijzigen", "you cannot delete your own account": "je kunt je eigen account niet verwijderen", "{name} can no longer log in here.": "{name} kan hier niet meer inloggen.", "{x} days": "{x} dagen", "{x} new bad spots since {y}": "{x} nieuwe slechte plekken sinds {y}"});
Object.assign(I18N.nl, {"Uses {x} of {y}": "Gebruikt {x} van {y}"});
