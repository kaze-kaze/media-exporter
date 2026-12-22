# Prometheus 接入指南

[English](prometheus.md)

Media Exporter 在 `/metrics` 原生输出 Prometheus 文本指标，无需额外部署适配器、Pushgateway、sidecar 或自定义采集器。每次抓取只读取上一轮已经完成的监测快照，不会触发新的服务商请求。

## 接入前检查

先在运行 Media Exporter 的服务器上确认服务状态：

```bash
curl -fsS http://127.0.0.1:9111/-/healthy
curl -fsS http://127.0.0.1:9111/-/ready
curl -fsS http://127.0.0.1:9111/metrics | head
```

首次启动时，`/-/ready` 会在第一轮监测完成前返回 HTTP 503，这是正常现象。

## 同机部署快速配置

Prometheus 和 Media Exporter 都直接运行在同一台服务器上时，让 exporter 绑定 `127.0.0.1:9111`，然后在 `prometheus.yml` 中加入：

```yaml
scrape_configs:
  - job_name: media-exporter
    scrape_interval: 1m
    scrape_timeout: 10s
    static_configs:
      - targets: ["127.0.0.1:9111"]
```

推荐的一分钟抓取周期与 `interval_minutes` 相互独立。Prometheus 每分钟读取缓存指标，Media Exporter 则按照自己的监测周期运行服务商探针。

## 远程与多服务器采集

远程采集需要同时放通两层控制：

1. `listen` 必须绑定 Prometheus 可以访问的地址。
2. `allowlist` 和服务器防火墙只能允许 Prometheus 的实际来源地址或可信网段。

### Exporter 配置

下面是一份完整示例：监听所有 IPv4 网卡，并允许文档示例地址 `192.0.2.10` 上的 Prometheus 访问：

```json
{
  "language": "zh",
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

请把 `192.0.2.10/32` 替换为 exporter 实际看到的来源地址。Prometheus 经过 VPN、NAT 网关或反向代理访问时，这个地址可能与 Prometheus 主机的主地址或公网地址不同。

修改 `/opt/media-exporter/config.json` 后，先校验再重启：

```bash
sudo /opt/media-exporter/media-exporter \
  --config /opt/media-exporter/config.json \
  --check-config
sudo systemctl restart media-exporter
```

使用 OpenRC 时，改为执行 `sudo rc-service media-exporter restart`。

安装器不会自动修改防火墙。TCP `9111` 应当只允许 `allowlist` 中同一地址或网段访问。

### Prometheus 配置

需要为不同目标设置易读标签时，每台服务器使用一个独立的静态配置：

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

`instance` 用于提供稳定、易读的服务器名称；部署位置可使用 `site` 或 `location` 等自定义标签。不要添加名为 `region` 的目标标签，因为 Media Exporter 已经使用 `region` 表示服务商检测结果。

## Prometheus 运行在 Docker 中

在 Prometheus 容器内部，`127.0.0.1` 指向容器自身，而不是 Docker 宿主机。如果 Media Exporter 运行在宿主机上，先检查 Prometheus 所在网络：

```bash
docker network inspect <prometheus-network> \
  --format '{{range .IPAM.Config}}{{println .Gateway .Subnet}}{{end}}'
```

如果结果显示网关为 `172.19.0.1`、网段为 `172.19.0.0/16`，则：

- Prometheus target 使用 `172.19.0.1:9111`；
- exporter 的 `allowlist` 加入 `172.19.0.0/16`；
- 宿主机防火墙允许该 Docker 网段访问 TCP `9111`；
- 继续拒绝无关公网来源访问该端口。

Docker 网络因环境而异，必须检查当前网络，不要直接照抄其他服务器的网关地址。

## 校验并重新加载 Prometheus

重新加载前先检查配置：

```bash
promtool check config /etc/prometheus/prometheus.yml
sudo kill -HUP "$(pidof prometheus)"
```

Prometheus 运行在容器中时，使用容器内同版本的 `promtool`，校验通过后发送 `SIGHUP`：

```bash
docker exec <prometheus-container> \
  promtool check config /etc/prometheus/prometheus.yml
