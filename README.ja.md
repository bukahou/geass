# geass

[English](README.md) · [简体中文](README.zh-CN.md) · **日本語**

geass は、[AtlHyper](https://github.com/bukahou/atlhyper) のリファレンスワークロードです。AtlHyper は同じく自作している、Kubernetes 向けの SRE 監視プラットフォームです。geass は同じクラスタの本番環境で実際に動いているマイクロサービスシステムで、アニメ、映画、ドラマ、音楽、音声作品を楽しめるセルフホスト型のメディアライブラリとして毎日使っています。役割は、AtlHyper に実際のトラフィック、実際の障害、実際のテレメトリーを提供することです。AtlHyper が検知・説明できるとうたうことは、まず geass で示せなければなりません。

2 つのプロジェクトは一緒に進化します。geass が本番で問題（遅いクエリ、誤った場所に記録されたエラー、うるさいアラート）にぶつかると、AtlHyper はそれを可視化できるように学び、geass はそのシグナルを AtlHyper 専用の形ではなく、標準のやり方（OpenTelemetry のセマンティック規約）で出すように直します。

geass は、同じ業務を 4〜5 回作り直したあと、Java / Spring から Go へ全面的に書き直したものでもあります。サービス境界、スキーマファースト、認証の集約、テレメトリーはすべて意図した選択で、理由はコードに書いてあります。

<p align="center">
  <img src=".github/readme/home.png" width="200" alt="ホーム">
  <img src=".github/readme/library.png" width="200" alt="ライブラリ（アニメ）">
  <img src=".github/readme/anime-detail.png" width="200" alt="作品ページ">
  <img src=".github/readme/music-player.png" width="200" alt="音楽プレーヤー">
</p>
<p align="center"><sub>iOS アプリ：ホーム、ライブラリ（アニメ）、作品ページ、音楽プレーヤー。<br/>スクリーンショットはデモデータです。表示されている作品名、ポスター、アルバムジャケット、歌詞はすべて、この README のために作ったオリジナルの仮コンテンツです。</sub></p>

## トラフィックシミュレーションとカオステスト

監視プラットフォームは、現実的なシグナルを出すシステムでしか検証できません。しかし実際のユーザーだけでは、量が少なく不規則すぎます。そこで geass は意図的に「動かし」、意図的に「壊し」ます。

- **24 時間動き続ける模擬ユーザー。** [k6](https://k6.io/) のジョブが dev 環境に 24 時間アクセスし続けます。仮想ユーザーは Web アプリと同じ流れで操作します：ホームを開き、一覧を見て、検索し、作品を開いて再生（カバー、HLS プレイリスト、最初のセグメント）し、評価します。トラフィックは一日の曲線に沿って増減し、作品の人気には偏りを持たせ、操作の間には間を置きます。すべてのリクエストに W3C `traceparent` を付けるので、トレースは模擬クライアントから始まります。意図的に負荷試験にはしておらず、総量に上限があります。目的は AtlHyper に安定したベースラインを与えることです。
- **カオス実験。** クラスタでは [Chaos Mesh](https://chaos-mesh.org/) が動いており、geass に障害を注入します（Pod の強制終了、OOM、サービスの停止など）。実験は事前に計画し、3 つの観点で評価します：AtlHyper が検知できたか、どれだけ早く検知したか、その説明が実際に故障した層を指していたか。
- **負荷試験。** 別途 k6 で公開経路全体（エッジからデータベースまで）に負荷をかけ、容量の上限とボトルネックを洗い出します。見つかった問題は geass とプラットフォームの修正につなげます。

k6 のスクリプト、実験計画、結果は、クラスタの設定と一緒に非公開の運用リポジトリにあります。

## アーキテクチャ

```mermaid
flowchart LR
    web["Web（Next.js SSR）"] --> gw
    ios["iOS アプリ<br/>（別リポジトリ）"] --> gw
    admin_ui["管理画面（Next.js）"] --> gw
    gw["gateway<br/>REST / JSON（OpenAPI）"]
    gw --> auth["auth<br/>JWT の発行・検証"]
    gw --> user["user<br/>アカウント・セッション"]
    gw --> media["media<br/>カタログ"]
    gw --> history["history<br/>視聴進捗"]
    gw --> favorite["favorite<br/>お気に入り・評価"]
    gw --> library["library<br/>追いかけ・リスト・更新"]
    gw --> adm["admin<br/>読み取り専用の集計"]
    history --> media
    favorite --> media
    library --> media
    user --> auth
```

- **1 つの Go モジュール、8 つのサービス。** 能力ごとに層を分けています。
  - `auth` は状態を持たないトークン発行器です。
  - `user` と `media` が中心となるエンティティです。
  - `history`・`favorite`・`library` は「ユーザー × メディア」の関係を扱います。
  - `gateway` が唯一の公開入口です。
  - `admin` は管理画面向けの読み取り専用サービスです。
- **スキーマファースト。** サービス間は protobuf（`api/proto`、Buf で管理）で定義し、HTTP/2 上の [Connect](https://connectrpc.com/) で呼び出します。公開 API は OpenAPI 3（`api/openapi/gateway-v2.yaml`）で、Go のサーバーコード（oapi-codegen）と TypeScript クライアント（orval）をこの 1 つの定義から生成します。
- **ゲートウェイは BFF で、業務ルールは持たない。** ルーティング、トークン検証の一元化、リクエストサイズと時間の制限、ファンアウト、DTO への変換だけを行います。ドメインのルールは各サービスにあり、下流の各サービスが自分でリソースの所有者を確認します。
- **バックエンドがそのまま描画できるデータを返す。** URL、件数、表示文言、業務パラメータはすべてサーバー側で計算します。Web と iOS はデータを結び付けて描画するだけで、ルールを再実装しません。
- **各サービスは 3 層構成：** `api`（ハンドラ）→ `service`（業務ロジック）→ `repository` / `client`。ミドルウェアは 3 層の外にある横断的な層です。

## オブザーバビリティ：AtlHyper に見えるもの

すべてのテレメトリーは OpenTelemetry のセマンティック規約に従っているので、AtlHyper でも他の OTLP バックエンドでも、geass 専用のアダプタなしで使えます。SDK はプロセス内で直接動かしており、サイドカーも Operator も使っていません。

- **トレース。** すべての受信・送信 HTTP 呼び出しにスパンを付けます。内部エラーはスパンの例外イベントとして記録し、スタックトレースはエラーになったハンドラから始まります。クライアントが途中でキャンセルした場合は `499` とし、エラーには数えません。上流のタイムアウトは `504` になります。データベースと Redis のスパンは必要に応じて有効化します（`GEASS_OTEL_INSTRUMENT=db,redis`）。クエリのパラメータはスパンにもログにも書きません。
- **ログ。** `slog` の構造化ログを、stdout（JSON）と OTLP の両方に出します。ログレベルのしきい値は両方で共通です。各行に `trace_id` / `span_id` が付き、WARN 以上には `code.*` のソース位置も付きます。
- **メトリクス。** Go ランタイムとデータベース接続プール（`db.client.connection.*`）のメトリクスは必要に応じて有効化します（`GEASS_OTEL_INSTRUMENT=metrics`）。
- **リソース属性。** `service.version` はイメージタグで、ビルド時に埋め込みます。イメージには OCI の `source` / `revision` ラベルを付けています。

`service.version` と OCI ラベルにより、AtlHyper のエラーグループから、そのとき動いていたコミットまでたどれます。

## 技術スタック

| 分野 | 採用技術 |
|---|---|
| 言語 | Go 1.26 |
| RPC | Connect-RPC（gRPC 互換）、protobuf + Buf |
| 公開 API | OpenAPI 3、oapi-codegen（Go）、orval（TypeScript） |
| データ | TiDB（MySQL 互換）、GORM、Redis |
| 認証 | JWT、リフレッシュトークンのローテーションと再利用検知（[gokit/localauth](https://github.com/bukahou/gokit)）、OpenID Connect ログイン |
| Web | Next.js 16（SSR）、React 19、TypeScript、Tailwind CSS 4、hls.js |
| オブザーバビリティ | OpenTelemetry：トレース、ログ（`log/slog`）、メトリクス、OTLP でエクスポート |
| デリバリー | Docker（マルチアーキテクチャ）、GitHub Actions、Kustomize、Argo CD |
| 実行環境 | Kubernetes（k0s）+ Cilium Gateway API、自宅ラボ |
| テスト | k6（模擬トラフィック、負荷試験）、Chaos Mesh（障害注入） |

## デリバリー

```
feature/* ──PR──▶ dev ──▶ dev-<sha> イメージをビルド ──▶ dev 環境（自動同期）
                   │
                   └──PR──▶ main ──▶ v1.0.0-<sha> イメージをビルド ──▶ 本番環境（自動同期）
```

- **CI**（`.github/workflows/test.yml`）で確認すること：
  - ビルド、vet、テスト（データベースのテストは TiDB コンテナに接続）
  - 生成コードが protobuf・OpenAPI の定義と一致しているか
  - OpenAPI の lint
  - フロントエンドの lint、単体テスト、i18n
- **リリース**（`.github/workflows/release.yml`）では、再ビルドするサービスを決めます。各サービスの「現在デプロイ済み」のコミットと新しいコミットを、サービスごとのパスルールで比べます。このルールはテストで `go list -deps` と一致することを保証しています（`.github/scripts/plan_release.py`）。その後マルチアーキテクチャのイメージをビルドし、新しいタグを別の GitOps リポジトリに書き込みます。それを Argo CD がクラスタに同期します。
- Kubernetes のマニフェストとシークレットは、その非公開の GitOps リポジトリにあり、このリポジトリには含まれません。

## ディレクトリ構成

```
api/            契約：proto/<svc>/v1、openapi/gateway-v2.yaml
gen/            生成コード（protobuf、Connect、OpenAPI）
cmd/<svc>/      各サービスのエントリポイント。cmd/devstack でローカルに全サービスを起動
internal/<svc>/ 各サービスのコード（Go の internal パッケージでサービス同士の import を防止）
pkg/            横断的なパッケージ：otel、server、gormdb、cache、rpcerror など
migrations/     SQL マイグレーション
web/            公開サイト（Next.js）
web-admin/      管理画面（Next.js）
deploy/docker/  全 Go サービス共通のパラメータ化された Dockerfile
```

## ローカルでの実行

必要なもの：Go 1.26、Node.js、MySQL 互換のデータベース、Redis（任意）。

```bash
# 1. 必須の環境変数は .env.example を参照（JWT シークレットとデータベースの DSN）。
#    それ以外はすべてデフォルト値があります。

# 2. バックエンドの全サービスを起動（ログにサービス名のプレフィックスが付き、正常終了に対応）。
go run ./cmd/devstack

# 3. Web を起動。
cd web && npm ci && npm run dev
```

契約を変更したあとのコード再生成：

```bash
buf generate
go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.7.0 -config api/openapi/oapi-codegen.yaml api/openapi/gateway.yaml
go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.7.0 -config api/openapi/oapi-codegen-v2.yaml api/openapi/gateway-v2.yaml
cd web && npm run gen:api
```

`buf generate` は最初に `gen/` を空にするので、2 つの oapi-codegen はその後に実行してください。

## 補足

- コードのコメントとログメッセージは中国語で書いています。構造化ログのキーは英語です。
- 個人プロジェクトであり、汎用的な製品としては作っていません。
- メディアファイルはこのリポジトリに含まれません。サービスはメタデータだけを保存し、ファイルの場所として CDN を指します。

## ライセンス

[Apache License 2.0](LICENSE)
