# Prometheus Integration

[Simplified Chinese](prometheus.zh-CN.md)

Media Exporter exposes the Prometheus text exposition format directly at `/metrics`. It does not require an adapter, Pushgateway, sidecar, or custom collector. Every scrape reads the last completed monitoring snapshot and does not trigger outbound provider probes.

## Before You Start

Confirm that Media Exporter is healthy on the exporter host:

```bash
curl -fsS http://127.0.0.1:9111/-/healthy
curl -fsS http://127.0.0.1:9111/-/ready
curl -fsS http://127.0.0.1:9111/metrics | head
```

`/-/ready` may return HTTP 503 until the first monitoring cycle completes. This is expected during initial startup.

## Same-Host Quick Start

When Prometheus and Media Exporter run directly on the same host, bind the exporter to `127.0.0.1:9111` and add this job to `prometheus.yml`:

```yaml
scrape_configs:
  - job_name: media-exporter
    scrape_interval: 1m
    scrape_timeout: 10s
    static_configs:
      - targets: ["127.0.0.1:9111"]
```

The recommended one-minute scrape interval is independent of `interval_minutes`. Prometheus reads cached metrics every minute, while Media Exporter performs provider probes on its own schedule.

## Remote and Multi-Server Collection

Remote collection requires both layers to permit the connection:

1. `listen` must bind an address reachable from Prometheus.
2. `allowlist` and the host firewall must permit only the actual Prometheus source address or trusted network.

### Exporter Configuration

The following complete example listens on every IPv4 interface and permits a Prometheus server at the documentation-only address `192.0.2.10`:

```json
{
  "language": "en",
  "listen": "0.0.0.0:9111",
  "interval_minutes": 30,
  "selection": "auto",
  "allowlist": [
    "127.0.0.1/32",
    "::1/128",
    "192.0.2.10/32"
  ],
  "concurrency": 4,
  "request_timeout_seconds": 12
}
```

Replace `192.0.2.10/32` with the source address that the exporter actually sees. When Prometheus reaches the exporter through a VPN, NAT gateway, or reverse proxy, this may differ from the Prometheus host's primary or public address.

Validate and restart after editing `/opt/media-exporter/config.json`:

```bash
sudo /opt/media-exporter/media-exporter \
  --config /opt/media-exporter/config.json \
  --check-config
sudo systemctl restart media-exporter
```

On OpenRC, use `sudo rc-service media-exporter restart` instead.

The installer does not modify firewall rules. Permit TCP `9111` only from the same address or network present in `allowlist`.

### Prometheus Configuration

Use a separate static configuration for each target when assigning readable labels:

```yaml
scrape_configs:
  - job_name: media-exporter
    scrape_interval: 1m
    scrape_timeout: 10s
    metrics_path: /metrics
    scheme: http
    static_configs:
      - targets: ["media-sg.example.com:9111"]
        labels:
          instance: singapore-1
          site: sg
      - targets: ["media-us.example.com:9111"]
        labels:
          instance: us-west-1
          site: us-west
```

`instance` provides a stable, readable server name. Use a custom label such as `site` or `location` for deployment metadata. Do not add a target label named `region`: Media Exporter already uses `region` for provider results.

## Prometheus in Docker

Inside a Prometheus container, `127.0.0.1` refers to that container, not to the Docker host. If Media Exporter runs on the host, inspect the Prometheus network:

```bash
docker network inspect <prometheus-network> \
  --format '{{range .IPAM.Config}}{{println .Gateway .Subnet}}{{end}}'
```

If the result is a gateway such as `172.19.0.1` and subnet `172.19.0.0/16`:

- use `172.19.0.1:9111` as the Prometheus target;
- add `172.19.0.0/16` to the exporter `allowlist`;
- permit that Docker subnet to reach TCP `9111` in the host firewall;
- keep the port closed to unrelated public sources.

Docker networks are environment-specific. Always inspect the current network instead of copying an address from another installation.

## Validate and Reload Prometheus

Validate the configuration before reloading it:

```bash
promtool check config /etc/prometheus/prometheus.yml
sudo kill -HUP "$(pidof prometheus)"
```

For a containerized Prometheus, run the matching `promtool` inside the container and then send `SIGHUP`:

```bash
docker exec <prometheus-container> \
  promtool check config /etc/prometheus/prometheus.yml
docker kill --signal=HUP <prometheus-container>
```

Adjust the path if the container mounts `prometheus.yml` elsewhere. A reload is sufficient; a container restart is not required for scrape configuration changes.

## Verify Collection

Run these expressions in Prometheus after the reload:

```promql
up{job="media-exporter"}
```

Every target should return `1`.

```promql
media_exporter_ready{job="media-exporter"}
```

The value becomes `1` after the first monitoring cycle completes.

```promql
time() - media_exporter_last_probe_timestamp_seconds{job="media-exporter"}
```

This value shows the age of the last completed snapshot in seconds and should drop whenever a new cycle completes.

## Metric Reference

All metrics are gauges, except `media_exporter_public_ip_changes_total`, which is a counter.

