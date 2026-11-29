#!/bin/bash
# Builds the release files into build/: nasos, install.sh, latest.json, SHA256SUMS
# Usage: dist/build.sh [version-override]
set -e
cd "$(dirname "$0")/.."
REPO="${REPO:-F4ir/Orbit-NAS}"
VERSION=${1:-$(grep -oP 'Version = "\K[^"]+' main.go)}
NOTES=${NOTES:-}
NOTES_NL=${NOTES_NL:-}
mkdir -p build
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.Version=$VERSION" -o build/nasos .
cp dist/install.sh dist/proxmox-ct.sh dist/proxmox-vm.sh build/
SUM=$(sha256sum build/nasos | cut -d' ' -f1)
URL=${URL:-https://github.com/$REPO/releases/download/v$VERSION/nasos}
python3 -c "import json,sys; print(json.dumps({'version':sys.argv[1],'url':sys.argv[2],'sha256':sys.argv[3],'notes':sys.argv[4],'notesNL':sys.argv[5]}, indent=2))" \
  "$VERSION" "$URL" "$SUM" "$NOTES" "$NOTES_NL" > build/latest.json
(cd build && sha256sum nasos install.sh proxmox-ct.sh proxmox-vm.sh latest.json > SHA256SUMS)
echo "built version $VERSION in build/"
