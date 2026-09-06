# `pkg/localauth` 第一批 · 实现设计 **v2（交付版）**

> ⚠️ 2026-09-06 起本包已剥离为独立模块 `github.com/bukahou/gokit/localauth`（案卷 §38），本文是孵化期设计记录，路径以 gokit 仓为准。

> **来源**：cross-exam 005 交付清单第 20 节（用户 2026-09-04 批准范围）。
> **范围**：守卫 + 密码哈希 + 注册准入。**三个接口**。
> ⛔ 注册编排与找回属第二批 → `CodeStore` / `Mailer` / `RecoveryAddressResolver` **不在本批**。
> ⛔ 推迟项（`whoami`+三查 · `TrustPolicy{Assumes[]}` · 其余具名预设 · 一致性测试套件 ·
> `BreachChecker`）**条款保留、本批不做**。
>
> **v1 → v2**：atlhyper / melete / akasha 各审一轮，**两条阻塞级 + 八条修改全部采纳**。
> 变更清单见附录 A。**按 work 定的终止条件，本版即交付版，不再走复核轮。**

---

## 一、包结构

```
geass-v3/pkg/localauth/          ← 孵化处。从第一天按【外部包】写
├── doc.go          包边界 + 两条铁律
├── guard.go        Guard 构造 + Login 编排
├── clientip.go     ClientIPStrategy + TrustCloudflare()
├── admission.go    Admission + AdmitAll() / AdmitEmailDomains()
├── store.go        FailureStore + FailureState
├── memstore.go     内存实现（单副本 / 本地开发；⛔ 非生产）
├── password.go     Hash / verify / 工作量补齐 / dummy
├── policy.go       退避判定 —— 纯函数（含衰减与封顶）
├── errors.go       类型化错误码
└── *_test.go       表驱动单测
```

⛔ **`geass` 字样不得出现在本包任何文件中。** ⛔ **不 import 任何 `internal/` 类型。**

---

## 二、三个接口

### 2.1 `FailureStore` —— 笨存储

```go
// FailureStore 只存原始事实。⛔ 不含任何阈值、时长、判定结果。
//
// ⚠️ Bump 必须【原子】：读-改-写在多副本下有竞态，攻击者并发即可让计数丢失。
//
// ⚠️ 账号维度的 key 是【用户提交的原始字符串】。其 key 列必须与用户表的用户名列
//    使用【相同的排序规则】—— 否则 Alice 与 alice 落进两个桶而它们是同一个用户。
//    ⛔ 不要在 Go 侧自己做规范化：那是对数据库折叠规则的摹本，会漂移。
//
// ⛔ 而且：该排序规则必须在 DDL 里【显式钉死】，不得继承服务器默认值。
//    （melete 实例：schema 只写 DEFAULT CHARSET=utf8mb4 未写 COLLATE，
//      开发库 MySQL 8.0 与生产 TiDB 的服务器默认值不同 ⇒ 同一份 schema
//      在两边折叠规则不同，而【这个漂移没有任何症状】。）
//
// ⚠️ key 含用户提交的原文，须按【含 PII】对待：有保留期 · ⛔ 不进日志 · ⛔ 不进明文导出。
type FailureStore interface {
	Peek(ctx context.Context, key string) (FailureState, error)              // 只读
	Bump(ctx context.Context, key string, now time.Time) (FailureState, error) // 原子自增并返回新状态
	Reset(ctx context.Context, key string) error
}

// FailureState 是原始事实。⛔ 不含 lockedUntil —— 那会让退避曲线落进每个应用
// 各自的实现里，等于策略写三遍。
type FailureState struct {
	Count       int
	FirstFailAt time.Time
	LastFailAt  time.Time
}
```

**存储侧表形状**（各应用自建，4 列）：`key / count / first_fail_at / last_fail_at`。

⚠️ **保留期与清理**：key 空间可被攻击者任意扩张（每个随机用户名一行），必须有 TTL 清理。
**保留期须显著长于最长退避窗口** —— 否则清理抹掉退避状态 = 给攻击者免费重置。
⛔ **不得与其它表共用统一保留期。**

### 2.2 `ClientIPStrategy`