| Metric | Labels | Meaning |
| --- | --- | --- |
| `media_exporter_build_info` | `version`, `commit` | Build identity of the running exporter |
| `media_exporter_ready` | — | Whether at least one monitoring cycle has completed |
| `media_exporter_probe_cycle_running` | — | Whether a monitoring cycle is currently running |
| `media_exporter_last_probe_timestamp_seconds` | — | Unix timestamp of the last completed cycle |
| `media_exporter_last_probe_duration_seconds` | — | Duration of the last completed cycle |
| `media_exporter_ip_available` | `ip_version` | Whether the IP family has direct outbound connectivity |
| `media_exporter_ip_info` | `ip_version`, `country`, `region_group`, `source` | Detected outbound location metadata |
| `media_exporter_probe_result` | `service`, `name`, `probe_group`, `ip_version`, `state`, `region` | Current provider result; the active state series has value `1` |
| `media_exporter_probe_success` | `service`, `name`, `probe_group`, `ip_version` | Whether the provider returned a definitive result |
| `media_exporter_probe_duration_seconds` | `service`, `name`, `probe_group`, `ip_version` | Duration of the provider probe |
| `media_exporter_probe_timestamp_seconds` | `service`, `name`, `probe_group`, `ip_version` | Unix timestamp when the provider probe started |
| `media_exporter_probe_failure_streak` | `service`, `name`, `probe_group`, `ip_version` | Consecutive `restricted`, `blocked`, or `banned` results |
| `media_exporter_public_ip_since_timestamp_seconds` | — | Unix timestamp since when the current public IPv4 address has been seen; requires `watch_public_ip` |
| `media_exporter_public_ip_changes_total` | — | Public IPv4 address changes since the exporter started; requires `watch_public_ip` |

`media_exporter_probe_failure_streak` returns to `0` when the service is unlocked. Inconclusive results, such as `timeout` or `rate_limited`, neither add to it nor reset it. A public IPv4 address change clears the IPv4 streaks, and a restart clears all of them.

`media_exporter_public_ip_since_timestamp_seconds` starts at the time the exporter started. After a change, it is published together with the first results measured on the new address, never before them.

`media_exporter_probe_success` describes probe quality, not service availability. A definitive `blocked`, `banned`, or `rate_limited` response still has a success value of `1`. Use `media_exporter_probe_result` when deciding whether a service is available.

`probe_group` is the provider catalog group, such as `global`, `europe`, or `ai`. It is distinct from the `region_group` label on `media_exporter_ip_info`, which describes the detected outbound location.

## Useful Queries

Current provider states:

```promql
media_exporter_probe_result{job="media-exporter"} == 1
```

Technical probe failures:

```promql
media_exporter_probe_result{
  job="media-exporter",
  state=~"timeout|network_error|parse_error|unexpected"
} == 1
```

Provider rejection or unavailability:

```promql
media_exporter_probe_result{
  job="media-exporter",
  state=~"blocked|banned|rate_limited"
} == 1
```

Detected outbound locations:

```promql
media_exporter_ip_info{job="media-exporter"} == 1
```

## Grafana Dashboards

Ready-to-import Fleet Operations and Status Wall dashboards are included under `dashboard/grafana/` in both English and Simplified Chinese. They use `probe_group` for provider catalog grouping, `region_group` for detected egress location, and `up` for job and node discovery so failed targets remain selectable.

See the [Grafana dashboard guide](grafana.md) for import instructions, variables, metric definitions, IPv6 and No data semantics, and upgrade notes.

## Example Alert Rules

This is a conservative starting point. The stale threshold assumes the default 30-minute monitoring interval; increase it when `interval_minutes` is higher.

```yaml
groups:
  - name: media-exporter
    rules:
      - alert: MediaExporterDown
        expr: up{job="media-exporter"} == 0
        for: 5m
        labels:
          severity: critical
        annotations:
          summary: "Media Exporter is unreachable on {{ $labels.instance }}"

      - alert: MediaExporterNotReady
        expr: media_exporter_ready{job="media-exporter"} == 0
        for: 15m
        labels:
          severity: warning
        annotations:
          summary: "Media Exporter has not completed its first cycle on {{ $labels.instance }}"

      - alert: MediaExporterSnapshotStale
        expr: time() - media_exporter_last_probe_timestamp_seconds{job="media-exporter"} > 3600
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "Media Exporter data is stale on {{ $labels.instance }}"

      - alert: MediaExporterProbeError
        expr: media_exporter_probe_result{job="media-exporter",state=~"timeout|network_error|parse_error|unexpected"} == 1
        for: 10m
        labels:
          severity: warning
        annotations:
          summary: "{{ $labels.name }} probe failed on {{ $labels.instance }}"
```

Save the rules in a file already included by Prometheus `rule_files`, validate the complete configuration with `promtool`, and reload Prometheus.

## Troubleshooting

| Symptom | Likely Cause | Check |
| --- | --- | --- |
| HTTP 403 | The direct Prometheus source is absent from `allowlist` | Confirm the actual peer address and update both allowlist and firewall |
| Connection refused | Media Exporter is stopped or bound to another address | Check service status, `listen`, and TCP `9111` |
| Scrape timeout | Firewall, routing, VPN, or Docker network path is blocked | Test from the Prometheus host or container network namespace |
| Docker target fails only with `127.0.0.1` | The address points to the Prometheus container itself | Use the host gateway or a reachable private address |
| `up = 1` but `media_exporter_ready = 0` | The first monitoring cycle is still running | Wait for the configured probe timeout and catalog size |
| `up = 1` but a provider looks unavailable | This is a provider result, not a scrape failure | Inspect `media_exporter_probe_result` and its `state` label |

## Security Recommendations

- Prefer a private network, WireGuard, or Tailscale between Prometheus and exporters.
- Keep `allowlist` limited to exact addresses or trusted CIDRs; do not use `0.0.0.0/0` unless the exposure is intentional.
- Apply the same restriction in the host or cloud firewall. The application allowlist is not a replacement for network filtering.
- The built-in listener uses plain HTTP. Terminate TLS and authentication at a trusted reverse proxy when they are required.
- Access decisions use the direct TCP peer and do not trust `X-Forwarded-For`. Behind a reverse proxy, allowlist the proxy address and enforce client policy at the proxy.

For exporter installation, configuration fields, service management, upgrades, and uninstall behavior, see the [server guide](server.md).
