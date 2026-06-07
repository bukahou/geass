# RPC 死代码 Audit — 全 6 模块

**日期**: 2026-05-29
**范围**: 全后端 6 个 gRPC 服务（auth / user / history / favorite / media×5）的 RPC 实际使用情况
**结论**: 114 RPC 中 **38 死代码 (33%)**

---

## 1. 背景

V3 BFF 设计 117 个底层 gRPC RPC（精确数 114）→ 47 个对外 REST endpoint（2.4:1 收敛比）。但底层 gRPC **并非每个 RPC 都有人调**——proto 定义后 server 必须实装，但 client 端可能根本没接上。

本次 audit 目标：**找出"server 实装了但无 client 调用"的死代码 RPC**，按性质分类，给清理路线图。

## 2. Audit 方法

**判定准则**: RPC 在 server-side 实装（`internal/<module>/service.go` + `api.go`）但 **client-side 无 caller** = 死代码。

**Grep 模式**:

```bash
# 找客户端调用模式 \.<RPC>( 在 client-only 目录
grep -rEl "\.${rpc}\(" \
  internal/gateway                             # BFF 调下游
  internal/user                                # user 调 auth.Sign (登录)
  internal/favorite internal/history           # 调 media ListByIDs (enrich)
```

**Client-only 目录映射**:

