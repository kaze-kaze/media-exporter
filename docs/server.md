# Server Guide

[Simplified Chinese](server.zh-CN.md)

## Installation Flow

The installer verifies Linux, CPU architecture, outbound country, and the service manager before starting the bilingual interactive setup. After confirmation, it:

1. Downloads the archive matching the current architecture and verifies its SHA-256 checksum.
2. Creates the non-login `media-exporter` service account.
3. Installs the binary and configuration; if a service definition already exists, install mode stops and directs the operator to `upgrade`.
4. Installs a systemd or OpenRC service and enables it at boot.
5. Starts the service and checks the local health endpoint; failures include service status and recent logs.

Default paths:

- Binary: `/opt/media-exporter/media-exporter`
- Configuration: `/opt/media-exporter/config.json`
- systemd unit: `/etc/systemd/system/media-exporter.service`
- OpenRC service: `/etc/init.d/media-exporter`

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
