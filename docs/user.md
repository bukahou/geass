# user 服务 API

> **端口**: `9001`
> **业务**: 用户认证 + 信息管理 + Session + 偏好 + 统计 + 邮件
> **RPC 数**: **21** (AuthService 4 + UserService 17)
> **协议**: Connect-RPC = **HTTP POST + JSON** (Postman / curl 直接测试)

## 通用约定

```
Method: POST  (所有 RPC)
Content-Type: application/json
路径格式: /<package>.<service>/<method>
```

## Header 总览

### 公开 RPC (无需 Header)

`AuthService.*` (4 个) + `UserService.ForgotPassword` / `ResetPassword` / `VerifyEmail` (3 个)

### 私有 RPC (需 user_id)

| 调用方式 | 额外 Header |
|---|---|
| **直接调下游** (9001) | `x-user-id: <int64>` ⚠️ 必填 |
| **经 gateway** (8080) | `Authorization: Bearer <accessToken>` (gateway 自动注入 `x-user-id`) |

---

# 1. AuthService — 4 RPC

> Base URL: `http://localhost:9001/user.v1.AuthService/`
> **全部 4 个 RPC 无需 `x-user-id`** (用户此时未登录)

## 1.1 Login — 登录

**URL**: `POST http://localhost:9001/user.v1.AuthService/Login`

**说明**: 验密码 (BCrypt) → 调 `auth.Sign` 签 access_token → 生成 refresh_token (UUID, 30d) 入 `user_sessions` → 写 `user_logins` → 更新 `last_login_at` + `login_count+1`。

**Request**:
```json
{
  "username": "bukahou",
  "password": "password123",
  "clientIp": "192.168.0.117",
  "deviceInfo": "Chrome on macOS",
  "userAgent": "Mozilla/5.0..."
}
```

| 字段 | 必填 | 说明 |
|---|---|---|
| `username` | 是 | |
| `password` | 是 | 明文 (HTTPS 保护) |
| `clientIp` | 否 | 写 user_logins.ip_address |
| `deviceInfo` | 否 | 写 user_sessions.device_info |
| `userAgent` | 否 | 写 user_sessions.user_agent |

**Response 200**:
```json
{
  "accessToken": "eyJhbGciOiJIUzI1NiI...",
  "refreshToken": "Q85L49OqTP16pI2V56YX-coivUpi9y...",
  "accessExpiresAt": "2026-05-18T09:42:33Z",
  "refreshExpiresAt": "2026-06-17T08:42:33Z",
  "user": {
    "id": "1",
    "username": "bukahou",
    "name": "...",
    "email": "...",
    "role": 1,
    "status": "active",
    "loginCount": 42,
    "lastLoginAt": "..."
  }
}
```

**错误**:
| 场景 | HTTP | code | message |
|---|---|---|---|
| 用户名或密码错 | 401 | `unauthenticated` | `用户名或密码错误` (统一报错防枚举) |
| 用户被封禁 | 403 | `permission_denied` | `账号已被封禁` |

---

## 1.2 Register — 注册

**URL**: `POST http://localhost:9001/user.v1.AuthService/Register`

**说明**: 查重 (username UNIQUE) → BCrypt 哈希密码 → insert users (role=1, status=active, email_verified=false)。

**Request**:
```json
{
  "username": "newuser",
  "password": "password123",
  "nickname": "新用户",
  "email": "new@example.com"
}
```

| 字段 | 必填 | 约束 |
|---|---|---|
| `username` | 是 | ≥3 字符 |
| `password` | 是 | ≥6 字符 |
| `nickname` | 否 | 缺省 = username |
| `email` | 否 | 可选 (后续 SendVerifyEmail 用) |

**Response 200**:
```json
{
  "user": {
    "id": "240067",
    "username": "newuser",
    "name": "新用户",
    "email": "new@example.com",
    "role": 1,
    "status": "active",
    "emailVerified": false,
    "createdAt": "2026-05-18T...",
    "updatedAt": "..."
  }
}
```

**错误**:
| 场景 | HTTP | code |
|---|---|---|
| 用户名已存在 | 409 | `already_exists` |
| 密码长度不足 | 400 | `invalid_argument` |

---

## 1.3 Logout — 登出

**URL**: `POST http://localhost:9001/user.v1.AuthService/Logout`

**说明**: 标记 `user_sessions.is_valid = 0` (软删除, 保留审计)。幂等 — refresh_token 不存在也返成功。

