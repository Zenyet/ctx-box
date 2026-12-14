# ctx-box observability stack

Run the local platform:

```bash
export CTX_BOX_LOG_DIR="$HOME/Library/Logs/ctx-box"
docker compose up -d
```

Grafana: <http://localhost:3000> (`admin` / `admin`).

The app exposes metrics and pprof on `127.0.0.1:9464` and exports traces
over OTLP HTTP to `127.0.0.1:4318` when `CTX_BOX_TRACES=1`.

See [../../docs/observability.md](../../docs/observability.md) for the
metric catalog, trace spans, interview notes and troubleshooting.
