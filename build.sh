#!/bin/bash
set -eu
cd "$(dirname "$0")"
version="$(awk '/^version = / {print $3}' laniptv/manifest)"
test -n "$version"
mkdir -p work outputs
for spec in amd64:x86 arm64:arm; do
    goarch="${spec%:*}"
    fnarch="${spec#*:}"
    d="$(mktemp -d "$PWD/work/pkg.XXXXXXXX")"
    mkdir -p "$d/laniptv"
    rsync -a --exclude=.DS_Store --exclude="._*" laniptv/ "$d/laniptv/"
    pkg="$d/laniptv"
    sed "s/^platform = .*/platform = $fnarch/" laniptv/manifest > "$pkg/manifest"
    mkdir -p "$pkg/app/server"
    (cd src && CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" go build -trimpath -ldflags="-s -w" -o "$pkg/app/server/laniptv" .)
    chmod 644 "$pkg"/config/*
    chmod +x "$pkg/app/server/laniptv" "$pkg"/cmd/*
    (cd "$d" && fnpack build --nosign -d "$pkg")
    package="$(find "$d" -type f -name '*.fpk' | head -1)"
    test -s "$package"
    cp "$package" "outputs/LanIPTV-$version-$goarch.fpk"
done