```go
// ⛔ 无默认值、无自动探测。构造 Guard 时必填。
type ClientIPStrategy interface {
	ClientIP(r *http.Request) (string, error)
}

// TrustCloudflare 用 CF-Connecting-IP。
// 假设：所有流量必经 Cloudflare，origin 不可被绕过直连。
// ⚠️ 该假设本包无法验证 —— 它是部署属性不是代码属性。
// 该头缺失时返回错误，⛔ 不静默回退到 RemoteAddr（回退会让限流键坍缩成
// 网关内网 IP，全体共用一个桶，一个攻击者即可拖垮所有人）。
func TrustCloudflare() ClientIPStrategy
```

⛔ 本批只实现 `TrustCloudflare()`。

### 2.3 `Admission`

```go
// Admission 是【两条入口共用】的准入层：自助注册与 OIDC 回调建号都必须过它。
// ⛔ 管理员建号显式绕过（管理员的权限本身就是那个准入决定），但须发审计事件。
type Admission interface {
	Admit(ctx context.Context, req AdmitRequest) error // nil = 放行
}

type AdmitRequest struct {
	Email    string // 自助注册：用户填的；OIDC：上游 claim（可能为空）
	Provider string // "" = 本地注册；否则上游名
	Subject  string // OIDC 的 sub；本地注册为空
}

func AdmitAll() Admission                        // 显式选择「谁都能注册」
func AdmitEmailDomains(domains ...string) Admission
```

⚠️ **`AdmitAll()` 必须存在**：若只提供「必须配白名单」，接入方会被迫写一条 `*` ——
**而 `*` 在日志里长得像一条真白名单，`AdmitAll()` 长得像一个决定。**

⚠️ **默认形态**（三类配置规则表 (b) 类）：自助注册开关**默认关**；
开启时必须显式传 `Admission`，**空白名单 = 拒绝所有**。

---

## 三、构造：必填参数

```go
// 四个安全关键参数【必填且无零值语义】—— 编译期强于运行期：
// 它让「未配置」这个决定必须在【写代码时】做出，而那是唯一有人在思考拓扑的时刻。
func New(
	ip ClientIPStrategy,
	adm Admission,
	ipStore FailureStore,   // IP 维度
	acctStore FailureStore, // 账号维度 —— ⚠️ 必须与 ipStore 分开
	opts ...Option,
) (*Guard, error)

func WithCost(c int) Option        // 构造期，默认 bcrypt.DefaultCost
func WithPolicy(p Policy) Option
func WithAuditHook(h AuditHook) Option
```

### 为什么两个 store 而不是一个复合键

| 键 | 轮换用户名（单 IP） | 轮换 IP（打单账号） |
|---|---|---|
| `IP` 单键 | ✅ 挡住 | ❌ 绕过 |
| `账号` 单键 | ❌ 绕过 | ✅ 挡住 |
| **`(IP, 账号)` 复合键** | ❌ **绕过** | ❌ **绕过** |

**复合键被两个维度的轮换分别绕开，严格弱于任一单键。** ⛔ 不得合并。

⚠️ 两个 store 可以是不同后端：账号维度必须与用户表同库（共享排序规则）；
IP 维度无折叠问题，Redis 可用。

---

## 四、登录守卫编排 ⭐ **v2 重写**

```go
type LookupFunc func(ctx context.Context, username string) (hash string, found bool, err error)
type LoginOutcome struct{ Allowed bool } // ⛔ 故意不含 retryAfter / 失败原因
```

```
① 解析 clientIP
     失败 → CodeClientIPUnavailable（处置见 §七），⛔ 不静默回退

②' 查 IP 退避 —— ⭐ v2 新增，在 bcrypt 之【前】
     Blocked(ipState) → 立即拒绝，⛔ 不烧 bcrypt
     依据：IP 不是凭据内容，提前拒绝不违反成对不变量
          （同 IP 下只在凭据内容上不同的两组输入，走的仍是完全相同的路径；
            不同 IP 之间的差异是攻击者自己造成的）

③ ⭐ 无条件跑【唯一一次】bcrypt —— 时序恒定
     hash, found, err := lookup(username)
     err != nil → CodeLookupUnavailable  ⭐ v2 新增，⛔ 不得并入 invalid_credentials
     !found     → hash = g.dummyHash（启动时按当前 cost 现生成）
     ok := verify(hash, password)        ← 含工作量补齐；错误在此坍缩为 bool

④ ⭐ 成功优先于账号退避 —— v2 新增
     ok == true → Reset(ip) + Reset(acct) → Allowed
     依据与代价见 §六「为什么成功优先」

⑤ 查账号退避（只读）
     Blocked(acctState) → Denied
     ⛔ 不 Bump、不 Reset ——(乙)：否则攻击者持续打一个账号即可让计数
        无上限增长、退避指数拉长、账号被永久锁死

⑥ 结算
     Bump(ip) + Bump(acct) → Denied
```

