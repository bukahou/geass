# auth — JWT Token Factory 服务

`auth.v1.AuthService`. **纯无状态** JWT 签发 + 验证服务 (L0 横切 capability)。

## 跟其他服务的核心差异

| 维度 | auth | media / history / favorite |
|---|---|---|
| **DB** | ❌ 无 | ✅ 有 (GORM) |
| **下游 client** | ❌ 无 | ✅ 有 (调 media 等) |
| **业务表** | ❌ 无 | ✅ anime / history / favorites 等 |
| **状态** | 只一个 JWT_SECRET (env→内存) | 用户数据 / 收藏关系 / 播放历史 |
| **复杂度** | 极简 (2 RPC) | 中-高 |

## 2 RPC

| RPC | 入参 | 返回 | 说明 |
|---|---|---|---|
| `Sign` | claims (Struct) + ttl_seconds | token + iat + exp + 最终 claims | 签发, ttl=0 用默认值 |
| `Verify` | token | claims + iat + exp | 验签, 失败/过期 → 401 |

## 算法 + 库

- **HS256** (HMAC-SHA256, 对称密钥) — 跟 Java 旧版一致
- **`github.com/golang-jwt/jwt/v5`** — Go 社区主流 JWT 库

## 跟 user 服务的协作 (Mode B 完整流程)

```
1. user.Login → 验密码 → 调 auth.Sign(claims={userId, role}, ttl=3600) → access_token
2. user 生成 refresh_token (UUID), insert user_sessions (expires_at=now+30d)
3. user 返 {access_token, refresh_token, user} 给前端
4. ... access 过期后 ...
5. user.Refresh(refresh_token) → 查 user_sessions → 调 auth.Sign 出新 access
```

**auth 永远不调用任何下游, 不查任何 DB**。

## 不做的功能 (v1 范围明确排除)

- ❌ Refresh (由 user 服务管 user_sessions 实现)
- ❌ JWKS (HS256 用对称密钥, 无公钥分发)
- ❌ Token 黑名单 (吊销 = user 改 user_sessions.is_valid)
- ❌ RBAC (角色信息放 claims, 业务层判断)

## 调用样例

```bash
# 签发
curl -X POST http://localhost:9000/auth.v1.AuthService/Sign \
  -H 'Content-Type: application/json' \
  -d '{"claims":{"userId":1,"username":"bukahou","role":1},"ttlSeconds":3600}'

# 验证
curl -X POST http://localhost:9000/auth.v1.AuthService/Verify \
  -H 'Content-Type: application/json' \
  -d '{"token":"eyJhbGc..."}'
```

## 安全注意

- 生产**必须**注入强随机密钥到 `GEASS_JWT_SECRET` (建议 32+ 字节, K8s Secret 管理)
- 默认 dev 密钥 (`dev-only-unsafe-key-...`) 不安全, 仅供本地
- 验签强制校验 `alg=HS256`, 防 `alg=none` 攻击
