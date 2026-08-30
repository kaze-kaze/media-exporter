# Grafana Dashboards

[Simplified Chinese](grafana.zh-CN.md)

Media Exporter includes two ready-to-import Grafana dashboard layouts backed by the Prometheus metrics exposed by Media Exporter v0.2.0 and later. Each layout is available in English and Simplified Chinese.

| Dashboard | English | Simplified Chinese | Purpose |
| --- | --- | --- | --- |
| Fleet Operations | [`media-exporter-fleet-ops-en.json`](../dashboard/grafana/media-exporter-fleet-ops-en.json) | [`media-exporter-fleet-ops-cn.json`](../dashboard/grafana/media-exporter-fleet-ops-cn.json) | Multi-node summary, trends, comparisons, grouped service matrices, failures, egress information, and collection diagnostics |
| Status Wall | [`media-exporter-status-wall-en.json`](../dashboard/grafana/media-exporter-status-wall-en.json) | [`media-exporter-status-wall-cn.json`](../dashboard/grafana/media-exporter-status-wall-cn.json) | Single-node kiosk view with ten fixed service-group sections and compact health context |

## Requirements

- Media Exporter v0.2.0 or later on every monitored node.
- Prometheus successfully scraping the Media Exporter targets.
- A Prometheus data source configured in Grafana.
- Grafana 11.3 or later is recommended. The JSON uses table transformations, repeated panels, and field options authored with Grafana 11.3.
- A stable, readable `instance` target label for every node.

The dashboards do not require Grafana plugins beyond the built-in Prometheus data source and standard panels.

## Prometheus Target Labels

Use `instance` as the stable node name. The dashboards intentionally derive node choices from Prometheus `up`, so a target remains selectable when scraping fails, returns HTTP 403, or has not completed its first probe cycle.

```yaml
scrape_configs:
  - job_name: media-exporter
    scrape_interval: 1m
    scrape_timeout: 10s
    static_configs:
      - targets: ["media-hk.example.com:9111"]
        labels:
          instance: hk-01
          site: hk
      - targets: ["media-uk.example.com:9111"]
        labels:
          instance: uk-lon-01
          site: uk-lon
```

Do not add a target label named `region` or `probe_group`. Those names belong to exporter metrics.

## Import

1. Confirm that `up{job="media-exporter"}` returns every configured target.
2. In Grafana, open **Dashboards → New → Import**.
3. Upload the English or Simplified Chinese JSON for the dashboard layout you want from `dashboard/grafana/`.
4. Select the intended Prometheus data source when Grafana asks for `$datasource`.
5. Import the other layout or language variant in the same way if needed.

The Simplified Chinese dashboards retain the original stable UIDs so they update earlier imports:

- `media-exporter-fleet`
- `media-exporter-wall`

The English dashboards use separate UIDs:

- `media-exporter-fleet-en`
- `media-exporter-wall-en`

The two languages can therefore coexist. Importing a later copy with the same UID updates that language's existing dashboard when overwrite is allowed.

## Dashboard Variables

| Variable | Meaning |
| --- | --- |
| `datasource` | Grafana Prometheus data source |
| `job` | Prometheus job, discovered from `up` |
| `instance` | Readable node name, discovered from `up` so failed targets remain selectable |
| `probe_group` | Provider catalog group; a filter in Fleet Operations and a fixed ten-value repeat source in Status Wall |
| `service` | Provider service ID, available in Fleet Operations |
| `ip_version` | Multi-select IPv4/IPv6 filter for aggregate panels |
| `ip_version_single` | Single IP family for matrices and the status wall |
| `state` | Matrix-only result-state filter |
| `interval_m` | Hidden constant matching `config.json` `interval_minutes`; default `30` |

If nodes use a monitoring interval other than 30 minutes, edit the hidden `interval_m` constant in both dashboards. The stale-node query uses `2 × interval_m`.

## Metric Semantics

The dashboards keep service availability separate from probe quality.

```text
unlock rate = unlocked / (unlocked | restricted | blocked | banned | rate_limited)

probe quality = definitive results / all non-unsupported results
```

`timeout`, `network_error`, `parse_error`, and `unexpected` are technical failures. They reduce probe quality but are not silently treated as a locked service.

The Fleet Operations headline unlock rate is weighted by definitive probe results. Nodes can run different probe counts because selection mode and available IP families differ, so the headline is not a simple average of per-node percentages. Per-node comparisons are available in the node table and the lowest-five panel.

## Service Groups

`probe_group` describes the provider catalog group. It is different from `region_group` on `media_exporter_ip_info`, which describes the detected outbound location.

The Status Wall always creates these ten sections:

```text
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
```

An unselected group stays visible as **Not monitored** instead of disappearing. The list contains groups only; individual service IDs remain entirely label-driven. Add a new value to the Status Wall custom variable if the exporter catalog gains another group.

## No Data and IPv6

| Observation | Meaning |
| --- | --- |
| `up == 0` | Prometheus cannot scrape the target; check routing, firewall, listen address, and allowlist |
| `media_exporter_ready == 0` | The first monitoring cycle is still running |
| Missing `last_probe_*` | The first cycle has not completed |
| `ip_available{ip_version="6"} == 0` | The node has no usable direct IPv6 egress |
| IPv6 `state="unsupported"` | IPv6 exists, but that provider probe does not support it |
| Zero unsupported probes | IPv6 participated and every selected provider supports it |
| Missing `ip_info` | The first cycle is incomplete or outbound geolocation failed |
| Missing group result | Selection excluded the group, the IP family did not participate, or no definitive result exists under the current filters |

The dashboards avoid converting these distinct states into a generic numeric zero.

## Upgrade Notes

Media Exporter v0.2.0 added `probe_group` to all `media_exporter_probe_*` series. Prometheus retains the old series, but queries filtering by `probe_group` begin at the exporter upgrade point.

The collapsed **Raw Metrics** section in Fleet Operations shows each node's build information and current `probe_group` label coverage. Upgrade all nodes before relying on group-filtered historical comparisons.

## Verification

Run these queries in Prometheus or Grafana Explore before diagnosing panel configuration:

```promql
up{job="media-exporter"}
media_exporter_ready{job="media-exporter"}
media_exporter_probe_result{job="media-exporter"} == 1
media_exporter_build_info{job="media-exporter"}
```

If a dashboard has no node choices, verify the selected data source and job first. If `up` exists but exporter metrics do not, inspect the Prometheus target error and the exporter allowlist.

For collection setup and metric definitions, see the [Prometheus integration guide](prometheus.md).