**⚠️ 显式声明：本编排对 CPU 的保护范围**（melete 要求，atlhyper 的 ②' 已缩小其范围）

| 维度 | 挡 CPU 吗 | 为什么 |
|---|---|---|
| **IP 维度** | ✅ **挡** | ②' 在 bcrypt 前早退 |
| **账号维度** | ❌ **不挡** | 账号是凭据内容，提前判定会造出「被锁的账号返回得快」这个预言机 |

**所以：`Policy` 挡的是猜测次数，账号维度不挡服务器算力。**
cost 12 时单请求 ~145ms；**分布式打不同账号的 CPU 防护只在 IP 维度与上游**
（CF 限流 / 连接数）。**这是一条与 `TrustCloudflare()` 同类的部署假设，
按本案纪律须显式声明，⛔ 不得隐含在编排顺序里。**

**四条判据的落点**（互不替代）：

| 判据 | 由什么保证 |
|---|---|
| ① 唯一调用点且支配所有返回 | ③ 在 ④⑤⑥ 之前，**所有凭据相关的返回路径都经过它** |
| ② 错误坍缩为 bool | `verify` 返回 `bool`，⛔ error 不逃出调用点 |
| ③ 绝对下界耗时 | 表驱动测试断言每条**凭据相关**路径 ≥ 5ms |
| ④ 内容哨兵 | `LoginOutcome` 不带原因 ⇒ 凭据相关失败同一个 `(码, 文案)` |

⚠️ **③ 与 ① 不可互相替代**：dummy 若是空串，① 仍满足而 bcrypt 在 20ns 内返回 ——
**只有 ③ 抓得住「调用了但没干活」。**

---

## 五、密码

```go
// ⛔ 必须显式拒绝超长口令。bcrypt 上限 72 字节。
// ⛔ 不得原样抛出（会变成 500）· ⛔ 不得静默截断（口令后半段无效且无症状）。
func (g *Guard) HashPassword(plain string) (string, error)
```

### 5.1 工作量补齐（消 cost 预言机）

**问题**：`DefaultCost` 升级后存量行仍是旧 cost → 校验耗时不同 → **「快」唯一标识老账号**。
6.2 只在**登录成功**时重哈希，**休眠账号永不迁移** —— 预言机随时间**提纯**而非收敛。

```
补跑次数 = 2^(目标cost − 存量cost) − 1
用【存量 cost 的 dummy hash】调用 CompareHashAndPassword
⇒ 总工作量 = 2^目标cost，与该行存的 cost 无关
```

**三方独立实测**（比值理论 4.00）：

| | cost10 | cost12 | 比值 | 补齐×4 偏差 |
|---|---|---|---|---|
| geass-v3（9700X） | 36.10ms | 144.35ms | **4.00** | **+0.6%** |
| akasha | 36.53ms | 144.92ms | 3.97 | −0.0% |
| melete | 36ms | 145ms | ≈4.03 | — |

**用 `Compare` 而非 `Generate`**：后者每次向 `crypto/rand` 取熵，登录高峰 N 倍熵消耗
在容器化环境是不必要的风险面；前者用预先算好的 dummy，无随机源依赖且便于单测复现。

⚠️ **两条已知边界**：

1. **存量 cost > 目标 cost 时补不了**（做不了负功）。**规则：`DefaultCost` 只增不减。**
   ⛔ **但不得写成「不能降」** —— 若确须降低，代价是**对该批高 cost 账号强制重置密码**。
   ⭐ **该批账号可枚举**（cost 明文在 `$2a$NN$` 前缀里，`WHERE hash LIKE '$2a$1x$%'`），
   **所以那是一个能先算出代价再决定的动作，不是盲跳。**
