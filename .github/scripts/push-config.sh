#!/usr/bin/env bash
# 把当前目录 (config 仓的克隆) 的本地提交推上去。一次发布有多个 job 并行写同一个仓, 推送被拒时
# 先随机退避、再 pull --rebase、紧接着立刻重推 —— ⚠️ rebase 与 push 之间不能再插等待,
# 否则等待期间别的 job 又推上去, 这次照样被拒。
# ⛔ 次数用完仍没推上就以失败退出: 否则 job 显示「已发布」而 config 仓根本没更新, 这次发布实际没有生效。
set -u
attempts=8
for i in $(seq 1 "$attempts"); do
  if git push; then
    exit 0
  fi
  # 退避 1–(2i) 秒, 带随机抖动, 免得并行的 job 步调一致地一起重试
  wait=$((RANDOM % (2 * i) + 1))
  echo "push 第 $i 次失败, ${wait}s 后 pull --rebase 再推"
  sleep "$wait"
  if ! git pull --rebase; then
    git rebase --abort 2>/dev/null || true
    echo "::warning::pull --rebase 失败 (第 $i 次)"
  fi
done
echo "::error::写回 config 仓 ${attempts} 次都失败"
exit 1
