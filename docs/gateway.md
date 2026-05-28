# gateway 服务 API

> **端口**: `8080` (唯一公网入口)
> **类型**: 反向代理 (httputil.ReverseProxy) + 验签 + 注入 metadata
> **说明**: gateway 不定义自己的 RPC, 所有路径**透明转发**到 5 个下游服务

## 通用 Header

### 公开 path

```
Content-Type: application/json
```

### 私有 path (需登录)

```
Content-Type: application/json
Authorization: Bearer <accessToken>     ← 必填
```

gateway 调 `auth.Verify` 验证 token, 然后**自动注入**以下 header 到下游:
- `X-User-Id: <userId>`
- `X-User-Role: <role>`
- `X-User-Name: <username>`

> 前端**不需要手动传** `x-user-id` — gateway 帮你做了。

### CORS

支持所有标准 origin, 暴露 `X-Token-Expired` (前端识别 token 过期):

```
Access-Control-Allow-Origin: <配置允许的 origin>
Access-Control-Allow-Credentials: true
Access-Control-Expose-Headers: X-Token-Expired
```

## Path 路由表

gateway 按 Connect path 的 service 前缀路由:

| 前缀 | 转发到 | 文档 |
|---|---|---|
| `/auth.v1.AuthService/*` | auth:9000 | [auth.md](./auth.md) |
| `/user.v1.*` | user:9001 (含 AuthService + UserService) | [user.md](./user.md) |
| `/media.*` | media:9002 (含 anime/drama/av/uraanime/album/tag) | [media.md](./media.md) |
| `/history.v1.*` | history:9003 | [history.md](./history.md) |
| `/favorite.v1.*` | favorite:9004 | [favorite.md](./favorite.md) |
| `/health` | gateway 自己 (健康检查, 200 "ok") | - |
| 其他 | → **404 not_found** | - |

## 公开 vs 私有 path 分类

### 公开 (无需 token)

| 类别 | path |
|---|---|
| auth 全部 | `/auth.v1.AuthService/*` (Sign / Verify) |
| user 登录注册 | `/user.v1.AuthService/*` (Login / Register / Logout / Refresh) |
| **media 全部** | `/media.*` (5 资源 + tag, 浏览不需登录) |
| user 邮件相关 | `/user.v1.UserService/ForgotPassword`<br>`/user.v1.UserService/ResetPassword`<br>`/user.v1.UserService/VerifyEmail` |

### 私有 (需 `Authorization: Bearer <token>`)

| 类别 | path |
|---|---|
| user 信息管理 | `/user.v1.UserService/*` (除上面 3 个公开的) |
| history 全部 | `/history.v1.HistoryService/*` |
| favorite 全部 | `/favorite.v1.FavoriteService/*` |

## 健康检查

**URL**: `GET http://localhost:8080/health`
**Response 200**: `ok`

---

## 调用示例 (Postman 配置)

### 公开 path: 浏览 anime

**Postman 设置**:
- Method: `POST`
- URL: `http://localhost:8080/media.anime.v1.AnimeService/GetByID`
- Headers: `Content-Type: application/json`
- Body (raw / JSON): `{"id":1}`

**响应**: 200, anime 完整 detail

---

### 公开 path: 注册

**Postman**:
- Method: `POST`
- URL: `http://localhost:8080/user.v1.AuthService/Register`
- Headers: `Content-Type: application/json`
- Body:
```json
{
  "username": "alice",
  "password": "pass1234",
  "nickname": "Alice",
  "email": "alice@example.com"
}
```

**响应**: `{ "user": { "id": "...", ... } }`

---

### 公开 path: 登录拿 token

**Postman**:
- Method: `POST`
- URL: `http://localhost:8080/user.v1.AuthService/Login`
- Headers: `Content-Type: application/json`
- Body:
```json
{
  "username": "alice",
  "password": "pass1234",
  "clientIp": "127.0.0.1",
  "deviceInfo": "Postman"
}
```

**响应**:
```json
{
  "accessToken": "eyJhbGc...",
  "refreshToken": "Q85L49...",
  ...
}
```

> ⭐ **Postman 技巧**: 用 Tests 脚本自动保存 token 到环境变量, 后续请求可引用:
> ```javascript
> pm.test("Save token", () => {
>   const json = pm.response.json();
>   pm.environment.set("accessToken", json.accessToken);
>   pm.environment.set("refreshToken", json.refreshToken);
> });
> ```

---

### 私有 path: 取当前用户信息

**Postman**:
- Method: `POST`
- URL: `http://localhost:8080/user.v1.UserService/GetInfo`
- Headers:
  - `Content-Type: application/json`
  - `Authorization: Bearer {{accessToken}}` ⭐ **核心**
- Body: `{}`

**响应**: `{ "user": { ... } }`

> 注意: 通过 gateway 调用时**不需要传 `x-user-id`**, gateway 验签后从 token claims 自动注入。

---

### 私有 path: 上报观看进度

