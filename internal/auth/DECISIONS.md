# auth 服务设计决策记录

> 起草日期: 2026-05-18
> 状态: 已实施
> 端口: 9000

## 跟 Java 旧版的差异

| Java endpoint | Go RPC | 备注 |
|---|---|---|
| POST `/token/issue` | `Sign` | 名称改为 Sign (跟 Verify 对称, 业内标准) |
| POST `/token/verify` | `Verify` | 过期 → 401 (Java 是 throw exception, 行为类似) |
| POST `/token/refresh` | ❌ **不做** | Mode B 下由 user.AuthService.Refresh 用 user_sessions 实现 |

## 决策汇总

| 决策点 | 选择 | 理由 |
|---|---|---|
| Refresh RPC | **不做** (Mode B) | 跟 CLAUDE.md L0 拓扑一致, 跟 OAuth2 标准一致, refresh_token 由 user_sessions 管理 |
| claims 类型 | `google.protobuf.Struct` (灵活) | JWT 标准 claims 是 JSON, 支持数字 (userId 必须能是 int 不被强转字符串) |
| Verify 过期场景 | 直接 401 | 决策 1 选不做 Refresh 后, 无需保留过期 token 的 claims (user.Refresh 用 user_sessions, 不依赖过期 access) |
| 算法 | HS256 | 跟 Java 一致, v1 简单 (单密钥 env) |
| 库 | golang-jwt/jwt/v5 | Go 社区主流, 类似 Java Nimbus |
| issuer | "geass-auth" | 跟 Java 一致 (`iss` claim) |
| Default TTL | 3600s (1h) | 跟 Java 一致 |

## 安全设计

| 风险 | 防御 |
|---|---|
| `alg=none` 攻击 | jwt.Codec.Decode 强制校验 `*SigningMethodHMAC`, 拒绝其他算法 |
| 弱密钥 | env `GEASS_JWT_SECRET` 必须 32+ 字节 (运维责任) |
| iss 伪造 | 接收方不验 iss (Auth 自己签自己验, 单 issuer) |
| Caller 试图伪造 iss/iat/exp | jwt.Codec.Encode 自动覆盖这些 reserved claim |

## 不做的功能 (v1 明确范围)

- ❌ Refresh (Mode B → user 服务管理)
- ❌ JWKS (HS256 无公钥分发, RS256 切换时再考虑)
- ❌ Token 黑名单 (吊销 = user 改 user_sessions.is_valid)
- ❌ RBAC (claims.role 由 user 写入, 业务层判断)
- ❌ Audience (aud) claim 校验 (单 audience 场景不需要)
- ❌ Key rotation (单密钥, 未来分布式时上 JWKS)

## 跟 user 服务的协作 (Mode B 完整流程)

详见 `internal/user/DECISIONS.md` 和 `internal/auth/README.md`。

简版: **auth 永远不调任何下游, 不查任何 DB**。它只是个"对 claims 做 HMAC 计算"的纯函数服务。
