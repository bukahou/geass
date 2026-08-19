# user 服务设计决策记录

> 起草日期: 2026-05-18
> 状态: 待实施 (优先级低于 history / favorite)

## 范围决定

**Stage 1 + 2 + 3 一次完整** (~20 RPC, 不分阶段切片)。

理由: Java 旧版功能严重缺失 (5 张 DB 表只用了 2 张), 一次性补齐到主流可用水平, 避免后续反复改 proto / DB schema。

## 关键决策清单

| 决策点 | 选择 | 理由 |
|---|---|---|
| 服务分组 | `user.v1.AuthService` + `user.v1.UserService` | 跟 Java 拆分一致, Auth (登录注册) 跟 User (信息管理) 语义分离 |
| 跨 auth 通信 | **gRPC (Connect-RPC)** | 跟 media 同 stack, 内网 mTLS, 不再走 HTTP REST |
| 密码哈希 | **仅 BCrypt** | 现代化, 不保留 SHA-256 兼容 (生产 DB 已全 BCrypt) |
| User struct 字段 | **DB 全 13 字段** | 修 Java 僵尸字段 (status / last_login_at / login_count) |
| stats / login_history 查询 | **Stage 1+2 一次做掉** | 14 RPC 提升到含 GetStats + ListLoginHistory |
| 服务端口 | 9001 | 按全局 CLAUDE.md 拓扑 |

## DB 表覆盖目标 (5/5, vs Java 2/5)

| 表 | Java 状态 | Go 目标 |
|---|---|---|
| users | ✅ 用了 (9/13 字段) | ✅ 全字段 |
| user_logins | ✅ 用了 | ✅ 用 + 新增 ListLoginHistory RPC |
| user_sessions | ❌ 空表 | ✅ 新建 Logout / Refresh / Sessions 管理 |
| user_settings | ❌ 空业务 | ✅ GetSettings / UpdateSettings |
| user_stats | ❌ 空业务 | ✅ GetStats |

## 预计 RPC 清单 (~20 个)

### user.v1.AuthService (4)

- `Login(username, password)` — 验密码 + 调 auth.Sign + 写 user_logins + 写 user_sessions
- `Register(username, password, nickname)` — 查重 + BCrypt + insert
- `Logout(refreshToken)` — 标记 user_sessions.is_valid = 0
- `Refresh(refreshToken)` — 验 refresh → 调 auth.Sign 出新 access token

### user.v1.UserService (16)

**基础信息 (4)**:
- `GetInfo(userId)`
- `Update(userId, name, email)`
- `UpdateRole(userId, role)` — admin only
- `UpdatePassword(userId, oldPwd, newPwd)`

**Session 管理 (3)**:
- `ListSessions(userId)` — "我的设备"
- `RevokeSession(sessionId)` — "踢出设备"
- `RevokeAllSessions(userId)` — "全部登出"

**偏好 (2)**:
- `GetSettings(userId)`
- `UpdateSettings(userId, patch)`

**统计 & 审计 (2)**:
- `GetStats(userId)` — 个人统计页 (总观看时长 / 各资源播放数 / streak)
- `ListLoginHistory(userId, page, pageSize)` — 安全审计

**邮箱 / 头像 / 找回密码 (4)**:
- `SendVerifyEmail(userId)`
- `VerifyEmail(userId, token)`
- `UpdateAvatar(userId, avatarUrl)` — 或者集成 S3 上传 URL
- `ForgotPassword(email)` + `ResetPassword(token, newPwd)`

**管理 (1)**:
- `ListUsers(page, pageSize, filter)` — admin only
- `BanUser(userId, status)` — admin only (status = active/inactive/banned)

## 跟 auth 服务的关系

user 是 auth 的**消费方** (Token Authority 模式):

```
user.Login → auth.Sign({userId, username, role}, ttl=604800) → 拿 JWT 返前端
user.Refresh → auth.Sign(...) 同上
其他 user RPC 不调 auth (gateway 已验签)
```

auth 服务 v1 范围严格限制为 2 RPC (Sign + Verify), 不扩展 (CLAUDE.md 约定)。

## 跟其他服务的依赖关系

**user 服务**:
- 调 auth (gRPC) — Sign token
- 不调 media / history / favorite (这些下游, user 是上游)

**依赖 user 的方**:
- gateway (调 user.* 提供前端 API)
- 理论上 history / favorite **不直接调 user** (架构上没必要, gateway 注入 user_id 给下游)

