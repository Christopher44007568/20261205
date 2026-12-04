#!/usr/bin/env bash
# 把根 data/ 的基线数据同步到嵌入兜底目录 assets/data/。
# 运行时用户状态 state.json 仅保存在根 data/，不进入嵌入包。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SRC="$ROOT/data"
DST="$ROOT/assets/data"

mkdir -p "$DST"
rm -f "$DST"/state.json
cp -R "$SRC"/. "$DST"/
rm -f "$DST"/state.json

echo "已同步基线数据到 $DST（state.json 已排除）"
