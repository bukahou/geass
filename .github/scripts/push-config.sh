#!/usr/bin/env bash
# 把当前目录 (config 仓的克隆) 的本地提交推上去。与并行的发布 job 抢推送时 pull --rebase 后重试。
# ⛔ 5 次都没推上就以失败退出: 否则 job 显示「已发布」而 config 仓根本没更新, 这次发布实际没有生效。
set -u
for i in 1 2 3 4 5; do
  if git push; then
    exit 0
  fi
  echo "push 第 $i 次失败, $((i * 2))s 后 pull --rebase 重试"
  git pull --rebase || true
  sleep $((i * 2))
done
echo "::error::写回 config 仓 5 次都失败"
exit 1
