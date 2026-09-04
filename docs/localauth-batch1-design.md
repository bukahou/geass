# `pkg/localauth` 第一批 · 实现设计

> **来源**：cross-exam 005 交付清单第 20 节（用户 2026-09-04 批准范围）。
> **范围**：守卫 + 密码哈希 + 注册准入。**三个接口**。
> ⛔ 注册编排与找回属第二批 → `CodeStore` / `Mailer` / `RecoveryAddressResolver` **不在本批**。
> ⛔ 推迟项（`whoami` + 三查 · `TrustPolicy{Assumes[]}` + 启动日志 · 其余具名预设 ·
> 一致性测试套件 · `BreachChecker`）**条款保留、本批不做**。
>
> **审阅**：atlhyper / melete / akasha 各一轮。**上限两轮**（本版 → 三方审 → 改一版 → 交付）。

---

## 一、包结构

```
geass-v3/pkg/localauth/          ← 孵化处。从第一天按【外部包】写
├── doc.go          包边界 + 两条铁律（不 import internal/ · 应用特有值全经构造注入）
├── guard.go        Guard 构造 + Login 编排（4.3 顺序含 (乙)）
├── clientip.go     ClientIPStrategy 接口 + TrustCloudflare()
├── admission.go    Admission 接口 + AdmitAll() / AdmitEmailDomains()
├── store.go        FailureStore 接口 + FailureState
├── memstore.go     内存实现（单副本 / 本地开发；⛔ 非生产）
├── password.go     Hash / verify / 工作量补齐 / dummy 生成
├── policy.go       退避判定 —— 纯函数
├── errors.go       类型化错误码
└── *_test.go       表驱动单测
```

⛔ **`geass` 字样不得出现在本包任何文件中**（含注释与测试）。
⛔ **不 import 任何 `internal/` 类型。**

---

## 二、三个接口

### 2.1 `FailureStore` —— 笨存储

```go
// FailureStore 只存原始事实。⛔ 不含任何阈值、时长、判定结果。
//
// ⚠️ 实现方必须保证 Bump 是【原子】的：读-改-写在多副本下有竞态，
//    攻击者并发即可让计数丢失。
//
// ⚠️ key 是【用户提交的原始字符串】（账号维度）或客户端 IP（IP 维度）。
//    账号维度的实现，其 key 列【必须与用户表的用户名列使用相同的排序规则】——
//    否则 Alice 与 alice 落进两个桶，而它们是同一个用户，退避可被大小写变体绕开。
//    ⛔ 不要在 Go 侧自己做规范化：那是对数据库折叠规则的一份摹本，会漂移。
//
// ⚠️ key 含用户提交的原文，须按【含 PII】对待：有保留期、不进日志、不进明文导出。
type FailureStore interface {
	// Peek 只读，⛔ 不得改变任何状态。
	Peek(ctx context.Context, key string) (FailureState, error)

	// Bump 原子自增并返回自增【后】的状态。
	Bump(ctx context.Context, key string, now time.Time) (FailureState, error)

	// Reset 清除该 key 的计数。
	Reset(ctx context.Context, key string) error
}

// FailureState 是原始事实，⛔ 不含 lockedUntil 之类的判定结果 ——
// 那会让退避曲线落进每个应用各自的实现里，等于策略写三遍。
type FailureState struct {
	Count       int
	FirstFailAt time.Time
	LastFailAt  time.Time
}
```

**存储侧表形状**（各应用自建，4 列）：`key / count / first_fail_at / last_fail_at`。

⚠️ **保留期与清理**：key 空间可被攻击者任意扩张（每个随机用户名一行），必须有 TTL 清理。
**清理的保留期必须显著长于最长退避窗口** —— 否则清理会抹掉退避状态，等于给攻击者免费重置。
⛔ **不得与其它表共用一个统一保留期。**

### 2.2 `ClientIPStrategy` —— 客户端身份来源

```go
// ClientIPStrategy 决定「谁是客户端」。
//
// ⛔ 无默认值、无自动探测。构造 Guard 时必填 ——
//    默认读 XFF 看起来能工作、有代理时也确实有值，只是可伪造。
type ClientIPStrategy interface {
	ClientIP(r *http.Request) (string, error)
}

// TrustCloudflare 用 CF-Connecting-IP。
//
// 假设：所有流量必经 Cloudflare，origin 不可被绕过直连
// （CF Tunnel 天然满足；CF 代理 + 公网 origin IP 不满足）。
// ⚠️ 该假设本包无法验证，它是部署属性不是代码属性。
//
// 该头缺失时返回错误，⛔ 不静默回退到 RemoteAddr —— 回退会让限流键
// 坍缩成网关内网 IP，全体用户共用一个桶，一个攻击者即可拖垮所有人。
func TrustCloudflare() ClientIPStrategy
```

