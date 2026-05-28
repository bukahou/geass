# geass-go API 文档

> 6 个微服务, 总 RPC 数 **117**, 全部走 Connect-RPC (HTTP POST + JSON)。

## 通用约定

| 项目 | 值 |
|---|---|
| HTTP 方法 | **全部 POST** |
| 标准 Header | `Content-Type: application/json` |
| Path 格式 | `/<package>.<service>/<method>`, 如 `/auth.v1.AuthService/Sign` |
| Body | JSON |
| 成功响应 | `200`, body 是 RPC response message |
| 错误响应 | 对应 HTTP code (4xx/5xx) + `{ "code": "<connect_code>", "message": "..." }` |

## 端口分配

| 服务 | 端口 | 文档 |
|---|---:|---|
| **gateway** (唯一公网入口) | **8080** | [gateway.md](./gateway.md) |
| auth | 9000 | [auth.md](./auth.md) |
| user | 9001 | [user.md](./user.md) |
| media | 9002 | [media.md](./media.md) |
| history | 9003 | [history.md](./history.md) |
| favorite | 9004 | [favorite.md](./favorite.md) |

## 推荐使用方式

### 前端 / 公网调用 (生产环境)
**只调 gateway (8080)**, 由 gateway 验签 + 路由:
```
POST http://localhost:8080/user.v1.AuthService/Login
```
带 `Authorization: Bearer <token>` 即可。

### 后端 / 本地调试 (绕过 gateway 直接调下游)
直接调下游端口, 但需要**手动加 `x-user-id` header** (gateway 通常会自动注入这个):
```
POST http://localhost:9001/user.v1.UserService/GetInfo
Headers:
  Content-Type: application/json
  x-user-id: 1
Body: {}
```

## Connect-RPC HTTP 协议详情

Connect 默认支持 3 种协议:
- **HTTP/JSON** (Postman / curl 友好) ⭐ 本文档默认
- gRPC-Web
- gRPC (HTTP/2 binary)

Postman 用 HTTP/JSON 即可, 不需要任何 proto 工具。

## 公开 vs 私有 RPC (gateway 视角)

| 类型 | 例 | 需要 Bearer token? |
|---|---|---|
| **公开** | 所有 media (浏览) / auth.* / user.v1.AuthService.* / user.v1.UserService 中 4 个未登录 RPC | ❌ 不需要 |
| **私有** | history.* / favorite.* / user.v1.UserService 其余 13 个 | ✅ `Authorization: Bearer <jwt>` |

详见 [gateway.md](./gateway.md)。

## 错误码对照

| Connect Code | HTTP | 含义 |
|---|---|---|
| `unauthenticated` | 401 | token 错/过期/缺少 |
| `permission_denied` | 403 | 权限不足 (admin only RPC) |
| `not_found` | 404 | 资源不存在 |
| `already_exists` | 409 | 重复 (用户名/收藏已存在) |
| `invalid_argument` | 400 | 参数错 (mediaType 不在白名单 / status 不合法等) |
| `internal` | 500 | DB / 下游错误 |