2. **争用下未实测**：三次实测均为单机空载 x86。补齐**理论上**免疫 CPU 争用
   （真实计算，两条路径同幅变慢），**但那是推理不是实测** → 列入验收项。

### 5.2 dummy hash —— 第一档处置

```go
// ⛔ 不得把 dummy hash 写成常量字符串。必须在【启动时】用当前 cost 现生成 ——
//    那样「dummy 的 cost 与目标 cost 不一致」这个缺陷【写不出来】。
// ⛔ 并且：不得增加任何【运行时】改 cost 的接口（如 SetCost）。
//    cost 与 dummy 同源于一次构造，加了运行时 setter 就把第一档降回第二档，
//    而那时没人会记得为什么不能加。
func (g *Guard) initDummy() error // New() 内调用一次，不在请求路径上
```

---

## 六、退避策略（纯函数）

```go
type Policy interface {
	Blocked(s FailureState, now time.Time) bool
}
```

### 6.1 ⭐ 衰减与封顶（v2 新增）

```go
// ⛔ 不得直接用 s.Count 判定。
//    (乙) 只挡住「一次退避期内计数无上限增长」，挡不住【跨周期累积】：
//    打 → Blocked → 等过期 → 再打一次 → count 更高 → Blocked 更久 → …
//    而 §2.1 的「保留期须显著长于最长退避窗口」意味着那一行在整个保留期内
//    都留着高 count ——【两条各自正确的规则，叠起来是单调累积】。
effective := min(s.Count, ceiling) - int(now.Sub(s.LastFailAt)/decayInterval)
if effective <= threshold { return false }
```

- **衰减**消除跨周期单调累积
- **封顶**（`ceiling`）消除「一次分布式突发造出按比例超长锁定窗口」——
  衰减是线性的，没有封顶则几千次突发 = 几千个衰减周期的锁定

**存储不变**（仍只存真实 count，笨存储）；**封顶只发生在 Policy 里**（策略进库）。

### 6.2 本批默认 = 达阈值拒绝，⛔ 不做递增延迟

**理由**：任何「响应时间随账号状态变化」的机制**本身就是预言机** ——
递增延迟的全部作用就是让响应时间随账号状态变化。**不是实现没修好，是目的与时序一致性对立。**
递增延迟保留为**可选、默认关**，开启即接受一个账号状态时序预言机。

### 6.3 ⭐ 为什么「成功优先于账号退避」（v2 新增，melete 报的阻塞项）

**v1 的顺序（⑤ 在 ④ 之前）有一个我没写出来的后果**：
账号处于退避中时，**合法用户输入【正确密码】也不会走到 Reset** ——
计数只能靠窗口自然过期，而攻击者在窗口一过补一次失败即重新压住。
**合法用户唯一的恢复途径是在「窗口过期」到「攻击者下一次失败」之间的缝隙里抢登进去**，
对自动化攻击者基本赢不了。**这是 004 二轮否掉硬锁定的那件事在账号维度上原样成立**：
键里没有来源，攻击者不需要凭据、不需要固定 IP、成本约等于零。

**v2 采纳 melete 的 ⓑ：把 ④「成功 → Reset → Allowed」提到账号退避判定之前。**

⚠️ **代价必须一并写明（melete 要求「代价声明必须是最小且完整的范围」）**：

> **拿对密码的人不受账号退避约束** —— 账号维度从「**锁定**」降为「**减速**」，
> 它只挡「不知道密码的人」。

**为什么这个代价可接受**：账号维度想挡的**正是**「不知道密码的人」；
而「拿着正确凭据的攻击者」（撞库）**本来就不在守卫库的能力范围内** ——
004 已定：撞库靠泄漏库比对 / MFA / 异常检测，**守卫库碰不到**。
**所以 ⓑ 没有让我们失去任何原本拥有的东西。**

⛔ **未采纳 ⓒ（`(来源, 账号)` 复合键）**：按 §三那张表，那等于放弃账号维度。

⚠️ **计数必须对不存在的用户名同样记录** —— 否则账号计数器自己就是枚举预言机。
（这也决定了 key = 提交的字符串而非 `user_id`：不存在的用户名没有 id。）

---

## 七、错误码表 ⭐ **v2 修订**