⛔ **本批只实现 `TrustCloudflare()`。** 其余预设推迟（第一个外部部署者出现时启用）。

### 2.3 `Admission` —— 注册准入

```go
// Admission 是【两条入口共用】的准入层：自助注册与 OIDC 回调建号都必须过它。
// ⛔ 管理员建号显式绕过（管理员的权限本身就是那个准入决定），但须发审计事件。
type Admission interface {
	Admit(ctx context.Context, req AdmitRequest) error // nil = 放行
}

type AdmitRequest struct {
	Email    string // 自助注册：用户填的；OIDC：上游 claim（可能为空）
	Provider string // "" = 本地注册；否则上游名（如 "akasha"）
	Subject  string // OIDC 的 sub；本地注册为空
}

func AdmitAll() Admission                       // 显式选择「谁都能注册」
func AdmitEmailDomains(domains ...string) Admission
```

⚠️ **`AdmitAll()` 必须存在**：geass-v3 今天就是开放注册。若只提供「必须配白名单」，
我会被迫写一条 `*` —— **而 `*` 在日志里长得像一条真白名单，`AdmitAll()` 长得像一个决定。**

⚠️ **默认形态**（三类配置规则表的 (b) 类）：
自助注册开关**默认关**；开启时必须显式传一个 `Admission`，**空白名单 = 拒绝所有**。

---

## 三、构造：必填参数

```go
// New 的四个安全关键参数【必填且无零值语义】——
// 编译期强于运行期：它让「未配置」这个决定必须在【写代码时】做出，
// 而那是唯一有人在思考拓扑的时刻。
func New(
	ip ClientIPStrategy,
	adm Admission,
	ipStore FailureStore,      // IP 维度
	acctStore FailureStore,    // 账号维度 —— ⚠️ 必须与 ipStore 分开
	opts ...Option,
) (*Guard, error)

func WithCost(c int) Option        // 默认 bcrypt.DefaultCost
func WithPolicy(p Policy) Option   // 默认见 policy.go
func WithAuditHook(h AuditHook) Option
```

### ⚠️ 为什么是两个 store 而不是一个复合键

| 键 | 攻击者轮换用户名（单 IP） | 攻击者轮换 IP（打单账号） |
|---|---|---|
| `IP` 单键 | ✅ 挡住 | ❌ 绕过 |
| `账号` 单键 | ❌ 绕过 | ✅ 挡住 |
| **`(IP, 账号)` 复合键** | ❌ **绕过** | ❌ **绕过** |

**复合键被两个维度的轮换分别绕开，严格弱于任一单键。** ⛔ 不得合并。

⚠️ **两个 store 可以是不同的后端**：账号维度必须与用户表同库（共享排序规则）；
IP 维度没有折叠问题，Redis 可用。

---

## 四、登录守卫编排

```go
// LookupFunc 由应用提供：按用户名查出密码哈希。
// 查不到时返回 found=false —— ⛔ 不要返回错误，「查不到」是正常业务路径。
type LookupFunc func(ctx context.Context, username string) (hash string, found bool, err error)

// Login 是唯一入口。
// ⛔ LoginOutcome 故意【不含】retryAfter / 失败原因 —— 那些是内容轴泄漏。
type LoginOutcome struct{ Allowed bool }
```

**编排顺序（4.3 修正版，含 akasha 的 (乙)）**：

```
① 解析 clientIP
     失败 → 返回 CodeClientIPUnavailable，⛔ 不静默回退

② ⭐ 无条件跑【唯一一次】bcrypt —— 时序恒定
     hash, found := lookup(username)
     if !found { hash = g.dummyHash }        ← 启动时按当前 cost 现生成
     ok := verify(hash, password)            ← 内部含工作量补齐；错误在此坍缩为 bool

③ 查两个退避（只读）
     ipState   := ipStore.Peek(clientIP)
     acctState := acctStore.Peek(username)
     if policy.Blocked(ipState) || policy.Blocked(acctState) {
         → 返回 Denied
         ⛔ 不 Bump、不 Reset ——(乙)：否则攻击者持续打一个账号即可
            让计数无上限增长、退避指数拉长、账号被【永久锁死】
     }

④ 结算
     ok == false → ipStore.Bump + acctStore.Bump → Denied
     ok == true  → ipStore.Reset + acctStore.Reset → Allowed
```

