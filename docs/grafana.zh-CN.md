# Grafana 仪表盘

[English](grafana.md)

Media Exporter 提供两种可直接导入的 Grafana 仪表盘布局，数据来自 Media Exporter v0.2.0 及以上版本输出的 Prometheus 指标。每种布局都有独立的简体中文和英文版本。

| 仪表盘 | 简体中文 | 英文 | 用途 |
| --- | --- | --- | --- |
| 节点集群运维 | [`media-exporter-fleet-ops-cn.json`](../dashboard/grafana/media-exporter-fleet-ops-cn.json) | [`media-exporter-fleet-ops-en.json`](../dashboard/grafana/media-exporter-fleet-ops-en.json) | 多节点总览、趋势、横向比较、按分组拆分的服务矩阵、故障、出口信息和采集诊断 |
| 解锁状态大屏 | [`media-exporter-status-wall-cn.json`](../dashboard/grafana/media-exporter-status-wall-cn.json) | [`media-exporter-status-wall-en.json`](../dashboard/grafana/media-exporter-status-wall-en.json) | 单节点大屏，固定显示十个服务分组，并提供紧凑的健康状态 |

## 使用条件

- 所有监测节点运行 Media Exporter v0.2.0 或以上版本。
- Prometheus 已成功采集 Media Exporter。
- Grafana 已配置 Prometheus 数据源。
- 推荐使用 Grafana 11.3 或更新版本。JSON 使用了 Grafana 11.3 下的表格转换、重复面板和字段配置。
- 每个节点都有稳定、易读的 `instance` target label。

仪表盘只使用 Grafana 内置 Prometheus 数据源和标准面板，不需要安装额外插件。

## Prometheus 节点标签

使用 `instance` 作为稳定节点名。仪表盘刻意从 Prometheus 的 `up` 指标获取节点选项，因此抓取失败、返回 HTTP 403 或尚未完成首轮检测的目标仍然可以被选择。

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

不要添加名为 `region` 或 `probe_group` 的 target label，这些名称属于 exporter 指标。

## 导入方法

1. 先确认 `up{job="media-exporter"}` 返回所有已配置目标。
2. 在 Grafana 中打开 **Dashboards → New → Import**。
3. 从 `dashboard/grafana/` 上传所需布局的简体中文或英文 JSON。
4. Grafana 要求选择 `$datasource` 时，指定正确的 Prometheus 数据源。
5. 如有需要，用相同方式导入另一种布局或语言版本。

简体中文仪表盘保留原有固定 UID，因此可以直接覆盖更新以前导入的版本：

- `media-exporter-fleet`
- `media-exporter-wall`

英文仪表盘使用独立 UID：

- `media-exporter-fleet-en`
- `media-exporter-wall-en`

两种语言可以同时存在。以后导入相同 UID 的新版 JSON，并允许覆盖，即可更新对应语言的已有仪表盘。

## 仪表盘变量

| 变量 | 含义 |
| --- | --- |
| `datasource` | Grafana Prometheus 数据源 |
| `job` | Prometheus job，从 `up` 获取 |
| `instance` | 易读节点名，从 `up` 获取，因此故障目标不会从下拉框消失 |
| `probe_group` | 服务商目录分组；在集群仪表盘中用于筛选，在状态大屏中作为固定十项重复源 |
| `service` | 服务 ID，仅集群仪表盘提供 |
| `ip_version` | 聚合面板使用的 IPv4/IPv6 多选筛选 |
| `ip_version_single` | 矩阵和状态大屏使用的单一 IP 族 |
| `state` | 仅用于状态矩阵的结果筛选 |
| `interval_m` | 与 `config.json` 中 `interval_minutes` 对应的隐藏常量，默认 `30` |

如果节点监测周期不是 30 分钟，应在两份仪表盘设置中修改隐藏的 `interval_m`。过期节点查询使用 `2 × interval_m` 作为阈值。

## 指标口径

仪表盘将服务可用性和探针质量分开计算。

```text
解锁率 = unlocked / (unlocked | restricted | blocked | banned | rate_limited)

探针有效率 = 确定性结果 / 所有非 unsupported 结果
```

`timeout`、`network_error`、`parse_error` 和 `unexpected` 属于技术故障。它们会降低探针有效率，但不会被悄悄当作服务未解锁。

节点集群仪表盘顶部的解锁率按确定性探针结果加权。不同节点会因 selection 模式和可用 IP 族而运行不同数量的探针，因此该值不是各节点百分比的简单平均。需要横向比较时，应查看节点明细和解锁率最低五名面板。

## 服务分组

`probe_group` 表示服务商目录分组；`media_exporter_ip_info` 上的 `region_group` 表示节点检测到的出口位置，两者不可混用。

状态大屏始终生成以下十个分区：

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

未被 selection 选中的分组仍会保留，并显示为“未监控”，而不是从大屏消失。这里仅固定分组枚举，具体服务 ID 仍完全由指标标签驱动。如果 exporter 将来增加新的分组，需要同步更新状态大屏中的 custom 变量。

## No data 与 IPv6

| 现象 | 含义 |
| --- | --- |
| `up == 0` | Prometheus 无法抓取目标；检查路由、防火墙、监听地址和 allowlist |
| `media_exporter_ready == 0` | 首轮监测仍在运行 |
| `last_probe_*` 缺失 | 首轮尚未完成 |
| `ip_available{ip_version="6"} == 0` | 节点没有可用的直接 IPv6 出口 |
| IPv6 `state="unsupported"` | IPv6 出口存在，但该服务探针不支持 IPv6 |
| IPv6 不支持数量为 0 | IPv6 已参与检测，且当前筛选的服务都支持 IPv6 |
| `ip_info` 缺失 | 首轮未完成，或出口地理识别失败 |
| 分组结果缺失 | selection 未选择该分组、IP 族未参与，或当前筛选下没有确定性结果 |

仪表盘不会把这些语义不同的状态统一转换成数值 0。

## 升级说明

Media Exporter v0.2.0 为所有 `media_exporter_probe_*` series 增加了 `probe_group`。Prometheus 会保留旧 series，但带 `probe_group` 筛选的历史查询从 exporter 升级时开始。

节点集群仪表盘底部折叠的“原始指标与升级校验”区域会显示各节点版本和 `probe_group` 标签覆盖率。在依赖分组历史比较前，应先完成所有节点升级。

## 验证与排障

排查面板配置前，先在 Prometheus 或 Grafana Explore 中执行：

```promql
up{job="media-exporter"}
media_exporter_ready{job="media-exporter"}
media_exporter_probe_result{job="media-exporter"} == 1
media_exporter_build_info{job="media-exporter"}
```

如果仪表盘没有节点选项，先检查数据源和 job；如果 `up` 存在但 exporter 指标缺失，查看 Prometheus target 错误以及 exporter allowlist。

Prometheus 采集配置和完整指标定义请参阅 [Prometheus 接入指南](prometheus.zh-CN.md)。
