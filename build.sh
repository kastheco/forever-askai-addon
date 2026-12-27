#!/bin/sh
# builds the helper for every system into dist/
set -e
cd "$(dirname "$0")"
for target in linux/amd64 windows/amd64 darwin/arm64 darwin/amd64; do
    os=${target%/*} arch=${target#*/} ext=
    [ "$os" = windows ] && ext=.exe
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -buildvcs=false -trimpath -ldflags='-s -w' -o "dist/askai-$os-$arch$ext" .
done
