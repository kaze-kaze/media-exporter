# Server Guide

[Simplified Chinese](server.zh-CN.md)

## Installation Flow

The installer verifies Linux, CPU architecture, outbound country, and the service manager before starting the bilingual interactive setup. After confirmation, it:

1. Downloads the archive matching the current architecture and verifies its SHA-256 checksum.
2. Creates the non-login `media-exporter` service account.
3. Installs the binary and configuration; upgrades retain the previous binary and a timestamped configuration backup.
4. Installs a systemd or OpenRC service and enables it at boot.
5. Starts the service and checks the local health endpoint; failures include service status and recent logs.

Default paths:

- Binary: `/opt/media-exporter/media-exporter`
- Configuration: `/opt/media-exporter/config.json`
- systemd unit: `/etc/systemd/system/media-exporter.service`
- OpenRC service: `/etc/init.d/media-exporter`

## Configuration

| Field | Description |
| --- | --- |
| `language` | `en` or `zh` |
| `listen` | HTTP listen address; default `:9111` |
| `interval_minutes` | Monitoring interval, minimum 1 minute |
| `selection` | Automatic, regional, AI-augmented, or full monitoring |
| `detected_country` | Two-letter installation-time country code used as the automatic-mode fallback |
| `allowlist` | IPv4, IPv6, individual address, or CIDR entries |
| `concurrency` | Maximum concurrent probes; default 4 |
| `request_timeout_seconds` | Per-probe timeout; default 12 seconds |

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

## Result States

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
