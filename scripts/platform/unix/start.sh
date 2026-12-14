#!/usr/bin/env bash
# 交互式 setup 与后台守护入口（统一交互式 setup 与后台守护规范）。子命令实现全在底座 core/daemon 里，本脚本只负责找对二进制。
# 位置不能写死（2026-12-14 修）：
#   发行包里脚本与 points-hub 同目录；
#   仓库开发态里脚本在 scripts/platform/unix/，二进制在仓库根或仓库根的 tmp/。
# 早先按仓库布局固定 `cd ..` 去找，装到用户手上的包里直接报「找不到 points-hub 可执行文件」。
# 现在从脚本所在目录逐级往上找，两种布局都能命中，且优先用离脚本近的那个。
set -euo pipefail
DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
BIN=""
d="$DIR"
for _ in 1 2 3 4 5; do
  for cand in "$d/points-hub" "$d/tmp/points-hub"; do
    if [ -x "$cand" ] && [ -f "$cand" ]; then BIN="$cand"; break 2; fi
  done
  d="$(dirname "$d")"
done
if [ -z "$BIN" ]; then
  echo "找不到 points-hub 可执行文件：发行包请确认它与本脚本同目录；仓库开发态请先跑 make build" >&2
  exit 1
fi
cd "$(dirname "$BIN")"
exec "$BIN" start --open "$@"
