#!/usr/bin/env bash
# Buduje Ksiazkomat.exe. Użycie: ./build.sh 1.2.3
set -euo pipefail
cd "$(dirname "$0")"
V="${1:?podaj wersję, np. 1.2.3}"; V="${V#v}"
"$(go env GOPATH)/bin/go-winres" make --in winres/winres.json --arch amd64 --file-version "$V" --product-version "$V"
mkdir -p dist
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-H windowsgui -X main.version=$V" -o dist/Ksiazkomat.exe .
ls -l dist/Ksiazkomat.exe
