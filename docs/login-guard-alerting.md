# 登录防护告警规格

> **归属**：这是 005（SLO/告警联合方案）**之外的独立小项**，2026-09-04 用户裁决。
> ⛔ 不解冻 005，也不扩展成「审计事件体系重构」——范围就是本文这三条规则。
>
> **本仓的责任到「信号稳定可查」为止**；规则本身在 atlhyper 侧实现（查 ClickHouse）。
> 本文是交付给 atlhyper 的规格，含**已在生产库上跑通的查询**。

## 信号从哪来

geass 的登录守卫（`pkg/localauth`）发审计事件 → `internal/user` 写 slog →
OTLP → Collector → `atlhyper.otel_logs`。

**⛔ 告警按 `LogAttributes['event']` 匹配，不要按 `Body`（msg）。**
msg 是中文、给人读的，随时会被改措辞；`event` 是稳定标识，
一旦发布**不改名**（`pkg/localauth` 有 `TestEventKind_值不可改名` 钉死）。

| event | 语义 | 级别 | 是否降级 |
|---|---|---|---|
| `login.allowed` | 登录成功 | DEBUG | 否 |
| `login.denied` | 凭据失败（密码错 / 用户不存在） | DEBUG | 否 |
| `login.ip_blocked` | **IP 维度退避拦截** | INFO | 否 |
| `login.locked` | **账号维度**退避拦截 | INFO | 否 |
| `login.ip_source_unavailable` | 解析不出客户端 IP，**IP 维度已降级** | WARN | ⭐ 是 |
| `login.ip_store_unavailable` | IP 计数存储不可用，本次未生效 | WARN | ⭐ 是 |
| `login.account_store_unavailable` | 账号计数存储不可用，本次未生效 | WARN | ⭐ 是 |

⚠️ `login.locked` 的名字里没有 `account` 是历史包袱——它先于 `login.ip_blocked`
存在，而改名会静默关掉已建的规则。语义以本表为准。

⚠️ `login.ip_blocked` 与 `login.denied` **对外的响应完全一样**（同一个错误码、
同一段文本）。可区分的只有内部日志——响应体若能区分，一次探测就能读出
「这个用户名近期被试过」。⛔ 不要把这个区分泄漏到任何对外接口。

---

## R1 · 防护降级（P1，任意一条即告警）

```sql
SELECT LogAttributes['event'] AS event, count() AS n
FROM atlhyper.otel_logs
WHERE ServiceName LIKE 'geass-%'
  AND LogAttributes['event'] IN (
        'login.ip_source_unavailable',
        'login.ip_store_unavailable',
        'login.account_store_unavailable')
  AND Timestamp > now() - INTERVAL 10 MINUTE
GROUP BY event
```

**阈值：`n >= 1` 即告警。** 不设更高阈值——降级不是程度问题。

**为什么它是 P1**：这三种状态下**站点看起来完全正常**，唯一的症状就是这几条事件。
不接告警的话，一个配错的部署会永久少一个控制面而没人知道。

⚠️ `ip_source_unavailable` 特别说明：登录防护在解析不出客户端 IP 时**降级**
（关 IP 维度、账号维度照常）而不是拒绝登录，这是 2026-09-04 用户裁决。
理由是客户端诱发不出该状态（Cloudflare 覆写同名头，源站只经 tunnel 可达），
**代价**就是这条告警若不建，防护损失不可见。

> **实测状态（2026-09-04 生产）**：`0` 条。计数键是真实公网 IP，
> 说明 `CF-Connecting-IP` 确实穿过了 cloudflared → Gateway API。
> 降级路径是**没用上的保险**——所以本条是「保险丝有没有熔断」的告警，不是常态噪声源。

---

## R2 · 枚举 / 撞库（P2）

单个 IP 打了**多个不同用户名**——这是枚举与撞库的签名，与「用户忘了密码」区分开。

```sql
SELECT
  LogAttributes['client_ip']                   AS ip,
  uniqExact(LogAttributes['username'])         AS distinct_users,
  count()                                      AS failures,
  groupUniqArray(10)(LogAttributes['username']) AS sample_users
FROM atlhyper.otel_logs
WHERE ServiceName = 'geass-user'
  AND LogAttributes['event'] IN ('login.denied', 'login.ip_blocked')
  AND Timestamp > now() - INTERVAL 10 MINUTE
GROUP BY ip
HAVING distinct_users >= 5
```

**阈值：10 分钟内单 IP 命中 ≥5 个不同用户名。**

⚠️ **阈值是暂定的，需要用干净基线校准**——与 005 的 7 天基线是同一件事，
但这条**不依赖** 005 的 SLO 桶，可以先按暂定值上线再调。

⚠️ `sample_users` 含用户提交的原文，很多人拿邮箱当用户名——**按含 PII 对待**，
⛔ 不得进入明文导出或对外工单。