**Postman**:
- Method: `POST`
- URL: `http://localhost:8080/history.v1.HistoryService/UpdateProgress`
- Headers:
  - `Content-Type: application/json`
  - `Authorization: Bearer {{accessToken}}`
- Body:
```json
{
  "mediaType": "anime",
  "mediaId": 1,
  "episode": 1,
  "watchDuration": 600,
  "totalDuration": 1440
}
```

**响应**:
```json
{
  "progressPercent": 41.67,
  "isCompleted": false
}
```

---

### 私有 path: 收藏切换 (心形按钮)

**Postman**:
- Method: `POST`
- URL: `http://localhost:8080/favorite.v1.FavoriteService/Toggle`
- Headers:
  - `Content-Type: application/json`
  - `Authorization: Bearer {{accessToken}}`
- Body: `{"mediaType":"anime","mediaId":1}`

**响应**: `{ "status": { "status": "added", "isFavorited": true } }` (第一次)

---

### Refresh token

**Postman**:
- Method: `POST`
- URL: `http://localhost:8080/user.v1.AuthService/Refresh`
- Headers: `Content-Type: application/json`
- Body:
```json
{ "refreshToken": "{{refreshToken}}" }
```

**响应**:
```json
{
  "accessToken": "<新 access>",
  "accessExpiresAt": "..."
}
```

> 前端拿到 401 + `X-Token-Expired: true` 时, 自动调 Refresh 拿新 token。

---

### Logout

**Postman**:
- Method: `POST`
- URL: `http://localhost:8080/user.v1.AuthService/Logout`
- Headers: `Content-Type: application/json`
- Body: `{"refreshToken":"{{refreshToken}}"}`

**响应**: `{}` (session 失效, refresh_token 后续无法使用)

---

## 错误响应

| HTTP | 场景 | 响应 |
|---|---|---|
| 200 | 成功 | RPC response |
| 401 | 未登录 / token 错 / token 过期 | `{"code":"unauthenticated","message":"..."}` |
| 401 + `X-Token-Expired: true` | 仅过期场景 | 前端识别后调 Refresh |
| 403 | 权限不足 (admin RPC 非 admin 调用) | `{"code":"permission_denied",...}` |
| 404 | path 未匹配任何下游 / 资源不存在 | `{"code":"not_found",...}` |
| 409 | 重复创建 (用户名 / 收藏已存在) | `{"code":"already_exists",...}` |
| 400 | 参数错 (mediaType 不在白名单等) | `{"code":"invalid_argument",...}` |
| 500 | DB / 下游错 | `{"code":"internal",...}` |

---

## Postman 推荐配置

### 1. 创建环境变量

| Variable | Initial Value |
|---|---|
| `baseUrl` | `http://localhost:8080` |
| `accessToken` | `` (登录后自动填) |
| `refreshToken` | `` |
| `userId` | `` |

### 2. Collection 顶层 Auth 设置 (大部分私有 RPC 共用)

- Type: Bearer Token
- Token: `{{accessToken}}`

之后所有 request 默认带 Bearer header, 公开 path 在 request 级别覆盖为 None Auth。

### 3. Pre-request Script (可选, 自动续期)

```javascript
const expiresAt = pm.environment.get("accessExpiresAt");
if (expiresAt && new Date(expiresAt) < new Date()) {
  pm.sendRequest({
    url: pm.environment.get("baseUrl") + "/user.v1.AuthService/Refresh",
    method: "POST",
    header: {"Content-Type": "application/json"},
    body: {mode:"raw", raw: JSON.stringify({refreshToken: pm.environment.get("refreshToken")})}
  }, (err, resp) => {
    const r = resp.json();
    pm.environment.set("accessToken", r.accessToken);
    pm.environment.set("accessExpiresAt", r.accessExpiresAt);
  });
}
```

---

## 跨服务调用拓扑

```
Postman / 前端
    │ HTTP/JSON
    ▼
┌─────────────────────────────────────┐
│  gateway:8080                        │
│   ├ CORS                             │
│   ├ Auth (调 auth.Verify, 注入 X-*)  │
│   └ ReverseProxy 按 path 前缀         │
└─────────────────────────────────────┘
    │            │           │           │           │
    ▼            ▼           ▼           ▼           ▼
  auth:9000  user:9001  media:9002  history:9003  favorite:9004
                            ▲                          ▲
                            └───┐                  ┌───┘
                                │ enrich           │ enrich
                                │ (history/favorite 调 media batchGet)
```

---

## 安全注意

| 风险 | 防御 |
|---|---|
| Origin 限制 | 生产环境 env `GEASS_GATEWAY_CORS_ORIGINS=https://geass.bukahou.com` (覆盖默认 `*`) |
| Token 泄漏 | refresh_token 长期 (30d), 必须 HTTPS, 客户端存 HttpOnly cookie 最佳 |
| Path 探测 | 未知 path 返 404, 不暴露内部 service 名称 |

> 详见 `internal/gateway/DECISIONS.md` 设计决策记录。
