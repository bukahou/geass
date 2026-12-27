# geass

**English** · [简体中文](README.zh-CN.md) · [日本語](README.ja.md)

geass is the reference workload for [AtlHyper](https://github.com/bukahou/atlhyper), an SRE monitoring platform for Kubernetes that I also build. It is a real microservice system running in production on the same cluster: a self-hosted media library for anime, movies, TV series, music and audio dramas, which I use every day. Its job is to give AtlHyper real traffic, real failures and real telemetry. Whatever AtlHyper claims to detect or explain, it has to show on geass first.

The two projects evolve together. When geass runs into a problem in production — a slow query, an error attributed to the wrong place, a noisy alert — AtlHyper learns to surface it, and geass is changed to emit the signal the standard way (OpenTelemetry semantic conventions), not in a shape made for AtlHyper.

geass is also a ground-up rewrite of the same domain from Java / Spring to Go, after four or five earlier iterations. Service boundaries, spec-first contracts, centralized auth and telemetry are deliberate choices, and the reasons are written in the code.

<p align="center">
  <img src=".github/readme/home.png" width="200" alt="Home">
  <img src=".github/readme/library.png" width="200" alt="Anime library">
  <img src=".github/readme/anime-detail.png" width="200" alt="Anime detail">
  <img src=".github/readme/music-player.png" width="200" alt="Music player">
</p>
<p align="center"><sub>iOS app: home, anime library, anime detail, music player.<br/>Screenshots use demo data: every title, poster, album cover and lyric shown is original placeholder content made for this README.</sub></p>

## Traffic simulation and chaos testing

A monitoring platform can only be validated against a system that produces realistic signals, and real users alone are too few and too irregular. So geass is driven and broken on purpose:

- **Simulated users, around the clock.** A [k6](https://k6.io/) job runs against the dev environment 24 hours a day. Virtual users follow the same journeys as the web app: open the home page, browse, search, open a title, play it (cover, HLS playlist and first segment) and rate it. Traffic follows a daily curve, with skewed popularity and think time between actions. Every request carries a W3C `traceparent`, so traces start at the simulated client. This is deliberately not a stress test: the volume is capped, and the goal is a stable baseline for AtlHyper.
- **Chaos experiments.** [Chaos Mesh](https://chaos-mesh.org/) runs in the cluster and injects faults into geass, such as killed pods, OOM kills and services taken down. Each experiment is planned in advance and graded on three things: whether AtlHyper detected it, how quickly, and whether its explanation pointed at the layer that actually failed.
- **Load tests.** Separate k6 load tests push the whole public path, from the edge to the database, to find capacity limits and bottlenecks. The findings go back into geass and the platform as fixes.

The k6 scripts, experiment plans and results are kept in a private operations repository, together with the cluster configuration.

## Architecture

```mermaid
flowchart LR
    web["Web (Next.js SSR)"] --> gw
    ios["iOS app<br/>(separate repository)"] --> gw
    gw["gateway<br/>REST / JSON (OpenAPI)"]
    gw --> auth["auth<br/>JWT issue / verify"]
    gw --> user["user<br/>accounts, sessions"]
    gw --> media["media<br/>catalog"]
    gw --> history["history<br/>watch progress"]
    gw --> favorite["favorite<br/>favorites, ratings"]
    gw --> library["library<br/>following, collections, updates"]
    gw --> adm["admin<br/>reports, metadata editing, operations"]
    history --> media
    favorite --> media
    library --> media
    user --> auth
```

- **One Go module, eight services.** The services are layered by capability:
  - `auth` is a stateless token factory;
  - `user` and `media` are the core entities;
  - `history`, `favorite` and `library` model user × media relations;
  - `gateway` is the only public entry point;
  - `admin` backs the admin pages of the web app: reports, metadata editing, operations.
- **Spec-first contracts.** Service-to-service APIs are protobuf (`api/proto`, managed with Buf) served over [Connect](https://connectrpc.com/) on HTTP/2. The public API is OpenAPI 3 (`api/openapi/gateway-v2.yaml`). The Go server stubs (oapi-codegen) and the TypeScript client (orval) are both generated from that one file.
- **The gateway is a BFF, not a business layer.** It does routing, centralized token verification, request size and time limits, fan-out and DTO mapping. Domain rules live in the owning service, and every downstream service checks resource ownership itself.
- **The backend sends render-ready data.** URLs, counts, labels and business parameters are computed on the server. The web and iOS clients bind data and render it; they do not re-implement rules.
- **Three layers per service:** `api` (handlers) → `service` (business logic) → `repository` / `client`. Middleware is a cross-cutting layer outside the three.

## Observability: what AtlHyper sees

All telemetry follows OpenTelemetry semantic conventions, so AtlHyper, or any other OTLP backend, can use it without a geass-specific adapter. The SDK runs in-process; there is no sidecar and no operator.

- **Traces.** Every inbound and outbound HTTP call gets a span. Internal errors are recorded as span exception events, with a stack trace that starts at the handler that failed. Client cancellations are reported as `499` and are not counted as errors; upstream timeouts surface as `504`. Database and Redis spans are opt-in (`GEASS_OTEL_INSTRUMENT=db,redis`); query parameters are never written into spans or logs.
- **Logs.** Logs are structured `slog` output, written both as JSON to stdout and over OTLP, with one level threshold for both. Lines carry `trace_id` / `span_id`, and WARN and above also carry the `code.*` source location.
- **Metrics.** Go runtime metrics and database connection-pool metrics (`db.client.connection.*`) are opt-in (`GEASS_OTEL_INSTRUMENT=metrics`).
- **Resource.** `service.version` is the image tag, injected at build time. Images carry OCI `source` / `revision` labels.

With `service.version` and the OCI labels, an error group in AtlHyper leads back to the exact commit that was running.

## Tech stack

| Area | Choice |
|---|---|
| Language | Go 1.26 |
| RPC | Connect-RPC (gRPC-compatible), protobuf + Buf |
| Public API | OpenAPI 3, oapi-codegen (Go), orval (TypeScript) |
| Data | TiDB (MySQL-compatible), GORM, Redis |
| Auth | JWT; refresh-token rotation with replay detection ([gokit/localauth](https://github.com/bukahou/gokit)); password accounts and Google sign-in through an embedded identity kernel ([akasha/pkg/idp](https://github.com/bukahou/akasha)) |
| Web | Next.js 16 (SSR), React 19, TypeScript, Tailwind CSS 4, hls.js |
| Observability | OpenTelemetry: traces, logs (`log/slog`), metrics; OTLP export |
| Delivery | Docker (multi-arch), GitHub Actions, Kustomize, Argo CD |
| Runtime | Kubernetes (k0s) with Cilium Gateway API, in a home lab |
| Testing | k6 (simulated traffic, load tests), Chaos Mesh (fault injection) |

## Delivery

```
feature/* ──PR──▶ dev ──▶ build dev-<sha> images ──▶ dev environment (auto-sync)
                   │
                   └──PR──▶ main ──▶ build v1.0.0-<sha> images ──▶ production (auto-sync)
```

- **CI** (`.github/workflows/test.yml`) checks:
  - build, vet, and tests, including database tests against a TiDB container;
  - that the generated code is up to date with the protobuf and OpenAPI sources;
  - OpenAPI lint;
  - frontend lint, unit tests and i18n.
- **Release** (`.github/workflows/release.yml`) decides which services to rebuild. It compares each service's *currently deployed* commit with the new one, using per-service path rules that a test keeps in sync with `go list -deps` (`.github/scripts/plan_release.py`). It then builds multi-arch images and writes the new tags to a separate GitOps repository, which Argo CD syncs to the cluster.
- Kubernetes manifests and secrets live in that private GitOps repository, not here.

## Repository layout

```
api/            contracts: proto/<svc>/v1, openapi/gateway-v2.yaml
gen/            generated code (protobuf, Connect, OpenAPI)
cmd/<svc>/      service entry points; cmd/devstack runs all services locally
internal/<svc>/ service code (Go internal packages keep services from importing each other)
pkg/            cross-cutting packages: otel, server, gormdb, cache, rpcerror, ...
migrations/     SQL migrations
web/            web app, including the admin pages (Next.js)
deploy/docker/  one parameterized Dockerfile for all Go services
```

## Running locally

Requirements: Go 1.26, Node.js, a MySQL-compatible database, and Redis (optional).

```bash
# 1. Required environment variables: see .env.example (JWT secret and database DSNs).
#    Everything else has defaults.

# 2. Start all backend services, with prefixed logs and graceful shutdown.
go run ./cmd/devstack

# 3. Start the web app.
cd web && npm ci && npm run dev
```

To regenerate code after changing a contract:

```bash
buf generate
go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.7.0 -config api/openapi/oapi-codegen.yaml api/openapi/gateway.yaml
go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.7.0 -config api/openapi/oapi-codegen-v2.yaml api/openapi/gateway-v2.yaml
cd web && npm run gen:api
```

`buf generate` cleans `gen/` first, so run both oapi-codegen commands after it.

## Notes

- Code comments and log messages are written in Chinese; the keys in structured logs are English.
- This is a personal project; it is not set up as a general-purpose product.
- Media files are not part of this repository; the service only stores metadata and points to a CDN.

## License

[Apache License 2.0](LICENSE)
