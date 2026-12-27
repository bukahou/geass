#!/usr/bin/env bash
# 给落库测试建一个空库并按各服务的 schema.sql 建表 (CI 的 TiDB 容器用; 本地也可对任意可写的测试库跑)。
#
#   用法: scripts/ci_test_schema.sh <host> <port> <user> <database>   (密码经 MYSQL_PWD 传入, 可为空)
#
# ⚠️ 会 DROP 并重建 <database>: ⛔ 只对专用的测试库用。
set -euo pipefail
host=$1 port=$2 user=$3 db=$4
case "$db" in
  *test*|*ci*) ;;
  *) echo "库名 $db 不像测试库 (需含 test 或 ci), 拒绝执行" >&2; exit 1 ;;
esac
cd "$(dirname "$0")/.."
mysql_cmd=(mysql -h "$host" -P "$port" -u "$user" --protocol=TCP)

"${mysql_cmd[@]}" -e "DROP DATABASE IF EXISTS \`$db\`; CREATE DATABASE \`$db\` DEFAULT CHARSET utf8mb4 COLLATE utf8mb4_general_ci;"
for f in internal/user/schema.sql internal/user/identity_kernel_schema.sql internal/history/schema.sql internal/favorite/schema.sql internal/library/schema.sql internal/media/voice/schema.sql internal/media/tag/schema.sql internal/media/anime/schema.sql internal/media/drama/schema.sql internal/media/movie/schema.sql internal/media/av/schema.sql internal/media/uraanime/schema.sql internal/media/threed/schema.sql internal/media/clip/schema.sql internal/media/music/schema.sql internal/admin/schema.sql; do
  "${mysql_cmd[@]}" "$db" < "$f"
  echo "已建表: $f"
done