**Request**:
```json
{
  "refreshToken": "Q85L49OqTP16pI2V56YX-coivUpi9y..."
}
```

**Response 200**: `{}`

---

## 1.4 Refresh — 刷新 access_token

**URL**: `POST http://localhost:9001/user.v1.AuthService/Refresh`

**说明**: 验证 `user_sessions.refresh_token` 是否 valid + 未过期 → 调 `auth.Sign` 签新 access_token。**不换 refresh_token** (refresh 也轮转走另一套流程, v1 不做)。

**Request**:
```json
{
  "refreshToken": "Q85L49OqTP16pI2V56YX-coivUpi9y..."
}
```

**Response 200**:
```json
{
  "accessToken": "eyJhbGciOiJIUzI1NiI...",
  "accessExpiresAt": "2026-05-18T10:42:33Z"
}
```

**错误**:
| 场景 | HTTP | code |
|---|---|---|
| refresh_token 无效 / 过期 / 已 revoke | 401 | `unauthenticated` |
| 用户被封禁 | 403 | `permission_denied` |

---

# 2. UserService — 17 RPC

> Base URL: `http://localhost:9001/user.v1.UserService/`

## 2.1 GetInfo — 取当前用户信息

**URL**: `POST http://localhost:9001/user.v1.UserService/GetInfo`

**Header**: `x-user-id: <int>` ⚠️ 必填

**Request**: `{}`

**Response 200**:
```json
{
  "user": {
    "id": "1",
    "username": "bukahou",
    "name": "...",
    "email": "...",
    "avatarUrl": "...",
    "avatar": "",
    "status": "active",
    "lastLoginAt": "2026-05-18T...",
    "loginCount": 42,
    "emailVerified": true,
    "role": 1,
    "createdAt": "...",
    "updatedAt": "..."
  }
}
```

**错误**: 用户不存在 → `not_found` (404)

---

## 2.2 Update — 更新 name / email

**URL**: `POST http://localhost:9001/user.v1.UserService/Update`

**Header**: `x-user-id: <int>`

**Request**:
```json
{
  "name": "新名字",
  "email": "new@example.com"
}
```

**Response 200**:
```json
{
  "user": { "id": "1", "name": "新名字", "email": "new@example.com", ... }
}
```

**错误**: 用户不存在 → `not_found`

---

## 2.3 UpdatePassword — 改密码

**URL**: `POST http://localhost:9001/user.v1.UserService/UpdatePassword`

**Header**: `x-user-id: <int>`

**说明**: 验旧密码 (BCrypt) → 哈希新密码 → update。

**Request**:
```json
{
  "oldPassword": "oldpass",
  "newPassword": "newpass123"
}
```

**Response 200**: `{}`

**错误**:
| 场景 | HTTP | code |
|---|---|---|
| 旧密码错 | 401 | `unauthenticated` |
| 新密码长度不足 (<6) | 400 | `invalid_argument` |
| 用户不存在 | 404 | `not_found` |

---

## 2.4 UpdateRole — 改用户角色 ⭐ (admin only)

**URL**: `POST http://localhost:9001/user.v1.UserService/UpdateRole`

**Header**: `x-user-id: <admin int>` (调用者 role ≥ 9)

**Request**:
```json
{
  "targetUserId": 240067,
  "role": 9
}
```

**Response 200**: `{}`

**错误**:
| 场景 | HTTP | code |
|---|---|---|
| 调用者非 admin | 403 | `permission_denied` |
| target 用户不存在 | 404 | `not_found` |

---

## 2.5 ListSessions — 列出我的活跃 session

**URL**: `POST http://localhost:9001/user.v1.UserService/ListSessions`

**Header**: `x-user-id: <int>`

**说明**: 列当前用户全部 `is_valid=1 AND expires_at > NOW()` 的 session。前端"我的设备"页用。

**Request**: `{}`

**Response 200**:
```json
{
  "items": [
    {
      "id": "100",
      "userId": "1",
      "deviceInfo": "Chrome on macOS",
      "ipAddress": "192.168.0.117",
      "userAgent": "Mozilla/5.0...",
      "expiresAt": "2026-06-17T...",
      "createdAt": "...",
      "lastActiveAt": "...",
      "isValid": true
    }
  ]
}
```

> `sessionToken` / `refreshToken` 不返 (敏感)。

---

## 2.6 RevokeSession — 踢出指定设备

**URL**: `POST http://localhost:9001/user.v1.UserService/RevokeSession`

