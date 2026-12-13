#!/usr/bin/env bash
set -euo pipefail

OUT_DIR="${OUT_DIR:-dist}"
LDFLAGS="-s -w"
if [[ -n "${VERSION:-}" ]]; then
  LDFLAGS="$LDFLAGS -X main.version=${VERSION#v}"
fi

mkdir -p "$OUT_DIR"

targets=(
  "linux amd64 "
  "linux arm64 "
  "windows amd64 .exe"
  "windows arm64 .exe"
)

for target in "${targets[@]}"; do
  read -r goos goarch ext <<<"$target"
  echo "Building $goos/$goarch..."
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -trimpath -ldflags="$LDFLAGS" -o "$OUT_DIR/clicker-server-${goos}-${goarch}${ext}" ./cmd/clicker-server
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -trimpath -ldflags="$LDFLAGS" -o "$OUT_DIR/clicker-client-${goos}-${goarch}${ext}" ./cmd/clicker-client
done

echo "Done. Static binaries in $OUT_DIR/:"
ls -lh "$OUT_DIR"