## 待办前置项

⚠️ user 服务实施需要先有 auth 服务 (Sign RPC) 可用。

当前 auth 状态: **未开发**。
所以 user 实施前需要先做 auth.v1.AuthService (Sign + Verify) — 但 auth 服务非常小, 不阻塞。

## 决策延后到实施时再细化的点

- ForgotPassword 的 email 发送机制 (走 SMTP / SendGrid / AWS SES?)
- VerifyEmail 的 token 存哪 (新建表 `email_verifications` vs Redis vs JWT 短 token?)
- 头像上传走哪 (atlhyper s3-static 桶? 上传走 user 服务还是前端直传 S3?)
- admin 权限检查 (role >= 9? 还是单独的 admin_roles 表?)
- Settings 字段是否对外开放全部 (light/dark/system theme 等)

## 跟 Java 行为差异 (需要前端适配)

- Login response 加 `refreshToken` 字段 (Java 没有)
- 新增 Logout 端点 (前端需主动调用)
- user_logins.ip_address 字段可能需要清洗 (Java 存了 `126.114.164.246,10.0.2.190` 这种内外双 IP, Go 是否要简化)

## TODO 实施前确认

- [ ] 生产 users 表 password 字段是否全部 BCrypt (`$2a$/$2b$/$2y$` 开头) — 验证后才能确认仅 BCrypt 方案
- [ ] auth 服务 Sign RPC 契约确定 (claims 结构 / ttl 单位 / 返回字段)
- [ ] user_sessions 设计: session_token 是否就是 access JWT (反范式) 还是独立 opaque token

---

## akasha 第三方登录接入 (2026-08-19)

### 关键决策

| 决策点 | 选择 | 理由 |
|---|---|---|
| 接入方式 | **换票式** | akasha 的三张票用完即弃, geass 签自己的 token。akasha 不可用时已登录用户完全无感 |
| 落点 | `AuthService.LoginWithIdentity`, 与 `Login` **并列** | 两条平等的认证路径, 而非主次关系 |
| 出口 | 抽出 `issueSession`, 两条路径**共用** | 让"出口只有一个"成为结构上的事实而非约定; 将来加风控/设备指纹不可能漏掉一条 |
| 账号关联 | **不认亲** —— identities 查不到就直接建号 | 按邮箱自动认亲 = 把安全责任委托给上游, 接 N 个上游时只要一个的邮箱验证有漏洞就被打穿 |
| 邮箱 | 拆 `email` / `upstream_email` 两列 | 前者是"用户向 geass 证明过的", 是找回密码的依据; 后者只是上游的说法。混在一起等于开一条账号接管通道 |
| 账号类型 | 显式 `auth_type` 列 | 不靠 `password <> ''` 隐式推断 —— 那是用字段的副作用表达另一个语义 |
| 建号 | users + identities **同一事务** | akasha 踩过: 分开插入时第二步失败会留下孤儿 user 行 |

### 红线

- ❌ **第三方账号不得进行任何密码相关操作** —— 不能设密码、找回密码、改邮箱
- ❌ **`upstream_email` 不得用于任何认证决策** —— 只能展示与发信
- ❌ **不得把 akasha 的 sub 外传或跨应用比对** —— 它是 pairwise 值, 只对 geass 有意义
- ❌ **不得信任 akasha 的 token 代表"有权限"** —— akasha 只做认证, 授权由 geass 自己判断

### 遗留待办

- [ ] **`translateRegisterConflict` 无测试覆盖**（2026-08-19 记）

  注册撞唯一索引时把错误翻译成 `ErrUsernameTaken` / `ErrEmailTaken` 的那段逻辑,
  目前**没有断言**。变异测试确认: 把它改回"原样上抛"不会让任何测试变红。

  已守住的是**下一层** —— `conflict_test.go` 验证 `errors.Is(err, gorm.ErrDuplicatedKey)`
  能命中（依赖 `pkg/gormdb` 的 `TranslateError`）。翻译逻辑本身没守住。

  没有立刻补的原因: `authService` 有 6 个依赖 (userRepo / sessionRepo / loginRepo /
  authClient / verifStore / mailer), 要测它得先造 6 个 mock 或引入 mock 框架 ——
  那是一次独立的投入, 不该夹在功能主线里做。

  补的时候顺带把 `LoginWithIdentity` 的分支也覆盖掉（老门客 / 新建号 / 并发复用 /
  封禁）, 它们同样只有 repository 层的保障。
