#!/usr/bin/env bash
# Builds the web UI, cross compiles DriveFlix.exe for windows/amd64 and
# assembles the drive folder at dist/drive/DriveFlix (without ffmpeg; the
# release workflow adds bin/ffmpeg.exe and bin/ffprobe.exe).
#
#   VERSION=0.1.0 ./scripts/build.sh
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${VERSION:-dev-$(git rev-parse --short HEAD 2>/dev/null || echo local)}"
OUT=dist/drive/DriveFlix
MAX_EXE_MB=50

echo "==> Building web UI"
(
  cd web
  [ -d node_modules ] || npm ci
  npm run build
)

echo "==> Assembling $OUT"
rm -rf dist/drive
mkdir -p "$OUT"/{bin,Media/Movies,Media/Shows,Media/Videos/Kids,Rips,Tools}

echo "==> Compiling DriveFlix.exe (version $VERSION)"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=$VERSION" \
  -o "$OUT/DriveFlix.exe" ./cmd/driveflix

cp "packaging/Start DriveFlix.bat" "$OUT/"
cp packaging/README.txt "$OUT/README.txt"
cp packaging/movies-README.txt "$OUT/Media/Movies/README.txt"
cp packaging/shows-README.txt "$OUT/Media/Shows/README.txt"
cp packaging/videos-README.txt "$OUT/Media/Videos/README.txt"
cp packaging/rips-README.txt "$OUT/Rips/README.txt"

size=$(wc -c < "$OUT/DriveFlix.exe")
size_mb=$(( size / 1024 / 1024 ))
echo "==> DriveFlix.exe is ${size_mb} MB"
if [ "$size_mb" -ge "$MAX_EXE_MB" ]; then
  echo "error: DriveFlix.exe is over the ${MAX_EXE_MB} MB budget" >&2
  exit 1
fi
echo "==> Done: $OUT"