| Code | 何时 | 对外 | 备注 |
|---|---|---|---|
| `invalid_credentials` | **凡与凭据相关的失败** —— 密码错 / 用户不存在 / 账号退避中，全部同一个 | 401 | ⭐ v2 措辞修正，见下 |
| `client_ip_unavailable` | 信任源与实际链路不符（CF 头缺失） | **403** | ⭐ v2：不再是 500 |
| `lookup_unavailable` | `LookupFunc` 返回 err（数据库故障等） | 503 | ⭐ v2 新增 |
| `admission_denied` | 注册准入拒绝 | 403 | |
| `password_too_long` / `_short` | 口令长度 | 400 | |
| `misconfigured` | 构造参数缺失 / 非法 | 构造期返回，服务不启动 | |

**⭐ v2 措辞修正（melete 报）**：v1 写「`invalid_credentials` 是登录路径唯一的失败码」——
**与表本身冲突**：`client_ip_unavailable` 也从 `Login` 返回。
改为「**凡与凭据相关的失败，唯一码是 `invalid_credentials`**」——
免得验收项 3 的执行者按字面读去断言基数 1，而在配置故障时误报。
**它不构成凭据相关泄漏**（CF 头缺失与凭据无关，成对不变量不受影响）。

**⭐ v2 处置修正（atlhyper 报）**：`client_ip_unavailable` 原设计「500 + 告警」是
**一个免费的告警轰炸面** —— 不需要任何凭据，直连 origin 发一个不带 CF 头的请求
即可触发一次 500 和一次告警，**而告警被刷爆本身就是 DoS**（运维疲劳、真告警被淹）。
且 **5xx 的语义就是错的**：「请求没走预期链路」是请求问题不是服务器故障。

> **处置**：返回 **403**；告警区分两态 ——
> **持续缺失 = 配置错误**（启动后首批请求即可判定，**告警一次并保持**）；
> **个别缺失 = 疑似绕过**（拒绝，⛔ 不逐个告警）。
> ⚠️ 深层修法在网络层（origin 只接受 CF IP 段），**应用层拒绝只是兜底** ——
> 它其实是「不可绕过」这条部署前提被违反的**检测器**。

**⭐ `lookup_unavailable` 为什么必须独立（atlhyper 报）**：v1 伪代码把 `LookupFunc` 的
`err` 丢了，若数据库故障时走 dummy 分支，**故障期间所有登录静默失败**。
而它**不构成泄漏**（数据库故障不针对特定账号）。
⚠️ **更要紧的是可观测性**：没有独立码时，一次数据库故障在监控里长得跟
「所有人密码都输错了」一模一样 —— **一片正常的 401。**

**⭐ 锁定事件走 `AuditHook`（atlhyper 报）**：合法用户被锁却只看到「密码错误」，
**在故障处置压力下会以为是自己记错了密码** —— 浪费的是关键时间。
处置：**锁定事件经 `AuditHook` 发出，由应用决定怎么送**（带外通知）；
响应体仍保持唯一失败码，攻击者收不到通知，**故不泄漏**。
⚠️ `Mailer` 属第二批，**所以本批只提供 hook，不提供投递** —— 不违反「不得把推迟项加回来」。

---

## 八、三家各自要实现什么 ⭐ **v2 订正**

| | geass-v3 | melete | atlhyper |
|---|---|---|---|
| 账号维度 `FailureStore` | TiDB，与 `users.username` 同排序规则（实测 `utf8mb4_general_ci`） | MySQL/TiDB，**`utf8mb4_0900_ai_ci`** ⭐ v2 订正；⚠️ **须在 DDL 钉死**（现继承服务器默认值，MySQL 8.0 与 TiDB 不同） | SQLite，**默认 BINARY（大小写敏感）** ⭐ v2 补 |
| IP 维度 `FailureStore` | Redis 或 TiDB | MySQL | SQLite（不引 Redis） |
| `ClientIPStrategy` | 库提供 `TrustCloudflare()` | 同 | 同 |
| `Admission` | 选一个（今天等价 `AdmitAll()`） | 选一个 | 选一个 |
| `LookupFunc` | 包 `userRepo.GetByUsername` | 各自 | 各自 |
| 清理任务 | 各自实现（保留期须长于最长退避窗口） | 同 | 同 |