> **实测（2026-09-04）**：本条在真实数据上跑通，且**正好复现出该签名**——
> 我做发布验证时的探测被识别为「1 个 IP / 29 次失败 / 6 个不同用户名」。
> 这既证明查询可用，也说明**阈值 5 抓得住真实的探测行为**。

---

## R3 · 定向爆破（P2）

单个账号被打到退避。与 R2 互补：R2 看广度，R3 看深度。

```sql
SELECT
  LogAttributes['username']            AS user,
  count()                              AS blocked,
  uniqExact(LogAttributes['client_ip']) AS distinct_ips
FROM atlhyper.otel_logs
WHERE ServiceName = 'geass-user'
  AND LogAttributes['event'] IN ('login.ip_blocked', 'login.locked')
  AND Timestamp > now() - INTERVAL 30 MINUTE
GROUP BY user
HAVING blocked >= 1
```

**阈值：30 分钟内任一账号被拦 ≥1 次。**

⚠️ **`distinct_ips` 是这条的关键，不是附赠字段**：
若 `distinct_ips` 明显大于 1，说明攻击者在**轮换 IP** 来绕开 IP 维度——
那正是账号维度存在的理由，也说明 IP 维度已经不够用了。

⚠️ 合法用户连错 10 次也会命中本条（阈值是 10 次失败）。所以这条的处置
**不是封禁，而是看一眼** ——`distinct_ips = 1` 且只有一个账号，多半是忘密码。

---

## 三条之间的关系

```
R1 降级      ← 防护【失效】了      → 必须修配置
R2 枚举/撞库 ← 防护【正在生效】    → 观察, 必要时封 IP
R3 定向爆破  ← 同上, 但换了个维度  → 看 distinct_ips 判断是否在轮换 IP
```

⛔ **R1 与 R2/R3 不能混成一条规则**：前者是「防护坏了」，后者是「防护在干活」。
混在一起会让「防护正常工作」触发降级告警，然后被当成噪声关掉——
而那正好把真正的降级信号一起关掉了。

（代码里对应 `EventKind.Degraded()`：`login.ip_blocked` 刻意返回 `false`。）

---

## ⚠️ R2 依赖一个当前存在的缺陷 —— 修那个缺陷会静默打断 R2

**实测（2026-09-04 生产）**：

| | |
|---|---|
| `GEASS_LOG_LEVEL` | **未设置** → 代码默认 INFO |
| `login.denied` 的级别 | DEBUG |
| 它在 ClickHouse | **34 条，在** |
| 它在 `kubectl logs` | **0 条，不在** |

也就是说 DEBUG 日志**只进 ClickHouse、不进 kubectl logs**。

**根因**（`pkg/otel/logging.go`）：stdout handler 的门槛是 `logLevel`（INFO），
而 OTLP handler（otelslog）**不认这个门槛、什么都放行**；
`fanoutHandler.Enabled` 取子 handler 的 OR，于是 DEBUG 整体通过，
再在 `Handle` 里被 stdout 跳过。

⚠️ 讽刺的是 `logging.go` 自己的注释**预言过这个场景**
（「DEBUG 日志就会"只进 ClickHouse 不进 kubectl logs" —— 一个查问题时极难想到的隐藏通道」），
但实现没有兑现它。

### 对本文的影响

- **现在 R2 是能用的** —— 因为 `login.denied` 事实上到得了 ClickHouse
- ⛔ **但一旦有人修好这个缺陷**（让 OTLP 也遵守 `logLevel`），
  `login.denied` 就不再上报，**R2 的灵敏度会从「第 1 次失败」掉到「第 10 次失败之后」**
  （只剩 `login.ip_blocked`），而且**没有任何症状**——查询照跑，只是不再命中

### 修那个缺陷时必须同时做的

二选一，⛔ 不要只做前半截：

1. 设 `GEASS_LOG_LEVEL=debug`（代价：日志量上去，爆破时日志自己成放大器）
2. **把 `login.denied` 提到 INFO**，同时接受它的量
   —— 或者更好：让 R2 改为主要依赖 `login.ip_blocked`，把 `login.denied` 当辅助证据

**这个缺陷本身不在本小项范围内**（用户 2026-09-04 钉的范围是「独立 Kind + 建规则」），
已单独报告。此处只记录**耦合**，因为它是那种「修好一个 bug 反而弄坏一条告警」的关系。

## 已知缺口（本项不做，记录以免遗忘）

- **`pkg/otel` 的日志级别对 OTLP 通路不生效**——见上一节。
  它是一个独立缺陷（`GEASS_LOG_LEVEL` 实际上控制不了进 ClickHouse 的内容，
  与 CLAUDE.md 声明的契约不符），已单独报告，不在本小项范围内。
- **用户不存在时不写 `user_logins`**（`user_id` NOT NULL），所以枚举在业务表里无痕。
  审计侧已由本文的事件覆盖，但业务侧的登录历史仍有缺口。
