# Media Exporter

English | [Simplified Chinese](README.zh-CN.md)

[![CI](https://github.com/kaze-kaze/media-exporter/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/kaze-kaze/media-exporter/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26.6-00ADD8?logo=go&logoColor=white)](go.mod)

Media Exporter is a lightweight Prometheus exporter that monitors regional availability for streaming and AI services. It is implemented with the Go standard library and distributed as a static, single-file Linux binary under the MIT License.

> Media Exporter exposes Prometheus-compatible metrics directly. No adapter, Pushgateway, or custom collector is required.

## Highlights

- Static Linux binary with no database, Node.js, Python, container runtime, or runtime package dependencies.
- Release targets for amd64, arm64, armv7, armv6, and 386.
- Interactive installer in English and Simplified Chinese.
- Automatic CPU architecture and outbound IP country detection.
- Automatic region selection, manual region selection, AI-augmented mode, and full monitoring mode.
- Cached monitoring snapshots: Prometheus scrapes never trigger outbound probes.
- Ready-to-import Grafana dashboards for multi-node operations and single-node status walls.
- IPv4, IPv6, individual IP, and CIDR allowlists; loopback-only access by default.
- Hardened systemd service and OpenRC support with a dedicated non-login account.
- SHA-256 verified release archives with explicit safe upgrades and no unattended automatic updates.

## Supported Probes

| Scope | Services |
| --- | --- |
| Global | Netflix, Disney+, YouTube Premium, Prime Video, DAZN, Paramount+ |
| North America | Hulu, Peacock, Philo, Sling TV, CBC Gem |
| Europe | BBC iPlayer, ITVX, ZDF, Channel 4, France.tv, Canal+ |
| Japan | Abema, NHK+, TVer, DMM TV, FOD |
| Korea | TVING, Coupang Play, KBS Domestic |
| Hong Kong | MyTVSuper, ViuTV, HOY TV |
| Taiwan | Hami Video, Ofiii, MyVideo, Friday Video |
| Southeast Asia | meWATCH, Viu, Bilibili SEA |
| Oceania | ABC iview, SBS on Demand, 10 Play, 9Now |
| AI | ChatGPT, Gemini, Claude |

Provider behavior changes over time. When an upstream response can no longer be classified safely, Media Exporter reports `parse_error` or `unexpected` instead of guessing an unlock result.

## Installation

On a Linux server using systemd or OpenRC, run the standalone interactive installer:

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh)
```

The server needs root or sudo access, `curl` or `wget`, `tar`, and outbound HTTPS access to GitHub.

The installer asks for: language, monitoring scope, interval in minutes, listening address, listening port, IP allowlist, and installation directory. Choosing public access requires an explicit second confirmation.

Automatic mode monitors Global services plus the detected server region. A manually selected region also includes Global services. AI mode monitors Global services, the detected server region, and AI services together.

Defaults:

- Interval: `30` minutes
- Listening address: `0.0.0.0`, every IPv4 interface; enter `127.0.0.1` to bind this host only
- Port: `9111`
- Installation directory: `/opt/media-exporter`
- Access: `127.0.0.1/32` and `::1/128` only

The listening address decides which interfaces accept a TCP connection; the allowlist decides which source addresses receive a response. With the default `0.0.0.0` the port is reachable from the IPv4 network and every non-allowlisted request is answered with HTTP 403, so restrict the port in the firewall as well, or bind `127.0.0.1` when Prometheus runs on the same host.

The installer prints the configured metrics address. With the default listening address, verify the service locally:

```bash
curl -fsS http://127.0.0.1:9111/-/healthy
curl -fsS http://127.0.0.1:9111/metrics | head
```

If Prometheus runs on another server, add only that server's IP or CIDR to the allowlist and permit TCP port `9111` from the same source in the firewall.

### Upgrade and uninstall

Upgrades use the same installer. It compares the installed and requested semantic versions: a newer version is installed, an equal version is skipped, and a lower version is rejected. It preserves `config.json`, validates the existing configuration before replacing the binary, and automatically restores the previous binary if startup or the health check fails.

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) upgrade
```

Use the complete GitHub Release tag to install a specific version:

```bash
MEDIA_EXPORTER_VERSION=v1.2.3 \
  bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) upgrade
```

The default uninstall removes the service and binary while preserving configuration, configuration backups, and the dedicated service account:

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) uninstall
```

Add `--purge` to also delete configuration, backups, the OpenRC log, and the dedicated service account. The script requires a second `PURGE` confirmation:

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) uninstall --purge
```

### Build and install from source

```bash
go build -o ./media-exporter ./cmd/media-exporter
sudo MEDIA_EXPORTER_BINARY="$PWD/media-exporter" \
  MEDIA_EXPORTER_SOURCE_DIR="$PWD" \
  bash scripts/install.sh
```

### Run manually

```bash
go build -o media-exporter ./cmd/media-exporter
cp config.example.json config.json
./media-exporter --config ./config.json --check-config
./media-exporter --config ./config.json
```

## Optional Rechecks, Retries, and Public IP Watch