⭐ **同一条规则在三家产生不同但各自正确的行为** ——
atlhyper 的 SQLite 是 BINARY，`Alice` 与 `alice` 在它那里**本来就是两个账号**，
落两个桶是**正确的**。**这正是它被写成「与查找侧一致」而不是「统一做大小写折叠」的原因。**

---

## 九、geass-v3 侧接入点（本仓，非本包）

| 位置 | 改动 |
|---|---|
| `internal/user/service/auth_service.go` `Login` | 换成 `guard.Login(...)`；⚠️ 现有 `user == nil → 直接 return` **必须删除**（绕过 bcrypt，是当前的时序预言机）。⚠️ atlhyper 侧有完全相同的一条，已登记 |
| `internal/user/password/bcrypt.go` | `Hash` 补 72 字节上限；`Verify` 的错误坍缩收进本包 |
| `internal/user/api/auth_api.go` | 映射新错误码；⚠️ 现有「未匹配 → `internalErr`」会把联邦账号打成 **500**，须消除 |
| `internal/user/service/register_service.go` | 建号前过 `Admission` |
| `internal/gateway/account/oidc_service.go` | JIT 建号前过**同一个** `Admission` 实例 |

⚠️ **本表只是接入点清单。建表 / 迁移 / 部署须单独报批。**

---

## 十、本批验收项

1. 表驱动单测：`ClientIPStrategy` 各分支（伪造 CF 头必须被忽略 · 头缺失必须报错）
2. **绝对下界测试**：每条**凭据相关**返回路径实测 ≥ 5ms，⛔ 基准不得取自被检查的路径
3. **内容哨兵**：多组只在凭据内容上不同的输入 → 响应集合基数为 1
   ⚠️ 每组输入须落在**互不相同的限流键**上，⛔ 不得靠「组数少于阈值」侥幸
4. **反向验证**：每条测试必须见过它红一次（变异：dummy 换空串 · 去掉支配关系 · 复合键 ·
   ⭐ v2 新增：直接用 `s.Count` 不衰减 · ⭐ 账号退避判定放回 ④ 之前）
5. **争用下的补齐等价性**（§5.1 边界 2）：集群实机 + 背景负载
6. ⭐ **v2 新增**：DDL 中排序规则已显式钉死（`SHOW CREATE TABLE` 比对两列）

---

## 附录 A · v1 → v2 变更清单

| # | 来源 | 变更 |
|---|---|---|
| 1 | atlhyper 🔴 | IP 退避检查移到 bcrypt **之前**（§四 ②'）—— v1 静默地把 CPU 目标换掉了且未声明 |
| 2 | atlhyper | `client_ip_unavailable` 500→**403**，告警分持续/个别两态（§七） |
| 3 | atlhyper | 锁定事件走 `AuditHook`（`Mailer` 属第二批，本批只给 hook） |
| 4 | atlhyper | `LookupFunc` 的 `err` 分支 → 新增 `lookup_unavailable`（§四③、§七） |
| 5 | akasha 🔴 | 跨周期计数单调累积 → `Policy` 加**衰减**（§6.1） |
| 6 | **geass-v3** | 在衰减之上加**封顶** —— 单靠线性衰减挡不住分布式突发 |
| 7 | akasha | ⛔ 不得增加运行时改 cost 的接口（§5.2） |
| 8 | akasha | 边界 1 补「受影响账号**可枚举**」，使那条出路可先算代价（§5.1） |
| 9 | melete ⛔ | 账号退避下**正确密码无法解锁** → 采纳 ⓑ「成功优先」并**写明代价**（§6.3） |
| 10 | melete | 显式声明 CPU 保护范围（§四表）—— ⭐ 经 #1 后范围缩小一半，但仍须声明 |
| 11 | melete | §七「唯一失败码」措辞与表冲突 → 改「凡与凭据相关的失败」 |
| 12 | melete | §八 melete 排序规则订正为 `utf8mb4_0900_ai_ci`；**并加「须在 DDL 钉死」**（§2.1） |

⭐ **#1 与 #10 值得一记**：atlhyper 给了修法、melete 要求声明后果，
**两位各自看到一半 —— 合起来之后后果的范围缩小了一半，但仍须声明。**

---

*geass-v3 · v2 交付版 · 2026-09-04 · 三方各审一轮已完成，按终止条件不再走复核轮*