**Header**: `x-user-id: <int>`

**说明**: 标记某 session `is_valid=0`。

**Request**: `{"sessionId": 100}`

**Response 200**: `{}`

**错误**: session 不存在 / 已失效 → `not_found`

---

## 2.7 RevokeAllSessions — 全部登出 (所有设备)

**URL**: `POST http://localhost:9001/user.v1.UserService/RevokeAllSessions`

**Header**: `x-user-id: <int>`

**Request**: `{}`

**Response 200**: `{}`

---

## 2.8 GetSettings — 取偏好

**URL**: `POST http://localhost:9001/user.v1.UserService/GetSettings`

**Header**: `x-user-id: <int>`

**说明**: 用户未设置过时返默认值 (**不写库**, lazy create)。

**Request**: `{}`

**Response 200**:
```json
{
  "settings": {
    "userId": "1",
    "language": "zh",
    "theme": "system",
    "autoplay": true,
    "defaultQuality": "auto",
    "volumeLevel": 80,
    "playbackSpeed": 1.0,
    "showSubtitles": true,
    "subtitleLanguage": "zh",
    "notificationsEnabled": true
  }
}
```

---

## 2.9 UpdateSettings — 更新偏好 (PUT 整体替换)

**URL**: `POST http://localhost:9001/user.v1.UserService/UpdateSettings`

**Header**: `x-user-id: <int>`

**说明**: ON DUPLICATE KEY UPDATE (Upsert), 不存在则 insert。

**Request**:
```json
{
  "settings": {
    "language": "ja",
    "theme": "dark",
    "autoplay": false,
    "defaultQuality": "1080p",
    "volumeLevel": 60,
    "playbackSpeed": 1.5,
    "showSubtitles": true,
    "subtitleLanguage": "en",
    "notificationsEnabled": false
  }
}
```

| 字段 | 取值示例 |
|---|---|
| `language` | `zh` / `ja` / `en` |
| `theme` | `light` / `dark` / `system` |
| `defaultQuality` | `auto` / `1080p` / `720p` / `480p` |
| `volumeLevel` | 0-100 |
| `playbackSpeed` | 0.5 / 1.0 / 1.25 / 1.5 / 2.0 |

**Response 200**:
```json
{
  "settings": { ... 更新后的完整字段 ... }
}
```

---

## 2.10 GetStats — 取观影统计

**URL**: `POST http://localhost:9001/user.v1.UserService/GetStats`

**Header**: `x-user-id: <int>`

**说明**: 无数据返默认零值 (lazy create, 不写库)。

**Request**: `{}`

**Response 200**:
```json
{
  "stats": {
    "userId": "1",
    "totalWatchTime": 12345,
    "totalPlays": 256,
    "animeCount": 100,
    "avCount": 30,
    "uraAnimeCount": 20,
    "threedCount": 0,
    "musicCount": 50,
    "favoriteCount": 18,
    "lastWatchDate": "2026-05-18",
    "mostWatchedGenre": "异世界",
    "streakDays": 7,
    "longestStreak": 30
  }
}
```

> v1 此 RPC 只读, 实际统计写入由 history / favorite 反向更新 (v1 暂未实现)。

---

## 2.11 ListLoginHistory — 登录历史 (安全审计)

**URL**: `POST http://localhost:9001/user.v1.UserService/ListLoginHistory`

**Header**: `x-user-id: <int>`

**说明**: 分页查 user_logins, 按 `login_time DESC`。

**Request**:
```json
{
  "page": 1,
  "pageSize": 20
}
```

**Response 200**:
```json
{
  "page": {
    "items": [
      {
        "id": "390398",
        "userId": "1",
        "loginTime": "2026-04-25T08:56:15Z",
        "logoutTime": null,
        "ipAddress": "126.114.164.246",
        "deviceInfo": "Chrome on macOS",
        "loginStatus": "成功",
        "failureReason": ""
      },
      {
        "id": "390397",
        "userId": "1",
        "loginTime": "2026-04-25T08:55:58Z",
        "ipAddress": "127.0.0.1",
        "loginStatus": "失败",
        "failureReason": "密码错误"
      }
    ],
    "total": "100",
    "page": 1,
    "pageSize": 20
  }
}
```

---

## 2.12 SendVerifyEmail — 发邮箱验证邮件

**URL**: `POST http://localhost:9001/user.v1.UserService/SendVerifyEmail`