Three settings in `config.json`, all `false` by default, shorten the time between a change and an accurate result without raising the monitoring frequency:

| Field | Effect when `true` |
| --- | --- |
| `recheck_failures` | A service that turns `restricted`, `blocked`, or `banned` is probed once more right away. If the second probe is unlocked, the first result is discarded; an ongoing failure is not rechecked every cycle. Since v0.3.0 |
| `retry_inconclusive` | A service that ends in `timeout`, `network_error`, `parse_error`, or `unexpected` is probed again after 5 seconds and, if needed, after another 15 seconds. The first conclusive result counts; without one, the original result stays. Retries add at most one minute to a cycle, and a service that stays inconclusive for three cycles in a row is no longer retried until it gives a conclusive result. Each retried service is noted in the log with the reason. Since v0.4.0 |
| `watch_public_ip` | The public IPv4 address is looked up about once a minute through `https://www.cloudflare.com/cdn-cgi/trace`. When it changes, a full cycle starts right away and the interval restarts from there. Leave it off on servers whose outbound address keeps rotating. Since v0.3.0 |

Related metrics, since v0.3.0:

| Metric | Type | Meaning |
| --- | --- | --- |
| `media_exporter_probe_failure_streak` | gauge | Consecutive `restricted`, `blocked`, or `banned` results per service and IP version; always exported |
| `media_exporter_public_ip_since_timestamp_seconds` | gauge | Since when the current public IPv4 address has been seen; only with `watch_public_ip` |
| `media_exporter_public_ip_changes_total` | counter | Public IPv4 address changes since the exporter started; only with `watch_public_ip` |

The address itself never appears in metrics or logs.

> Unknown configuration fields are rejected, so a release older than a setting does not start with it. Upgrade the binary first and edit `config.json` afterwards; to go back, remove the settings first and then replace the binary.

## HTTP Endpoints

- `/metrics` — Prometheus text exposition format.
- `/-/healthy` — process health check.
- `/-/ready` — returns success after the first monitoring cycle completes.

## Prometheus Quick Start

Add Media Exporter as a regular scrape target in `prometheus.yml`:

```yaml
scrape_configs:
  - job_name: media-exporter
    scrape_interval: 1m
    scrape_timeout: 10s
    static_configs:
      - targets: ["127.0.0.1:9111"]
```

Prometheus scrapes the last completed monitoring snapshot, so a scrape does not trigger new provider requests. Query `up{job="media-exporter"}` after reloading Prometheus; a value of `1` confirms that collection is working.

For remote targets, multiple servers, Docker networking, firewall and allowlist setup, metric reference, example queries, and alert rules, see the [Prometheus integration guide](docs/prometheus.md).

## Grafana Dashboards

The repository includes two dashboard layouts under [`dashboard/grafana/`](dashboard/grafana/), each provided as separate English and Simplified Chinese JSON files:

- Fleet Operations for multi-node status, trends, comparisons, grouped service matrices, failures, egress, and diagnostics.
- Status Wall for a single-node kiosk view whose provider-group cards follow the current results for the selected instance and IP family.

They require Media Exporter v0.2.0 or later and a Grafana Prometheus data source. See the [Grafana dashboard guide](docs/grafana.md) for target labels, import steps, variables, metric semantics, IPv6 behavior, upgrade notes, and troubleshooting.

## Security Model

- Loopback access is always allowed; remote access must be explicitly allowlisted.
- Access checks use the direct TCP peer address and do not trust `X-Forwarded-For`.
- Probe traffic uses the server's direct outbound connection and ignores proxy environment variables.
- Response bodies are limited to 4 MiB and every outbound request has a timeout.
- Metrics do not expose upstream response bodies or detailed error strings.
- The systemd service has no Linux capabilities and runs with a read-only system view.

See [SECURITY.md](SECURITY.md) for vulnerability reporting.

## Documentation

- [Prometheus integration](docs/prometheus.md)
- [Prometheus integration (Simplified Chinese)](docs/prometheus.zh-CN.md)
- [Grafana dashboards](docs/grafana.md)
- [Grafana dashboards (Simplified Chinese)](docs/grafana.zh-CN.md)
- [Server configuration and operations](docs/server.md)
- [Server guide (Simplified Chinese)](docs/server.zh-CN.md)

## Development

```bash
go test ./...
go test -race ./...
go vet ./...
bash -n scripts/install.sh
bash scripts/install_test.sh
shellcheck scripts/install.sh scripts/install_test.sh
```

Please read [CONTRIBUTING.md](CONTRIBUTING.md) before proposing a new provider probe.

## Acknowledgements

The project was informed by publicly observable behavior from tools such as [RegionRestrictionCheck](https://github.com/1-stream/RegionRestrictionCheck), [IP.Check.Place](https://ip.check.place), and [SpiritYSDX/ecs](https://gitlab.com/spiritysdx/za). Media Exporter is an independent implementation and does not include those projects as runtime dependencies.

## License

[MIT](LICENSE)

## Disclaimer

Media Exporter is not affiliated with any monitored provider. Use it responsibly and comply with provider terms and applicable laws.
