# Advanced configuration reference

This reference covers the underlying Go services and legacy deployment tools.
For the installed Windows app and shared server, start with the
[server setup wizard](server-setup.md) and [desktop guide](desktop-architecture.md).
Server secrets belong on the server, not in the desktop installer.

Sentinel is configured via `SENTINEL_*` environment variables:

| Variable | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `SENTINEL_SERVICE_NAME` | string | `sentinel` | Service identifier reported in health status. |
| `SENTINEL_ENV` | string | `development` | Environment label (`development`, `production`, `staging`). |
| `SENTINEL_PORT` | int | `8080` | HTTP REST API and web dashboard listening port. |
| `SENTINEL_TIMEOUT` | duration | `5s` | Global HTTP request, handler, and graceful shutdown deadline. |
| `SENTINEL_ANALYSIS_INTERVAL` | duration | `0` (disabled) | Cadence for recurring background behavioral detection cycles. |
| `SENTINEL_CORS_ORIGINS` | string | `http://localhost:5173,...` | Comma-separated list of allowed browser origins for CORS. |
| `SENTINEL_DATABASE_PATH` | string | `""` (in-memory) | Filepath to SQLite database file (e.g. `sentinel.db`). |
| `SENTINEL_STATIC_DIR` | string | `""` | Optional filesystem directory to serve pre-built frontend static assets. |
| `SENTINEL_COLLECTOR_SOURCE` | string | `none` (inferred) | Ingestion collector: `pcap`, `netflow`, `flow`, `fixture`, or `none`. |
| `SENTINEL_PCAP_PATH` | string | `""` | Filepath or named pipe/FIFO to PCAP capture file. |
| `SENTINEL_PCAP_STREAM` | bool | `false` | Enable live streaming tail mode for growing PCAP captures. |
| `SENTINEL_NETFLOW_LISTEN_ADDR` | string | `""` | UDP listen address for live NetFlow v5 daemon (e.g. `:2055`). |
| `SENTINEL_NETFLOW_EXPORTER_IP` | string | `""` | Optional IPv4 filter accepting NetFlow packets only from a specific exporter. |
| `SENTINEL_STREAM_FLUSH_INTERVAL`| duration | `10s` | Memory buffer flush cadence committing aggregated observations to storage. |
| `SENTINEL_CAPTURE_SUPERVISOR` | bool | `false` | Enables autonomous Linux edge capture supervisor and heartbeat emission. |
| `SENTINEL_RETENTION_DAYS` | int | `30` | Number of days to retain raw observations (set `0` to disable pruning). |
| `SENTINEL_RETENTION_INTERVAL` | duration | `24h` | Background pruning interval for purging expired raw observations. |
| `SENTINEL_AUTH_ENABLED` | bool | `false` | Enables bearer token authentication across API endpoints. |
| `SENTINEL_AUTH_TOKEN` | string | `""` | Shared secret bearer token required for authenticated requests. |
| `SENTINEL_AUTH_REQUIRE_READ` | bool | `false` | When true, enforces token authentication on read endpoints as well as mutations. |
| `SENTINEL_ALERT_WEBHOOK_URL` | string | `""` | Outbound HTTP/HTTPS webhook URL for real-time anomaly alerts. |
| `SENTINEL_ALERT_MIN_RISK` | string | `medium` | Minimum risk severity threshold (`low`, `medium`, `high`, `critical`). |
| `SENTINEL_ALERT_TIMEOUT` | duration | `5s` | Context timeout duration for webhook HTTP POST requests. |
| `SENTINEL_ALERT_COOLDOWN` | duration | `1h` | Suppression window preventing duplicate alerts for unchanged findings. |
| `SENTINEL_DIGEST_WEBHOOK_URL` | string | `""` | Outbound HTTP/HTTPS webhook URL for scheduled executive HTML digests. |
| `SENTINEL_DIGEST_INTERVAL` | duration | `168h` (7d) | Schedule interval between automated executive digest deliveries. |
| `SENTINEL_LLM_ENDPOINT` | string | `""` | HTTP(S) endpoint for OpenAI-compatible chat completions explainer. |
| `SENTINEL_LLM_MODEL` | string | `""` | Model identifier for AI explanations (e.g. `gemini-3.5-flash-lite`). |
| `SENTINEL_LLM_API_KEY` | string | `""` | Bearer API key for AI explanation provider. |
| `SENTINEL_LLM_TIMEOUT` | duration | `2s` | Deadline for AI explanations before falling back to local deterministic templates. |
