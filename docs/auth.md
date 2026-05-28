# auth 服务 API

> **端口**: `9000`
> **业务**: JWT Token Factory (纯无状态, 无 DB)
> **RPC 数**: **2**
> **协议**: Connect-RPC = **HTTP POST + JSON** (Postman / curl 直接测试)

## 通用约定

```
Method: POST  (所有 RPC)
Content-Type: application/json
路径格式: /<package>.<service>/<method>
```

**全部 RPC 无需 `x-user-id` / `Authorization`** (auth 是底层基础设施, 不验签自己)。

> 业务调用方: 通常只有 user 服务 (Login/Refresh 内部调) 和 gateway (验签) 调 auth。前端不直接调。

---

# 1. AuthService — 2 RPC

> Base URL: `http://localhost:9000/auth.v1.AuthService/`

## 1.1 Sign — 签发 JWT Token

**URL**: `POST http://localhost:9000/auth.v1.AuthService/Sign`

**说明**: 用 HMAC-SHA256 + `JWT_SECRET` 签发 token。service 自动注入 `iss=geass-auth` / `iat=now` / `exp=now+ttl`。caller 试图传 `iss`/`iat`/`exp`/`nbf` 会被强制覆盖。

**Request**:
```json
{
  "claims": {
    "userId": 1,
    "username": "bukahou",
    "role": 1
  },
  "ttlSeconds": 3600
}
```

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `claims` | object (Struct) | 是 | 用户自定义 claims (任意 JSON object) |
| `ttlSeconds` | int64 | 否 | 0 = 用服务端默认 3600s (1h) |

**Response 200**:
```json
{
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJleHAiOjE3NzkwOTU1MzUsImlhdCI6MTc3OTA5MTkzNSwiaXNzIjoiZ2Vhc3MtYXV0aCIsInJvbGUiOjEsInVzZXJJZCI6MSwidXNlcm5hbWUiOiJidWthaG91In0.KnnzG3qIqCV5iqvDcG8V5pyPUPouCiUHcBFffgXfqO4",
  "issuedAt": "2026-05-18T08:12:15Z",
  "expiresAt": "2026-05-18T09:12:15Z",
  "claims": {
    "iss": "geass-auth",
    "iat": 1779091935,
    "exp": 1779095535,
    "userId": 1,
    "username": "bukahou",
    "role": 1
  }
}
```

**错误**: 无业务错 (claims 类型错或 secret 缺失 → 500)

---

## 1.2 Verify — 验证 JWT Token

**URL**: `POST http://localhost:9000/auth.v1.AuthService/Verify`

**说明**: 校验 HMAC 签名 + 过期时间。失败统一 `401 unauthenticated`, 通过 message 区分签名错和过期。

**Request**:
```json
{
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
}
```

**Response 200** (验签通过):
```json
{
  "claims": {
    "iss": "geass-auth",
    "iat": 1779091935,
    "exp": 1779095535,
    "userId": 1,
    "username": "bukahou",
    "role": 1
  },
  "issuedAt": "2026-05-18T08:12:15Z",
  "expiresAt": "2026-05-18T09:12:15Z"
}
```

**错误**:
| 场景 | HTTP | code | message |
|---|---|---|---|
| 签名错 / 格式错 / 算法不匹配 | 401 | `unauthenticated` | `token 无效` |
| 过期 | 401 | `unauthenticated` | `token 已过期` |

---

## Postman 配置

| Variable | Value |
|---|---|
| `authBase` | `http://localhost:9000` |

Request URL 模板: `{{authBase}}/auth.v1.AuthService/<Method>`

## 安全设计

| 风险 | 防御 |
|---|---|
| `alg=none` 攻击 | 强制 `*SigningMethodHMAC` 算法校验 |
| caller 伪造 `iss/iat/exp/nbf` | service 强制覆盖 |
| 弱密钥 | `GEASS_JWT_SECRET` 运维责任, 生产 ≥32 字节 |

## v1 范围明确不做

- ❌ Refresh (由 `user.v1.AuthService.Refresh` 用 `user_sessions` 实现, 见 [user.md](./user.md))
- ❌ JWKS (HS256 对称密钥, 无公钥分发)
- ❌ 黑名单 (吊销 = user 改 `user_sessions.is_valid`)

## 经 gateway 测试

```
POST http://localhost:8080/auth.v1.AuthService/Sign
```

`http://localhost:9000` 替换为 `http://localhost:8080`, 无需 token (auth 全部公开)。