docker kill --signal=HUP <prometheus-container>
```

如果容器把 `prometheus.yml` 挂载到了其他位置，请使用实际路径。抓取配置发生变化时只需重新加载，不必重启整个容器。

## 验证采集结果

重新加载后，在 Prometheus 中依次查询：

```promql
up{job="media-exporter"}
```

所有目标都应返回 `1`。

```promql
media_exporter_ready{job="media-exporter"}
```

第一轮监测完成后，该指标应变为 `1`。

```promql
time() - media_exporter_last_probe_timestamp_seconds{job="media-exporter"}
```

该查询显示上一轮完整快照距今的秒数。每当新一轮监测完成时，这个值应当重新降低。

## 指标说明

除 `media_exporter_public_ip_changes_total` 为 counter 外，其余指标类型均为 gauge。

| 指标 | 标签 | 含义 |
| --- | --- | --- |
| `media_exporter_build_info` | `version`、`commit` | 当前 exporter 的构建版本 |
| `media_exporter_ready` | — | 是否至少完成过一轮监测 |
| `media_exporter_probe_cycle_running` | — | 当前是否正在运行监测周期 |
| `media_exporter_last_probe_timestamp_seconds` | — | 上一轮完整监测结束时的 Unix 时间戳 |
| `media_exporter_last_probe_duration_seconds` | — | 上一轮完整监测的耗时 |
| `media_exporter_ip_available` | `ip_version` | 当前 IP 协议是否具有直接出口连接 |
| `media_exporter_ip_info` | `ip_version`、`country`、`region_group`、`source` | 检测到的出口位置元数据 |
| `media_exporter_probe_result` | `service`、`name`、`probe_group`、`ip_version`、`state`、`region` | 当前服务商检测结果；生效状态对应的序列值为 `1` |
| `media_exporter_probe_success` | `service`、`name`、`probe_group`、`ip_version` | 服务商是否返回了可明确判断的结果 |
| `media_exporter_probe_duration_seconds` | `service`、`name`、`probe_group`、`ip_version` | 单项服务商检测耗时 |
| `media_exporter_probe_timestamp_seconds` | `service`、`name`、`probe_group`、`ip_version` | 单项检测开始时的 Unix 时间戳 |
| `media_exporter_probe_failure_streak` | `service`、`name`、`probe_group`、`ip_version` | 连续多少次为 `restricted`、`blocked` 或 `banned` |
| `media_exporter_public_ip_since_timestamp_seconds` | — | 从什么时候起看到的是当前公网 IPv4，Unix 时间戳；需要开启 `watch_public_ip` |
| `media_exporter_public_ip_changes_total` | — | 程序启动以来公网 IPv4 变化的次数；需要开启 `watch_public_ip` |

服务解锁后，`media_exporter_probe_failure_streak` 归 `0`。`timeout`、`rate_limited` 等未能得出结论的结果既不增加也不清零。公网 IPv4 变化会清零 IPv4 的计数，重启程序会清零全部计数。

`media_exporter_public_ip_since_timestamp_seconds` 最初为程序启动的时间。地址变化后，它与新地址上的第一轮结果同时发布，不会提前出现。

`media_exporter_probe_success` 表示“探针是否获得明确结果”，并不表示服务是否可用。`blocked`、`banned` 或 `rate_limited` 都属于可明确识别的响应，因此对应的 success 仍为 `1`。判断服务可用性时应查询 `media_exporter_probe_result`。

`probe_group` 表示服务商目录分组，例如 `global`、`europe` 或 `ai`。它不同于 `media_exporter_ip_info` 上的 `region_group`；后者表示检测到的出口地区。

## 常用查询

查看当前所有服务状态：

```promql
media_exporter_probe_result{job="media-exporter"} == 1
```

查看探针技术故障：

```promql
media_exporter_probe_result{
  job="media-exporter",
  state=~"timeout|network_error|parse_error|unexpected"
} == 1
```

查看服务商拒绝或不可用状态：

```promql
media_exporter_probe_result{
  job="media-exporter",
  state=~"blocked|banned|rate_limited"
} == 1
```

查看检测到的出口位置：

```promql
media_exporter_ip_info{job="media-exporter"} == 1
```

## Grafana 仪表盘

仓库在 `dashboard/grafana/` 下提供简体中文和英文两套可直接导入的节点集群运维仪表盘与单节点状态大屏。仪表盘使用 `probe_group` 表示服务商目录分组，使用 `region_group` 表示节点出口位置，并通过 `up` 获取 job 和节点选项，确保抓取失败的目标仍然可以被选择。

导入步骤、变量、指标口径、IPv6 与 No data 语义以及升级说明请参阅 [Grafana 仪表盘指南](grafana.zh-CN.md)。

## 告警规则示例

下面是一组偏保守的起始配置。快照过期阈值按默认 30 分钟监测周期设置；如果提高了 `interval_minutes`，应同步增加阈值。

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
          summary: "Media Exporter 无法访问：{{ $labels.instance }}"

      - alert: MediaExporterNotReady
        expr: media_exporter_ready{job="media-exporter"} == 0
        for: 15m
        labels:
          severity: warning
        annotations:
          summary: "Media Exporter 尚未完成首轮监测：{{ $labels.instance }}"

      - alert: MediaExporterSnapshotStale
        expr: time() - media_exporter_last_probe_timestamp_seconds{job="media-exporter"} > 3600
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "Media Exporter 数据长期未更新：{{ $labels.instance }}"

      - alert: MediaExporterProbeError
        expr: media_exporter_probe_result{job="media-exporter",state=~"timeout|network_error|parse_error|unexpected"} == 1
        for: 10m
        labels:
          severity: warning
        annotations:
          summary: "{{ $labels.instance }} 上的 {{ $labels.name }} 检测失败"
```