**Header**: `x-user-id: <int>` ⚠️ 必填 (给当前用户的 email 发)

**说明**: 生成 32B token 存 `verification.Store` (24h TTL) → 发邮件含链接 `{FRONTEND_URL}/verify-email?token=<token>`。

**Mailer 配置**:
- 开发期 `GEASS_USER_MAILER=noop` → token 进 console 日志
- 生产期 `GEASS_USER_MAILER=smtp` → 真发 Gmail/SES 等

**Request**: `{}`

**Response 200**: `{}`

**错误**:
| 场景 | HTTP | code |
|---|---|---|
| 用户未设 email | 400 | `invalid_argument` |
| 用户不存在 | 404 | `not_found` |

---

## 2.13 VerifyEmail — 用 token 验证邮箱

**URL**: `POST http://localhost:9001/user.v1.UserService/VerifyEmail`

**Header**: **无需 `x-user-id`** (前端从邮件链接 query string 拿 token, 此时可能未登录)

**说明**: 校验 token → update `users.email_verified=true` → 删 token (防重放)。

**Request**:
```json
{
  "token": "abc-DEF_123-base64url-..."
}
```

**Response 200**: `{}` (`users.email_verified = true`)

**错误**: token 无效 / 过期 → `invalid_argument` (400)

---

## 2.14 ForgotPassword — 发密码重置邮件

**URL**: `POST http://localhost:9001/user.v1.UserService/ForgotPassword`

**Header**: **无需 `x-user-id`** (用户忘记密码无法登录)

**说明**: 即使 email 不存在也返 200 (**防用户枚举**, OWASP 标准)。匹配到用户则生成 token 发邮件含 `{FRONTEND_URL}/reset-password?token=<token>` (1h TTL)。

**Request**:
```json
{
  "email": "user@example.com"
}
```

**Response 200**: `{}` (无论 email 是否存在)

---

## 2.15 ResetPassword — 用 token 重置密码

**URL**: `POST http://localhost:9001/user.v1.UserService/ResetPassword`

**Header**: **无需 `x-user-id`**

**说明**: 校验 token → BCrypt 哈希新密码 → update users → 删 token → **revoke 该用户所有 session** (强制重新登录)。

**Request**:
```json
{
  "token": "abc-DEF_123-base64url-...",
  "newPassword": "newpass123"
}
```

**Response 200**: `{}`

**错误**:
| 场景 | HTTP | code |
|---|---|---|
| token 无效 / 过期 | 400 | `invalid_argument` |
| 新密码长度不足 (<6) | 400 | `invalid_argument` |

---

## 2.16 ListUsers — 用户列表 ⭐ (admin only)

**URL**: `POST http://localhost:9001/user.v1.UserService/ListUsers`

**Header**: `x-user-id: <admin int>` (调用者 role ≥ 9)

**Request**:
```json
{
  "page": 1,
  "pageSize": 20,
  "statusFilter": "active"
}
```

| `statusFilter` 取值 | 含义 |
|---|---|
| `""` (空字符串) | 全部 |
| `"active"` | 仅活跃 |
| `"inactive"` | 未激活 |
| `"banned"` | 已封禁 |

**Response 200**:
```json
{
  "page": {
    "items": [
      {"id": "1", "username": "bukahou", "status": "active", "role": 1, ...},
      {"id": "2", "username": "alice", "status": "banned", "role": 1, ...}
    ],
    "total": "240067",
    "page": 1,
    "pageSize": 20
  }
}
```

**错误**: 调用者非 admin → `permission_denied` (403)

---

## 2.17 BanUser — 封禁/解封 用户 ⭐ (admin only)

**URL**: `POST http://localhost:9001/user.v1.UserService/BanUser`

**Header**: `x-user-id: <admin int>`

**说明**: 更新 `users.status`。封禁时**自动 revoke 该用户所有 session** (踢出在线设备)。

**Request**:
```json
{
  "targetUserId": 240067,
  "status": "banned"
}
```

| `status` 取值 | 行为 |
|---|---|
| `"active"` | 解封 (重新激活) |
| `"inactive"` | 临时禁用 |
| `"banned"` | 封禁 + revoke 全部 session |

**Response 200**: `{}`

**错误**:
| 场景 | HTTP | code |
|---|---|---|
| 非 admin | 403 | `permission_denied` |
| `status` 不在白名单 | 400 | `invalid_argument` |
| target 用户不存在 | 404 | `not_found` |

---