**四条判据的落点**（互不替代）：

| 判据 | 在本设计中由什么保证 |
|---|---|
| ① 唯一调用点且支配所有返回 | ②在①之后、③之前，**所有返回路径都经过它** |
| ② 错误坍缩为 bool | `verify` 返回 `bool`，⛔ error 不逃出调用点 |
| ③ 绝对下界耗时 | 表驱动测试断言每条路径 ≥ 5ms |
| ④ 内容哨兵 | `LoginOutcome` 不带原因 ⇒ 所有失败同一个 `(码, 文案)` |

⚠️ **③ 与 ① 不可互相替代**：dummy 若是空串，①仍满足而 bcrypt 在 20ns 内返回 ——
**只有 ③ 抓得住「调用了但没干活」。**

---

## 五、密码：哈希、上限、工作量补齐

```go
// HashPassword ⛔ 必须显式拒绝超长口令。
//   bcrypt 上限 72 字节：73 字节起 GenerateFromPassword 返回错误。
//   ⛔ 不得原样抛出该错误（会变成 500），⛔ 也不得静默截断（口令后半段无效且无症状）。
func (g *Guard) HashPassword(plain string) (string, error)   // CodePasswordTooLong / TooShort
```

### 5.1 工作量补齐（消 cost 预言机）

**问题**：`DefaultCost` 升级后，存量行仍是旧 cost → 校验耗时不同 → **「快」唯一标识老账号**。
而 6.2 只在**登录成功**时重哈希，**休眠账号永不迁移** —— 预言机随时间**提纯**而非收敛。

**做法**：bcrypt 的 cost 是指数的（`cost N = 2^N` 轮）。

```
补跑次数 = 2^(目标cost − 存量cost) − 1
用【存量 cost 的 dummy hash】调用 CompareHashAndPassword
⇒ 总工作量 = 2^目标cost，与该行存的 cost 无关
```

**三方独立实测**（比值理论 4.00）：

| | cost10 | cost12 | 比值 | 补齐×4 后偏差 |
|---|---|---|---|---|
| geass-v3（9700X） | 36.10ms | 144.35ms | **4.00** | **+0.6%** |
| akasha | 36.53ms | 144.92ms | 3.97 | −0.0% |
| melete | 36ms | 145ms | ≈4.03 | — |

**为什么用 `Compare` 而不是 `Generate`**（akasha 提，与耗时无关）：
`Generate` 每次向 `crypto/rand` 取熵，登录高峰 N 倍熵消耗在容器化环境是不必要的风险面；
`Compare` 用预先算好的 dummy hash，无随机源依赖，且便于单测复现。

⚠️ **两条已知边界，如实声明**：

1. **存量 cost > 目标 cost 时补不了**（做不了负功）。
   **规则：`DefaultCost` 只增不减。**
   ⛔ 但**不得写成「不能降」** —— 若确须降低（如发现造成超时），
   代价是**对该批高 cost 账号强制重置密码**（范围仅限「cost 定高那段时期注册的账号」）。
2. **争用下未实测**：三次实测均为单机空载 x86。补齐**理论上**免疫 CPU 争用
   （它是真实计算，两条路径同幅变慢），**但那是推理不是实测**。
   → **列入第一批验收项：在集群实机 + 背景负载下量一次。**

### 5.2 dummy hash —— 第一档处置

```go
// ⛔ 不得把 dummy hash 写成常量字符串。
//    必须在【启动时】用当前 cost 现生成 ——
//    那样「dummy 的 cost 与目标 cost 不一致」这个缺陷【写不出来】。
//
// ⚠️ 若硬编码：cost 一升级，「不存在的用户」就成了唯一的快路径，
//    时序泄漏从 cost 维度换成【存在性】维度回来。
func (g *Guard) initDummy() error   // New() 内调用一次，不在请求路径上
```

---

## 六、退避策略（纯函数，可表驱动单测）

```go
// Policy 是纯函数，⛔ 不做 I/O、不看时钟以外的任何外部状态。
type Policy interface {
	Blocked(s FailureState, now time.Time) bool
}
```