将规则保存到 Prometheus `rule_files` 已包含的文件中，使用 `promtool` 校验完整配置，再重新加载 Prometheus。

## 常见故障

| 现象 | 常见原因 | 检查方向 |
| --- | --- | --- |
| 返回 HTTP 403 | Prometheus 的直接来源地址不在 `allowlist` | 确认实际连接来源，并同步修改白名单和防火墙 |
| Connection refused | Media Exporter 未运行或绑定了其他地址 | 检查服务状态、`listen` 和 TCP `9111` |
| 抓取超时 | 防火墙、路由、VPN 或 Docker 网络路径不通 | 从 Prometheus 宿主机或容器网络空间测试连接 |
| Docker 中只有 `127.0.0.1` 目标失败 | 该地址指向 Prometheus 容器自身 | 改用宿主机网关或可访问的私网地址 |
| `up = 1` 但 `media_exporter_ready = 0` | 第一轮监测尚未完成 | 根据探针数量和超时配置继续等待 |
| `up = 1` 但某项服务显示不可用 | 这是服务商检测结果，不是 Prometheus 抓取失败 | 查看 `media_exporter_probe_result` 的 `state` 标签 |

## 安全建议

- Prometheus 与各 exporter 之间优先使用私网、WireGuard 或 Tailscale。
- `allowlist` 只填写明确地址或可信 CIDR；除非确实需要公开访问，否则不要使用 `0.0.0.0/0`。
- 在宿主机或云防火墙中实施相同的来源限制，应用白名单不能替代网络层过滤。
- 内置监听器使用明文 HTTP；需要 TLS 或身份认证时，应由可信反向代理终止连接。
- 访问控制依据直接 TCP 对端地址，不信任 `X-Forwarded-For`。使用反向代理时，应将代理地址加入白名单，并在代理层实施客户端访问策略。

Exporter 安装、配置字段、服务管理、升级和卸载说明请参阅[服务端说明](server.zh-CN.md)。
