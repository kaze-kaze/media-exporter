# Server Guide

[Simplified Chinese](server.zh-CN.md)

## Requirements

- A Linux server using systemd or OpenRC.
- Root access or a user with sudo permission.
- `curl` or `wget`, `tar`, and a SHA-256 implementation (`sha256sum` or OpenSSL).
- Outbound HTTPS access to GitHub and to the services being monitored.

## Installation Flow

The installer verifies Linux, CPU architecture, outbound country, and the service manager before starting the bilingual interactive setup. After confirmation, it:

1. Downloads the archive matching the current architecture and verifies its SHA-256 checksum.
2. Creates the non-login `media-exporter` service account.
3. Installs the binary and configuration; existing configuration is backed up before replacement.
4. Installs a systemd or OpenRC service and enables it at boot.
5. Starts the service and checks the health endpoint over the loopback address; failures include service status and recent logs.

Use a dedicated installation directory. Shared system directories such as `/opt`, `/usr/local`, and their trailing-slash or symlink aliases are rejected before permissions or files change.

If the first installation fails and the service is not running, run the installer again. After a `YES` confirmation, it reuses the existing directory and lets you reconfigure the service, backing up the old configuration first. A running installation is not overwritten; use `upgrade` or `uninstall` instead.

When the listening address is a wildcard (`0.0.0.0`, `::`) or a loopback address, the installer verifies `/-/healthy` over loopback, which the allowlist always contains. When the socket is bound to a specific non-loopback address, the local probe would originate from that same address and the allowlist may reject it, so the installer confirms the service stays active instead and says so.
The loopback-only default allowlist cannot reach a socket bound exclusively to a non-loopback address, so the installer requires an explicit allowlist in that case.

Default paths:

- Binary: `/opt/media-exporter/media-exporter`
- Configuration: `/opt/media-exporter/config.json`
- systemd unit: `/etc/systemd/system/media-exporter.service`
- OpenRC service: `/etc/init.d/media-exporter`

Verify the installation locally before changing firewall rules:

```bash
curl -fsS http://127.0.0.1:9111/-/healthy
curl -fsS http://127.0.0.1:9111/-/ready
curl -fsS http://127.0.0.1:9111/metrics | head
```

`/-/ready` may briefly return HTTP 503 while the first monitoring cycle is still running.

## Upgrade and uninstall

Use the same `install.sh` for upgrades:

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) upgrade
```

The upgrade flow reads the actual installation directory from the existing systemd or OpenRC service definition, then:

1. Downloads the release for the current architecture and verifies its SHA-256 checksum.
2. Compares the installed and requested semantic versions; only a newer version is accepted, an equal version is skipped, and a lower version is rejected.
3. Validates the existing `config.json` with the new binary and stops before replacement if it is incompatible.
4. Saves the current binary as `media-exporter.previous`, atomically replaces the executable, and leaves the configuration untouched.
5. Restarts and checks the service; a failed startup or health check automatically restores the previous binary.

Set a complete Release tag to install a specific version:

```bash
MEDIA_EXPORTER_VERSION=v1.2.3 \
  bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) upgrade
```

The default uninstall removes the service definition, boot registration, and binary while preserving configuration, configuration backups, and the dedicated service account:

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) uninstall
```

A purge also removes the installation directory, OpenRC log, and dedicated service account, and requires a `PURGE` confirmation:

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) uninstall --purge
```

## Configuration

| Field | Description |
| --- | --- |
| `language` | `en` or `zh` |
| `listen` | HTTP listen address as `host:port`; the host may be empty, a hostname, or a literal IPv4/IPv6 address. The installer accepts literal addresses and writes `0.0.0.0:9111` by default |
| `interval_minutes` | Monitoring interval, minimum 1 minute |
| `selection` | Automatic, regional, AI-augmented, or full monitoring |
| `detected_country` | Two-letter installation-time country code used as the automatic-mode fallback |
| `allowlist` | IPv4, IPv6, individual address, or CIDR entries |
| `concurrency` | Maximum concurrent probes; default 4 |
| `request_timeout_seconds` | Per-probe timeout; default 12 seconds |
| `recheck_failures` | Optional, default `false`, since v0.3.0. Probe a service once more as soon as it turns `restricted`, `blocked`, or `banned` |
| `watch_public_ip` | Optional, default `false`, since v0.3.0. Look the public IPv4 address up about once a minute and start a cycle when it changes |
| `retry_inconclusive` | Optional, default `false`, since v0.4.0. Probe a service again, up to twice, when it ends in `timeout`, `network_error`, `parse_error`, or `unexpected` |

Releases older than an optional field reject it and do not start. Upgrade the binary before adding such a field, and remove it before going back to an older binary.

Supported `selection` values:

```text
auto
global
north-america
europe
japan
korea
hong-kong
taiwan
southeast-asia
oceania
ai
all
```

Each cycle checks IPv4 and IPv6 independently. `auto` runs Global probes plus the region detected for each IP family. A manually selected region also includes Global probes. `ai` runs Global probes, the detected region, and AI probes together. `global` is the only regional selection that runs Global probes alone, while `all` runs the complete catalog. If live geolocation is unavailable, the exporter falls back to the installation-time country. Prometheus always reads the last completed snapshot and never triggers outbound probes.

Geolocation sources have independent timeout budgets so one slow source cannot exhaust the fallback requests. If a source responds over HTTP but its country cannot be determined, that IP family still participates in probes; `ip_available` remains `1` while `ip_info` is absent.

## Prometheus

For Prometheus running on the same server, the minimal scrape configuration is:

```yaml
scrape_configs:
  - job_name: media-exporter
    static_configs:
      - targets: ["127.0.0.1:9111"]
```

For a remote Prometheus server, add only its IP or CIDR to `allowlist` and open TCP port `9111` in the firewall only for that source. The installer does not modify firewall rules.

`listen` and `allowlist` are independent layers: `listen` decides which interfaces accept a TCP connection, `allowlist` decides which source addresses receive a response instead of HTTP 403. Binding `127.0.0.1` when Prometheus is local removes the socket from the network entirely.

See the [Prometheus integration guide](prometheus.md) for multi-target configuration, Docker networking, validation queries, the complete metric reference, alert rules, and troubleshooting.

## Result States

Probes assess anonymous regional availability, not account entitlements or actual playback. Page-based checks require recognized application markers; unknown pages, missing response fields, and obsolete endpoints are not treated as unlocked. Channel 4 currently has no verified success-response format: explicit blocking is still reported, but an otherwise unrecognized HTTP 200 returns `unexpected`.

| State | Meaning |
| --- | --- |
| `unlocked` | The service is available |
| `restricted` | Only a limited catalog is available |
| `blocked` | The service is unavailable in the detected region |
| `banned` | The provider rejected the IP or an upstream protection system intervened |
| `rate_limited` | The provider returned a rate limit |
| `timeout` | The request timed out |
| `network_error` | DNS, route, or connection failure |
| `parse_error` | The upstream response format changed |
| `unexpected` | The response is not yet classified |
| `unsupported` | The provider does not support the current IP family |

## Operations

systemd:

```bash
systemctl status media-exporter
journalctl -u media-exporter -n 50 --no-pager
systemctl restart media-exporter
```

OpenRC:

```bash
rc-service media-exporter status
tail -n 50 /var/log/media-exporter.log
rc-service media-exporter restart
```

Validate configuration before restarting:

```bash
/opt/media-exporter/media-exporter \
  --config /opt/media-exporter/config.json \
  --check-config
```