⚠️ **本批默认策略 = 达阈值后拒绝**，⛔ **不做递增延迟**。

**理由**：任何「响应时间随账号状态变化」的机制**本身就是预言机** ——
而递增延迟的全部作用就是让响应时间随账号状态变化。**不是实现没修好，是目的与时序一致性对立。**
（判据同本案删 `PadToUpperBound` 那次。）
递增延迟保留为**可选、默认关**，开启即接受一个账号状态时序预言机。

⚠️ **代价如实写**：合法用户被锁时**看不出自己被锁了**，只看到「密码错误」。
这是真实的可用性损失。取舍理由：与「攻击者能读出任意账号的近期失败历史」相比，前者可接受。

⚠️ **计数必须对不存在的用户名同样记录** —— 否则账号计数器自己就是枚举预言机。
（这也决定了 key = 提交的字符串而非 `user_id`：不存在的用户名没有 id。）

---

## 七、错误码表（8.4）

| Code | 何时 | 对外 HTTP |
|---|---|---|
| `invalid_credentials` | **登录的【唯一】失败码** —— 密码错 / 用户不存在 / 处于退避中，全部同一个 | 401 |
| `client_ip_unavailable` | 信任源配置与实际链路不符（如 CF 头缺失） | 500 + 告警 |
| `admission_denied` | 注册准入拒绝 | 403 |
| `password_too_long` | > 72 字节 | 400 |
| `password_too_short` | < 最小长度 | 400 |
| `misconfigured` | 构造参数缺失 / 非法 | 构造期返回，服务不启动 |

⛔ **`invalid_credentials` 是登录路径唯一的失败码** —— 这条由 `LoginOutcome` 不携带原因
在结构上保证，⛔ 不依赖调用方自觉。

---

## 八、三家各自要实现什么

| | geass-v3 | melete | atlhyper |
|---|---|---|---|
| `FailureStore`（账号维度） | TiDB，**与 `users.username` 同排序规则**（实测为 `utf8mb4_general_ci`） | MySQL，同上 | SQLite，同上 |
| `FailureStore`（IP 维度） | Redis 或 TiDB（无折叠问题） | MySQL | SQLite |
| `ClientIPStrategy` | 库提供 `TrustCloudflare()` | 同 | 同 |
| `Admission` | 选一个（今天等价 `AdmitAll()`） | 选一个 | 选一个 |
| `LookupFunc` | 包 `userRepo.GetByUsername` | 各自 | 各自 |

⚠️ **三家的清理任务各自实现**（保留期须长于最长退避窗口）。

---

## 九、geass-v3 侧接入点（本仓，非本包）

| 位置 | 改动 |
|---|---|
| `internal/user/service/auth_service.go` `Login` | 换成 `guard.Login(...)`；⚠️ 现有 `user == nil → 直接 return` 那条路径**必须删除**（它绕过 bcrypt，是当前的时序预言机） |
| `internal/user/password/bcrypt.go` | `Hash` 补 72 字节上限；`Verify` 的错误坍缩收进本包 |
| `internal/user/api/auth_api.go` | 映射新错误码；⚠️ 现有「未匹配 → `internalErr`」会把联邦账号打成 **500**，须消除 |
| `internal/user/service/register_service.go` | 建号前过 `Admission` |
| `internal/gateway/account/oidc_service.go` | JIT 建号前过**同一个** `Admission` 实例 |

⚠️ **本表只是接入点清单，不含实施。** 建表 / 迁移 / 部署**须单独报批**。

---

## 十、本批验收项

1. 表驱动单测：`ClientIPStrategy` 各分支（含伪造 CF 头必须被忽略、头缺失必须报错）
2. **绝对下界测试**：每条返回路径实测耗时 ≥ 5ms（⛔ 基准不得取自被检查的路径）
3. **内容哨兵**：多组只在凭据内容上不同的输入 → 响应集合基数为 1
   ⚠️ 每组输入必须落在**互不相同的限流键**上，⛔ 不得靠「组数少于阈值」侥幸通过
4. **反向验证**：每条测试必须见过它红一次（含 dummy 换空串、去掉支配关系、复合键三种变异）
5. **争用下的补齐等价性**（5.1 边界 2）：集群实机 + 背景负载

---

*geass-v3 · 2026-09-04 · 待 atlhyper / melete / akasha 各审一轮*
