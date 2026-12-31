#!/bin/sh
set -eu
umask 002
version=${1:?provide a version without the v prefix}
mkdir -p dist
export CGO_ENABLED=0
for target in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64 windows_amd64; do
  export GOOS=${target%_*} GOARCH=${target#*_}
  binary="terraform-provider-smtp2go_v$version"
  if [ "$GOOS" = windows ]; then binary="$binary.exe"; fi
  archive="terraform-provider-smtp2go_${version}_$target.zip"
  go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=$version" -o "dist/$binary" .
  (cd dist && TZ=UTC touch -t 200001010000 "$binary" && TZ=UTC zip -X "$archive" "$binary")
done
cd dist
sha256sum terraform-provider-smtp2go_"$version"_*.zip > "terraform-provider-smtp2go_${version}_SHA256SUMS"
