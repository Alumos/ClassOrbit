#!/bin/sh
# Copies the ClassOrbit database out of a Docker deployment so the Windows
# package can import it. The container is stopped briefly so SQLite finishes
# its WAL checkpoint, then started again even if the copy fails.
#
#   sh scripts/export-docker-data.sh [container] [output-dir]
#
# Without a container name it uses the "classorbit" service of the compose
# project in the current directory. Zero-downtime alternative: download a
# backup in the teacher console (系统设置 → 数据备份与恢复).
set -eu

container="${1:-$(docker compose ps -q classorbit 2>/dev/null || true)}"
if [ -z "$container" ]; then
  echo "找不到 ClassOrbit 容器：请在 compose 目录中运行，或传入容器名，例如 sh $0 classorbit-classorbit-1" >&2
  exit 1
fi
out="${2:-classorbit-export-$(date +%Y%m%d-%H%M%S)}"
mkdir -p "$out"

trap 'docker start "$container" >/dev/null' EXIT
docker stop -t 30 "$container" >/dev/null

copied=0
for name in classorbit.db classorbit.db-wal classpoint.db classpoint.db-wal; do
  if docker cp "${container}:/app/data/${name}" "${out}/${name}" 2>/dev/null; then
    copied=$((copied + 1))
  fi
done
if [ "$copied" -eq 0 ]; then
  echo "容器 /app/data 中没有找到数据库文件" >&2
  exit 1
fi
printf '已导出到 %s，可将该文件夹拖到 Windows 版的 import-data.bat 上导入\n' "$out"
