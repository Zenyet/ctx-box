# ctx-box 可观测性平台

这个项目不是常驻服务，但扫描器、会话解析、缓存和搜索都是典型的后端工作负载。这里用一套本地可观测性平台把它们变成可度量、可追踪、可排障的对象。

## 架构

```mermaid
flowchart LR
  App["ctx-box (host)"]
  App -->|"Prometheus scrape :9464/metrics"| Prom[Prometheus]
  App -->|"OTLP HTTP :4318"| Collector[OTel Collector]
  App -->|"JSON logs"| File["~/Library/Logs/ctx-box/ctx-box.log"]
  Collector --> Tempo[Tempo]
  File --> Promtail[Promtail]
  Promtail --> Loki[Loki]
  Prom --> Grafana[Grafana]
  Tempo --> Grafana
  Loki --> Grafana
```

## 三条信号

| 信号 | 实现 | 入口 |
|---|---|---|
| Metrics | Prometheus client，低基数标签 | `http://127.0.0.1:9464/metrics` |
| Traces | OpenTelemetry SDK + OTLP HTTP | `http://127.0.0.1:4318` |
| Logs | `log/slog` JSON，同时写 stderr 和文件 | `~/Library/Logs/ctx-box/ctx-box.log` |
| Profiling | `net/http/pprof` | `http://127.0.0.1:9464/debug/pprof/` |

## 启动

```bash
# 1. 应用（默认只开 metrics/pprof）
go run .

# 2. 打开 trace 导出
CTX_BOX_TRACES=1 go run .

# 3. 本地平台（macOS 默认挂载 ~/Library/Logs/ctx-box）
docker compose -f deploy/observability/docker-compose.yml up -d
open http://localhost:3000   # admin / admin
```

Linux 或其他日志目录：

```bash
export CTX_BOX_LOG_DIR="$HOME/.config/ctx-box/logs"
docker compose -f deploy/observability/docker-compose.yml up -d
```

Grafana 会自动加载 `ctx-box observability` dashboard，数据源为 Prometheus、Tempo、Loki。

## 配置

| 环境变量 | 默认值 | 说明 |
|---|---|---|
| `CTX_BOX_METRICS_ADDR` | `127.0.0.1:9464` | metrics/pprof 监听地址；`off` 关闭 |
| `CTX_BOX_TRACES` | 自动 | `1` 开启 OTLP trace；`0` 强制关闭 |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `http://127.0.0.1:4318` | OTLP HTTP 端点 |
| `OTEL_TRACES_SAMPLER_ARG` | `1.0` | 采样比例，0–1 |
| `CTX_BOX_LOG_FILE` | mygo logs 目录 | JSON 日志文件路径 |

## 指标目录

| 指标 | 类型 | 标签 | 用途 |
|---|---|---|---|
| `ctxbox_scan_runs_total` | counter | `status` | 扫描次数与成功率 |
| `ctxbox_scan_duration_seconds` | histogram | `status` | 扫描耗时，算 p50/p95/p99 |
| `ctxbox_scan_sessions_total` | counter | `agent` | 每个 agent 解析的会话数 |
| `ctxbox_scan_errors_total` | counter | `agent`, `phase` | 列举/解析错误 |
| `ctxbox_scan_running` | gauge | — | 当前扫描数，防并发 |
| `ctxbox_scan_cache_hits_total` | counter | `agent` | 扫描缓存命中 |
| `ctxbox_scan_cache_misses_total` | counter | `agent` | 需要重新解析 |
| `ctxbox_session_parse_duration_seconds` | histogram | `agent` | 单会话解析耗时 |
| `ctxbox_session_parse_errors_total` | counter | `agent` | 解析失败 |
| `ctxbox_detail_duration_seconds` | histogram | `status` | 详情时间线读取耗时 |
| `ctxbox_detail_cache_hits_total` | counter | — | 详情缓存命中 |
| `ctxbox_detail_cache_misses_total` | counter | — | 详情缓存未命中 |
| `ctxbox_search_duration_seconds` | histogram | — | 搜索耗时 |
| `ctxbox_search_hits_total` | counter | — | 搜索命中数 |
| `ctxbox_sources_found` | gauge | `agent` | 是否发现 agent 存储 |
| `ctxbox_sources_sessions` | gauge | `agent` | 各 agent 发现的会话数 |
| `ctxbox_library_sessions_indexed` | gauge | `agent` | 当前索引中的会话数 |
| `ctxbox_session_delete_total` | counter | `status` | 删除结果 |
| `ctxbox_obs_http_requests_total` | counter | `path`, `code` | 观测端点自身请求 |
| `ctxbox_obs_http_request_duration_seconds` | histogram | `path` | 观测端点自身延迟 |

Go 运行时指标（`go_goroutines`、`go_memstats_*`、`process_*`）由 Prometheus 默认 collector 提供。

## Trace

关键 span：

- `scan`：一次全量扫描，属性 `scan.agents`。
- `session.parse`：单个会话解析，属性 `agent`、`session.id`、`session.bytes`。
- `session.detail`：打开时间线。
- `search`：prompt 搜索。
- `detect`：发现本机 agent 存储。
- `session.delete`：删除会话。

在 Grafana Explore 里选 Tempo，查询 `{}` 即可看到最近 trace；日志面板会带 `trace_id`，可和 Loki 关联。

## 面试可讲的点

1. **RED / USE**：扫描是请求型工作负载，用 Rate、Errors、Duration；进程资源用 Utilization、Saturation、Errors。
2. **低基数标签**：只把 `agent`、`status`、`phase` 放进 label；`session.id` 放 trace attribute，避免 Prometheus 基数爆炸。
3. **直方图**：用 histogram 而不是平均值，能算 p95/p99；桶覆盖 5ms–10s。
4. **缓存可观测**：scan/detail 都有 hit/miss，能解释“为什么第二次打开更快”。
5. **采样**：本地默认 1.0，生产按 `OTEL_TRACES_SAMPLER_ARG` 降采样；父级采样保证链路完整。
6. **trace 与 log 关联**：JSON 日志注入 `trace_id`/`span_id`，Loki 可按 trace 过滤。
7. **pprof**：CPU、heap、goroutine、block、mutex 都能在 `/debug/pprof/` 取；面试常问“线上 CPU 高怎么查”。
8. **SLI/SLO 示例**：扫描成功率 ≥ 99%，p95 扫描耗时 < 2s，详情打开 p95 < 300ms。
9. **告警**：`deploy/observability/alerts.yml` 已带 5 条规则：扫描失败、扫描 p95 超 5s、扫描卡住 10 分钟、解析错误升高、详情缓存命中率低于 50%。
10. **安全**：观测端点只绑 loopback，不暴露公网；Grafana 默认密码仅用于本地。

## 排障

```bash
curl -s localhost:9464/healthz | jq
curl -s localhost:9464/metrics | grep ctxbox
go tool pprof http://localhost:9464/debug/pprof/profile?seconds=30
docker compose -f deploy/observability/docker-compose.yml logs -f otel-collector
```

如果 Prometheus 抓不到指标，确认应用在跑、`CTX_BOX_METRICS_ADDR` 是 `127.0.0.1:9464`，并且 Docker Desktop 的 `host.docker.internal` 可解析。Linux 上 Compose 已配置 `host-gateway`。
