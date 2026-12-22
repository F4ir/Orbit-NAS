# Lists all UI strings (English source) and shows which ones a language misses.
# Usage: python3 dev/strings.py [lang]
import re, sys, glob, json, subprocess, os
src = ''
for f in glob.glob('web/*.js') + glob.glob('web/pages/*.js'):
    if 'i18n' in f: continue
    src += open(f).read()
keys = set(re.findall(r"\bt\('((?:[^'\\]|\\.)*)'\)", src))
keys |= set(re.findall(r'\bt\("((?:[^"\\]|\\.)*)"\)', src))
keys |= set(re.findall(r"(?:label|group|desc): '([^']+)'", open('web/app.js').read() + open('web/pages/storage.js').read()))
keys |= set(re.findall(r"\['(?:dark|light|auto)', '([A-Za-z]+)'\]", src))
keys |= set(re.findall(r"\['[a-z]+', '([^']+)'(?:, '[a-z]+')?\]", open('web/app.js').read()))  # menu tabs
keys |= set(re.findall(r"\btf\('((?:[^'\\]|\\.)*)'", src))
more, bk = open('web/pages/more.js').read(), open('web/pages/backup.js').read()
for part in (more[more.index('const CHANNELS'):more.index('const Notify')], more[more.index('const ACT = {'):more.index('const ActivityLog')], bk[:bk.index('const CLOUD_LOGIN')]):
    keys |= {k for k in re.findall(r"'([^']+)'", part) if k[0].isupper() and k not in ('Discord', 'Telegram', 'Webhook')}
cat = open('catalog.go').read() + open('catalog2.go').read()
keys |= set(re.findall(r'(?:Label|Help|Category|Desc): "([^"]+)"', cat))
keys |= set(re.findall(r'\{"[a-z]+", "([^"]+)", "[a-z0-9-]+"\}', open('system.go').read()))
# backend error messages shown to the user
for f in glob.glob('*.go'):
    keys |= set(re.findall(r'fail\(w, \d+, "([^"]+)"\)', open(f).read()))
    keys |= set(re.findall(r'fmt\.Errorf\("([^"%]+)"\)', open(f).read()))
for f in ('accounts', 'backup', 'crypt', 'notify', 'quota', 'tailscale', 'ups'):
    keys |= set(re.findall(r'errors\.New\("([^"]+)"\)', open(f + '.go').read()))
keys |= set(re.findall(r'\{"[^"]+", "([A-Z][^"]+)"\},', open('backup.go').read()))
keys |= {'Uses {x} of {y}', 'Lock {x}', 'Open {x}', 'Backup {x}', 'Put back {x}', 'Set up the UPS', 'VM {x} still uses this, turn it off first', 'The test did not arrive', 'the mail server cannot be reached', 'the mail server does not answer well', 'no secure connection with the mail server', 'the mail server refuses the name or password', 'rclone cannot be downloaded', 'rclone does not run here'}
keys |= set(re.findall(r'\{"[^"]+", "([^"]+)"\}', open('plaintext.go').read()))
keys |= set(re.findall(r'\{"[^"]+", "([^"]+)"\},\n', open('vm.go').read()))
keys |= set(re.findall(r'syscall\.E[A-Z]+: +"([^"]+)"', open('plaintext.go').read()))
keys |= {'Tasks', 'Log out', '{x} min ago', '{x} hours ago', '{x} days ago', 'Healthy', 'Degraded', 'All', 'Popular', 'day', 'days', 'disk', 'disks', 'share', 'shares', 'disk may break', 'disks may break',
         'Every day at', 'Every Sunday at', 'zfs (old)', "Let's set up your NAS. This takes one minute."}
keys |= {'Create pool {x}', 'Import pool', 'Install {x}', 'Start {x}', 'Stop {x}', 'Restart {x}', 'Update {x}', 'Remove {x}', 'Apply {x}',
         'Checking all data: {x} done, about {y} left', 'Repairing: copying data to the new disk, {x} done, about {y} left', 'Last data check: {x}. No problems found.', 'Last data check: {x}. {y} problems found.', 'Last repair: {x}. Finished without problems.', 'Last repair: {x}. {y} problems found.', 'Data check stopped on {x}', '{x} of {y} apps running', 'Checking all data...', 'Repairing...', 'They are removed for good after {x} days.', 'And {x} more.', '{x} put back', '{x} items are deleted for good. This cannot be undone.', 'Everything in the recycle bin of {x} is deleted for good. This cannot be undone.', '{x} recovery codes left', 'The app goes back to its version and data from before the update of {x}. Changes made in the app since then are lost.', 'The app goes back to its version from before the update of {x}. Its data is not put back, that only works when apps are on a ZFS pool.', '{x} of {y} done', 'And smaller items: {x}', 'Orbit checked {x} files and found no copies.', 'Showing the {x} biggest. Delete these first, then search again.', '{x} can be freed', '{x} copies are deleted for good. The other copy of each file stays.', '{x} copies ticked, frees {y}', '{x} files have one or more copies. Tick the copies you do not need. One copy always stays.', '{x} freed', '{x} file has one or more copies. Tick the copies you do not need. One copy always stays.', 'Measure space', 'Find double files', 'System update', 'Move files', 'Copy files', 'Clone VM {x}', 'Undo update of {x}', 'Format {x} as {y}', 'Update Orbit to {x}', 
         'ONLINE', 'DEGRADED', 'FAULTED', 'OFFLINE', 'UNAVAIL', 'REMOVED', 'AVAIL', 'INUSE', 'SUSPENDED',
         'too many attempts, try again in {x}', '{x} is in use ({y})', '{x} needs at least {y} disks',
         'Share {x} still uses this, remove it first', 'VM {x} still uses this, remove it first', 'iSCSI disk {x} is on this pool, remove it first', 'Turn on iSCSI', '{x} {y} is already in use, choose another', '{x} is required'}
keys = sorted(k.replace("\\'", "'") for k in keys)
if len(sys.argv) > 1:
    lang = sys.argv[1]
    have = json.loads(subprocess.run(['node', '-e', f"""
global.window={{}};global.document={{documentElement:{{}}}};
eval(require('fs').readFileSync('web/i18n.js','utf8')+';'+(require('fs').existsSync('web/i18n-{lang}.js')?require('fs').readFileSync('web/i18n-{lang}.js','utf8'):'')+';globalThis.I18N=I18N;');
console.log(JSON.stringify(Object.keys(globalThis.I18N['{lang}']||{{}})))"""], capture_output=True, text=True, env={'PATH': os.environ.get('PATH', '/usr/bin')}).stdout or '[]')
    # the app store has its own Dutch text for each app (DescNL)
    if lang == 'nl':
        have = set(have) | set(re.findall(r'Desc: "([^"]+)", DescNL: "[^"]+"', cat))
    miss = [k for k in keys if k not in have]
    print(f'{len(keys)} strings, {lang} misses {len(miss)}')
    for k in miss: print(k)
else:
    print('\n'.join(keys))