| RPC 来自 | client 端在哪 |
|---|---|
| auth | `gateway/` + `user/`（user.Login 时调 auth.Sign） |
| user | `gateway/account/` |
| history | `gateway/history/` |
| favorite | `gateway/favorite/` |
| media/* | `gateway/<r>/` + `favorite/`（ListByIDs enrich） + `history/`（ListByIDs enrich） |

**排除项**:
- `internal/<module>/api/*` — server-side handler（必须实装）
- `internal/<module>/service/*` — server-side service impl
- `internal/<module>/repository/*` — DB 层
- `gen/` — 生成代码
- `_test.go` — 测试

**已知坑**:
- zsh / bash word splitting 差异：`$DIRS="a b c"` 在 zsh 不拆。修法：用 `for d in $(echo $dirs | tr ',' ' ')` 显式拆
- 上次写脚本用 `grep -v "internal/$m/.*api.go"` 排除模式不严，漏报了 user.UpdateRole

## 3. 总览

| 模块 | 总 RPC | 死代码 | 比例 | 死代码主类型 |
|---|---|---|---|---|
| auth | 2 | 0 | 0% | — 完全用上 |
| user | 21 | **14** | **67%** 🔴 | admin + 邮件 + session + dashboard |
| history | 5 | 0 | 0% | — 完全用上 |
| favorite | 6 | 0 | 0% | — 完全用上 |
| media/anime | 17 | 3 | 18% | ghost ×2 + GetTagIDs |
| media/drama | 16 | 3 | 19% | ghost ×2 + GetTagIDs |
| media/av | 15 | 6 | 40% | ghost ×2 + GetTagIDs + 3 简化遗留 |
| media/uraanime | 14 | 5 | 36% | ghost ×2 + GetTagIDs + 2 简化遗留 |
| media/album | 18 | 7 | 39% | ghost ×6 (含 track) + 1 简化遗留 |
| **合计** | **114** | **38** | **33%** | — |

## 4. 死代码 4 大分类

### 类 1: Ghost feature (14 个) 🔴 最大类

**症状**: proto 在、server 实装在、repository 实装在，但 client 端**根本没接上**——功能完全不工作。

```
全 5 媒体资源:
  anime/drama/av/uraanime/album:
    IncrementFavoriteCount + DecrementFavoriteCount  (×5×2 = 10)
album 自身额外:
  IncrementPlayCount                                  (×1)
album track 子实体:
  IncrementTrackFavoriteCount
  DecrementTrackFavoriteCount
  IncrementTrackPlayCount                             (×3)
                                                     ────
                                                       14
```

**业务影响**:

```
favorite.Toggle (POST /api/favorite/toggle)
  → INSERT/DELETE favorites 表           ✅
  → 调 media.<Resource>.IncrementFavoriteCount   ❌ 没调
  → 调 media.<Resource>.DecrementFavoriteCount   ❌ 没调

结果:
  - anime/drama/av/uraanime/album.favorite_count 永远 = 初始值 (从 V2 dump 来的)
  - 前端返回 favoriteCount: 0 是 stale 数据
  - album play_count + track 关联同样问题
```

view_count 是对比 — `IncrementViewCount` 有 caller（`gateway.<r>.IncrementView`），所以 anime.view_count 在更新。**view_count 实装了，favorite_count 没** = 不对称的 bug。

**两种修法**:

| 方案 | 含义 | 工作量 |
|---|---|---|
| **B. 同步 RPC** (V2 模式) | favorite.Toggle 加 RPC 调用，按 mediaType 路由 | 1-2 小时 |
| **C. Transactional Outbox** (现代) | favorite 写本地 outbox + worker 异步消费 | 6-8 小时 |

V2 一年多用 B 模式没翻车，**推荐 B**。

### 类 2: User 模块大块功能未实装 (14 个) 🔴

V3 user proto 设计照 V2 完整体系来，UI 实装时**砍掉了大量功能**，但 proto + repository 都留着。按 V2 功能模块拆：

#### 2.1 Admin 后台 (3 个)
```
BanUser      - 封禁用户
ListUsers    - 列所有用户
UpdateRole   - 调整角色
```
V3 没做 admin 后台 UI。

#### 2.2 邮件流程 (4 个)
```
ForgotPassword     - 忘记密码触发流程
ResetPassword      - 重置密码 token 验证
SendVerifyEmail    - 发邮箱验证邮件
VerifyEmail        - 邮箱验证 token 校验
```
V3 `GEASS_USER_MAILER=noop`（看 `internal/user/config/config.go`），邮件功能直接关闭。

#### 2.3 Session 管理 (3 个)
```
ListSessions          - 列所有登录设备
RevokeSession         - 注销某设备
RevokeAllSessions     - 注销所有设备 (除当前)
```
V3 UI 没"账号安全"页面。

#### 2.4 User Dashboard (3 个)
```
GetSettings      - 个性化设置 (主题/语言/通知...)
UpdateSettings   - 改设置
GetStats         - 用户统计 (观看时长/收藏数/...)
```
V3 UI 没用户设置 + 统计页面。

#### 2.5 登录历史 (1 个)
```
ListLoginHistory  - 列登录历史 (IP/时间/UA)
```
V3 UI 没历史页面。

**修法**: 跟 BFF 简化遗留同——A 全删 / B 全留 / C 逐个决策。**推荐 C**：
- 邮件流程（4 个）→ 删（V3 不做邮件，留着误导）
- Admin / Session / Stats / Login History（10 个）→ 留（未来 V3 加 admin 后台时复用）

不过 user 服务总共 21 RPC 留下 14 死，proto 文件**视觉噪音很大**。可以全删然后未来按需加回。

### 类 3: 冗余 GetTagIDs (4 个) 🟡

**症状**: `media.<resource>.GetByID` 的 response 已经包含 `tagIds` 字段，独立的 `GetTagIDs` RPC 是多余设计。

```
anime / drama / av / uraanime: GetTagIDs   (album 没这 RPC, 设计上不挂 tag)
```

**修法**: 直接删 RPC + proto message + service interface method + repository method + api handler。零风险。

**估计 30 分钟** × 4 资源（每个改 4 个文件：proto / service / repository / api.go），跑 `buf generate` 重生成 + `go build ./...` 验证。

### 类 4: BFF 简化遗留 (6 个) 🟢

**症状**: V3 UI 简化掉了 V2 时代的一些功能，但底层 RPC 留着。

```
av:        GetByCode (按番号查)         ← V2 有"按番号搜索", V3 改关键词搜
av:        GetURL (单独拿播放 URL)       ← GetByID detail 已含 url
av:        ListByMaker (按制作商)         ← V3 UI 没"制作商"分类
uraanime:  GetURL                         ← 同 av
uraanime:  ListBySeries (按系列)         ← V3 UI 没"系列"分类
album:     ListTracksByAlbumID            ← V3 album-track 关系: GetByID 可能已含
```

**修法**: 跟 user 类 2 一样，**推荐 C 逐个决策**。

## 5. 关联 smell（不是死代码但跟死代码并存）

### Smell 1: 8 个 ListByXxx 粒度过细

```
anime 提供 8 个查询 RPC:
  ListAll / ListByType / ListByStudio / ListBySeason / 
  ListByYear / ListByTags / ListByFilter / ListByOrder
  
+ ListByIDs (favorite/history enrich 用)
```

**反模式**: 每个查询维度一个 RPC。

**应该用**: 1 个 `Query(QueryRequest)` RPC + Criteria pattern：

```protobuf
rpc Query(QueryRequest) returns (Page);

message QueryRequest {
  optional string type    = 1;
  optional string studio  = 2;
  optional string season  = 3;
  optional int32  year    = 4;
  repeated int64  tag_ids = 5;
  repeated int64  ids     = 6;
  optional string order_by = 10;  // view / favorite / release / rating
  int32 page      = 100;
  int32 page_size = 101;
}
```

GORM 端用 dynamic builder 应对组合条件。BFF 端 100 行 switch（`internal/gateway/anime/service.go:109`）消失。

### Smell 2: 跨聚合 count 同步用 sync RPC

(详细见类 1 业务影响)

DDD 角度应该用 Transactional Outbox / Domain Event 替代 sync RPC。

### Smell 3: user proto 一次性按 V2 全功能设计

V3 user 模块 21 RPC 里 67% 是 V2 历史功能（admin/邮件/session/dashboard）。V3 重构时**应该按 YAGNI 原则只 proto 当前 UI 用到的 RPC**，未来加功能再加 proto。当前 proto 留着误导新人"V3 这些功能都有"。

## 6. 清理路线图

| 优先级 | 动作 | 涉及 | 工作量 | 风险 |
|---|---|---|---|---|
| **1** ⭐ | 删 4 个 GetTagIDs（媒体） | proto + service + repository + api ×4 资源 | 30 min | 零 |
| **2** | 删 4 个邮件流程 RPC（user） | proto + service + repository + api ×4 RPC | 30 min | 零（V3 邮件确认不做） |
| **3** | 修 14 个 ghost count（媒体）B 方案 sync RPC | favorite Toggle 加调 media，按 mediaType 路由 | 1-2 h | 跨聚合一致性（V2 容忍） |
| **4** | 决策 10 个 user 杂项 + 6 个媒体简化遗留 | 业务侧 review 删 vs 留 | 30 min 讨论 | 看决策 |
| **5** | 5 资源 ListByXxx → 1 Query Criteria | proto + repository + BFF (5 资源批量) | 1-2 天 | 中, 改面广 |
| **6** | sync RPC → Outbox (C 方案) | favorite + media 协作改造 | 6-8 h | 跨服务事务设计 |

**推荐顺序**: 1 → 2 → 3 → 4 → (5 跟 6 视情况)

## 7. 附录: Raw Audit 数据

### 7.1 全 6 模块死代码逐 RPC 清单

```
============ auth (2 → 0 死) ============
全部使用 (Sign + Verify, gateway middleware 调)

============ user (21 → 14 死) ============
❌ BanUser              (Admin)
❌ ForgotPassword       (Email)
❌ GetSettings          (Dashboard)
❌ GetStats             (Dashboard)
❌ ListLoginHistory     (Login History UI)
❌ ListSessions         (Session 管理)
❌ ListUsers            (Admin)
❌ ResetPassword        (Email)
❌ RevokeAllSessions    (Session 管理)
❌ RevokeSession        (Session 管理)
❌ SendVerifyEmail      (Email)
❌ UpdateRole           (Admin)
❌ UpdateSettings       (Dashboard)
❌ VerifyEmail          (Email)

============ history (5 → 0 死) ============
全部使用 (GetAnimeEpisodeProgress, GetProgress, List, RecordPlay, UpdateProgress)

============ favorite (6 → 0 死) ============
全部使用 (Add, BatchCheck, Check, List, Remove, Toggle)
⚠️ 但 Add/Remove/BatchCheck 在 UI 没用 (V3 UI 改用 Toggle 单接口)
   → BFF endpoint 存在, RPC 也活, UI 没用 — 不算 RPC 死代码

============ media/anime (17 → 3 死) ============
❌ DecrementFavoriteCount   (Ghost)
❌ GetTagIDs                (冗余)
❌ IncrementFavoriteCount   (Ghost)

============ media/drama (16 → 3 死) ============
❌ DecrementFavoriteCount   (Ghost)
❌ GetTagIDs                (冗余)
❌ IncrementFavoriteCount   (Ghost)

============ media/av (15 → 6 死) ============
❌ DecrementFavoriteCount   (Ghost)
❌ GetByCode                (BFF 简化)
❌ GetTagIDs                (冗余)
❌ GetURL                   (BFF 简化)
❌ IncrementFavoriteCount   (Ghost)
❌ ListByMaker              (BFF 简化)

============ media/uraanime (14 → 5 死) ============
❌ DecrementFavoriteCount   (Ghost)
❌ GetTagIDs                (冗余)
❌ GetURL                   (BFF 简化)
❌ IncrementFavoriteCount   (Ghost)
❌ ListBySeries             (BFF 简化)

============ media/album (18 → 7 死) ============
❌ DecrementFavoriteCount        (Ghost)
❌ DecrementTrackFavoriteCount   (Ghost track)
❌ IncrementFavoriteCount        (Ghost)
❌ IncrementPlayCount            (Ghost)
❌ IncrementTrackFavoriteCount   (Ghost track)
❌ IncrementTrackPlayCount       (Ghost track)
❌ ListTracksByAlbumID           (BFF 简化)
```

### 7.2 Audit 复跑脚本

```bash
cd ~/work/github/geass-v3

audit_module() {
  local module=$1
  local proto_path=$2          # 比如 media/anime 或 user
  local client_dirs=$3         # 逗号分隔
  local total=$(grep -hcE "^\s+rpc " api/proto/$proto_path/v1/*.proto 2>/dev/null)
  echo "============ $module (total: $total) ============"
  local dead=0; local alive=0
  for rpc in $(grep -hE "^\s+rpc " api/proto/$proto_path/v1/*.proto 2>/dev/null \
                | awk '{print $2}' | sed 's/(.*//' | sort -u); do
    callers=""
    for d in $(echo $client_dirs | tr ',' ' '); do
      hit=$(grep -rEl "\.${rpc}\(" $d 2>/dev/null)
      [ -n "$hit" ] && callers="$callers $hit"
    done
    if [ -z "$(echo $callers | tr -d ' ')" ]; then
      echo "  ❌ $rpc"
      dead=$((dead + 1))
    else
      alive=$((alive + 1))
    fi
  done
  echo "→ 死 $dead / 活 $alive"
}

# 全 6 模块
audit_module auth     auth     "internal/gateway,internal/user"
audit_module user     user     "internal/gateway"
audit_module history  history  "internal/gateway"
audit_module favorite favorite "internal/gateway"
for r in anime drama av uraanime album; do
  audit_module media/$r media/$r "internal/gateway,internal/favorite,internal/history"
done
```

⚠️ 必须 **inline 路径**（zsh 不做 word splitting）+ 用 `for d in $(echo $dirs | tr ',' ' ')` 显式拆 client_dirs。

---

## 8. 历史

- **2026-05-29 v1**: 首次 audit。media 5 资源 23 死代码（漏数 1，正确是 24）。
- **2026-05-29 v2**: 补 audit 剩下 4 模块 + 修正 media 数字。**总 114 RPC, 38 死代码 (33%)**。发现 user 模块 67% 死代码率最严重。
- (将来重做 audit 时在此追加)