## 完整使用流程

```bash
hdr='Content-Type: application/json'

# 1. 注册
curl -X POST http://localhost:9001/user.v1.AuthService/Register \
  -H "$hdr" \
  -d '{"username":"alice","password":"pass1234","email":"alice@example.com"}'

# 2. 登录拿 token
LOGIN=$(curl -sS -X POST http://localhost:9001/user.v1.AuthService/Login \
  -H "$hdr" \
  -d '{"username":"alice","password":"pass1234","clientIp":"127.0.0.1","deviceInfo":"curl"}')
USER_ID=$(echo "$LOGIN" | python3 -c "import sys,json;print(json.load(sys.stdin)['user']['id'])")
REFRESH=$(echo "$LOGIN" | python3 -c "import sys,json;print(json.load(sys.stdin)['refreshToken'])")

# 3. 用 x-user-id 调私有 RPC
curl -X POST http://localhost:9001/user.v1.UserService/GetInfo \
  -H "$hdr" -H "x-user-id: $USER_ID" -d '{}'

# 4. 更新偏好
curl -X POST http://localhost:9001/user.v1.UserService/UpdateSettings \
  -H "$hdr" -H "x-user-id: $USER_ID" \
  -d '{"settings":{"language":"ja","theme":"dark","volumeLevel":60,"playbackSpeed":1.5,"defaultQuality":"1080p","showSubtitles":true,"subtitleLanguage":"en","notificationsEnabled":true,"autoplay":true}}'

# 5. 取统计 / 登录历史
curl -X POST http://localhost:9001/user.v1.UserService/GetStats \
  -H "$hdr" -H "x-user-id: $USER_ID" -d '{}'

curl -X POST http://localhost:9001/user.v1.UserService/ListLoginHistory \
  -H "$hdr" -H "x-user-id: $USER_ID" -d '{"page":1,"pageSize":10}'

# 6. 刷新 token
curl -X POST http://localhost:9001/user.v1.AuthService/Refresh \
  -H "$hdr" -d "{\"refreshToken\":\"$REFRESH\"}"

# 7. 登出
curl -X POST http://localhost:9001/user.v1.AuthService/Logout \
  -H "$hdr" -d "{\"refreshToken\":\"$REFRESH\"}"
```

## 经 gateway 测试

把 `http://localhost:9001` 替换为 `http://localhost:8080`, **私有 RPC 用 `Authorization: Bearer <accessToken>` 替代 `x-user-id`**:

```bash
# 公开 path (Register/Login 等) 不变
curl -X POST http://localhost:8080/user.v1.AuthService/Login \
  -H "Content-Type: application/json" \
  -d '{"username":"alice","password":"pass1234"}'

# 私有 path 改用 Bearer
curl -X POST http://localhost:8080/user.v1.UserService/GetInfo \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <accessToken>" \
  -d '{}'
```

详见 [gateway.md](./gateway.md)。

## Postman 配置

| Variable | Value |
|---|---|
| `userBase` | `http://localhost:9001` (直接调) 或 `http://localhost:8080` (经 gateway) |
| `userId` | `1` (登录后 user.id) |
| `accessToken` | `` (Login 后自动填) |
| `refreshToken` | `` (Login 后自动填) |

### 自动保存 token 的 Test 脚本 (放在 Login RPC)

```javascript
const json = pm.response.json();
pm.environment.set("accessToken", json.accessToken);
pm.environment.set("refreshToken", json.refreshToken);
pm.environment.set("userId", json.user.id);
```

## 跨服务依赖

```
user(9001) ──调──→ auth(9000)  (Login + Refresh 时调 auth.Sign)
              ↓
           DB users / user_sessions / user_settings / user_stats / user_logins (5 张表全覆盖)
```

不调 media / history / favorite (反向依赖, 不会循环)。

## DB 表使用情况 (vs Java 旧版)

| 表 | Java | Go v1 |
|---|:---:|:---:|
| `users` (主表 13 字段) | 用了 9 字段 | ✅ 全 13 字段 |
| `user_logins` (登录历史) | ✅ | ✅ |
| `user_sessions` (refresh_token + 多设备) | ❌ 空表 | ✅ 全用 |
| `user_settings` (偏好) | ❌ 空业务 | ✅ Get + Update |
| `user_stats` (观影统计) | ❌ 空业务 | ✅ 只读 GetStats |

Go v1 覆盖 5/5 表, Java 旧版只用了 2/5。
