#!/bin/sh
# Builds a portable Windows package: ClassOrbit.exe with the frontend embedded,
# plus config, helper scripts and README. Pure-Go SQLite needs no CGO, so this
# cross-compiles from Linux or macOS.
#
#   sh scripts/package-windows.sh [amd64|arm64] [output-dir]
set -eu

arch="${1:-amd64}"
out="${2:-dist}"
version="$(tr -d '\r\n' < VERSION)"
commit="${VCS_REF:-$(git rev-parse --short=12 HEAD 2>/dev/null || printf unknown)}"
name="ClassOrbit-${version}-windows-${arch}"
stage="${out}/${name}"

if [ "${SKIP_FRONTEND_BUILD:-0}" != "1" ]; then
  (cd frontend && npm run build)
fi
[ -f frontend/dist/index.html ] || { echo "frontend/dist/index.html 不存在，请先构建前端" >&2; exit 1; }

rm -rf backend/webui "$stage" "${stage}.zip"
mkdir -p backend/webui "$stage"
cp -R frontend/dist/. backend/webui/
rm -f backend/webui/.keep

CGO_ENABLED=0 GOOS=windows GOARCH="$arch" go build -tags embedui -trimpath \
  -ldflags="-s -w -X main.appVersion=${version} -X main.buildCommit=${commit}" \
  -o "${stage}/ClassOrbit.exe" ./backend
rm -rf backend/webui

# Notepad and cmd.exe expect CRLF line endings.
for file in packaging/windows/*; do
  awk '{ sub(/\r$/, ""); printf "%s\r\n", $0 }' "$file" > "${stage}/$(basename "$file")"
done

(cd "$out" && rm -f "${name}.zip" && zip -qr "${name}.zip" "$name")
printf '已生成 %s/%s.zip\n' "$out" "$name"
