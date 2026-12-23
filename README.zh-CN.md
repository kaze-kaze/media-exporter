# Media Exporter

[English](README.md) | 简体中文

[![CI](https://github.com/kaze-kaze/media-exporter/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/kaze-kaze/media-exporter/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26.6-00ADD8?logo=go&logoColor=white)](go.mod)

Media Exporter 是一个面向 Prometheus 的轻量级流媒体与 AI 服务区域可用性监测器。服务端使用 Go 标准库实现，以静态 Linux 单文件程序发布，并采用 MIT License 开源。

> Media Exporter 原生输出 Prometheus 兼容指标，无需额外部署适配器、Pushgateway 或自定义采集器。

## 核心特点

- Linux 静态单文件运行，无数据库、Node.js、Python、容器或运行时软件包依赖。
- 发布目标覆盖 amd64、arm64、armv7、armv6 和 386。
- 中英文交互式安装。
- 自动识别处理器架构和服务器出口 IP 地区。
- 支持自动地区、手动地区、AI 组合和全部监测模式。
- Prometheus 只读取缓存快照，抓取指标不会触发外部检测。
- 提供可直接导入的 Grafana 多节点运维仪表盘和单节点状态大屏。
- 支持 IPv4、IPv6、单 IP 和 CIDR 白名单，默认仅允许本机访问。
- systemd 安全加固、OpenRC 支持，并使用无登录权限的专用账号运行。
- 发布包使用 SHA-256 校验，支持手动安全升级，不进行无人值守自动更新。

## 支持的检测项目

| 范围 | 服务 |
| --- | --- |
| 全球 | Netflix、Disney+、YouTube Premium、Prime Video、DAZN、Paramount+ |
| 北美 | Hulu、Peacock、Philo、Sling TV、CBC Gem |
| 欧洲 | BBC iPlayer、ITVX、ZDF、Channel 4、France.tv、Canal+ |
| 日本 | Abema、NHK+、TVer、DMM TV、FOD |
| 韩国 | TVING、Coupang Play、KBS Domestic |
| 香港 | MyTVSuper、ViuTV、HOY TV |
| 台湾 | Hami Video、Ofiii、MyVideo、Friday Video |
| 东南亚 | meWATCH、Viu、Bilibili SEA |
| 大洋洲 | ABC iview、SBS on Demand、10 Play、9Now |
| AI | ChatGPT、Gemini、Claude |

服务商的接口行为可能随时变化。当上游响应无法安全识别时，Media Exporter 会返回 `parse_error` 或 `unexpected`，而不是猜测解锁结果。

## 一键安装

在使用 systemd 或 OpenRC 的 Linux 服务器上运行交互式安装器：

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh)
```

服务器需要 root 或 sudo 权限、`curl` 或 `wget`、`tar`，并能通过 HTTPS 访问 GitHub。

安装器会依次询问语言、监测范围、分钟级频率、监听地址、运行端口、IP 白名单和安装目录。选择允许所有 IP 时必须进行二次确认。

自动模式会监测 Global 项目和服务器检测到的地区；手动选择地区时同样会包含 Global 项目；AI 模式则同时监测 Global、服务器地区和 AI 项目。

默认配置：

- 监测频率：`30` 分钟
- 监听地址：`0.0.0.0`，即所有 IPv4 网卡；输入 `127.0.0.1` 表示仅监听本机
- 端口：`9111`
- 安装目录：`/opt/media-exporter`
- 访问范围：仅 `127.0.0.1/32` 和 `::1/128`

监听地址决定哪些网卡可以建立 TCP 连接，白名单决定哪些来源地址能拿到响应。使用默认的 `0.0.0.0` 时端口可从 IPv4 网络访问，不在白名单内的请求会收到 HTTP 403，因此请同时在防火墙上限制该端口；如果 Prometheus 就在本机，可直接绑定 `127.0.0.1`。

安装器会打印已配置的指标地址。使用默认监听地址时，可以在服务器上直接验证：

```bash
curl -fsS http://127.0.0.1:9111/-/healthy
curl -fsS http://127.0.0.1:9111/metrics | head
```

如果 Prometheus 位于另一台服务器，只把该服务器的 IP 或 CIDR 加入白名单，并在防火墙中仅允许同一来源访问 TCP `9111` 端口。

### 升级与卸载

升级继续使用同一个安装脚本。脚本会按语义版本（SemVer）比较当前版本与目标版本：目标版本更高才升级，相同版本直接退出，较低版本会拒绝降级。升级会保留 `config.json`，先校验新版本是否兼容现有配置，再替换程序；如果服务启动或健康检查失败，会自动恢复上一版本。

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) upgrade
```

指定版本时使用完整的 GitHub Release 标签：

```bash
MEDIA_EXPORTER_VERSION=v1.2.3 \
  bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) upgrade
```

默认卸载会删除服务和程序，但保留配置、配置备份和专用服务账号：

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) uninstall
```

如需同时删除配置、备份、OpenRC 日志和专用服务账号，使用 `--purge`；脚本会要求输入 `PURGE` 二次确认：

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) uninstall --purge
```

### 从源码构建并安装

```bash
go build -o ./media-exporter ./cmd/media-exporter
sudo MEDIA_EXPORTER_BINARY="$PWD/media-exporter" \
  MEDIA_EXPORTER_SOURCE_DIR="$PWD" \
  bash scripts/install.sh
```

### 手动运行

```bash
go build -o media-exporter ./cmd/media-exporter
cp config.example.json config.json
./media-exporter --config ./config.json --check-config
./media-exporter --config ./config.json
```

## 可选：当场复测、重试与公网 IP 监视

`config.json` 中有三个可选配置项，默认都是 `false`。它们不提高监测频率，只缩短从状态变化到得出准确结果的时间：

| 字段 | 设为 `true` 后的行为 |
| --- | --- |
| `recheck_failures` | 某项服务变为 `restricted`、`blocked` 或 `banned` 时立即再测一次。第二次测得解锁，则丢弃第一次的结果；持续不可用的服务不会每轮都复测。v0.3.0 起提供 |
| `retry_inconclusive` | 某项服务的结果为 `timeout`、`network_error`、`parse_error` 或 `unexpected` 时，5 秒后再测一次，仍无结论则再过 15 秒测第二次。以第一个有结论的结果为准；都没有结论则保留最初的结果。重试最多使一轮延长 1 分钟；连续三轮没有结论的服务不再重试，直到它测出结论为止。每个重试过的服务都会在日志中记下原因。v0.4.0 起提供 |
| `watch_public_ip` | 约每分钟通过 `https://www.cloudflare.com/cdn-cgi/trace` 查询一次公网 IPv4。地址变化后立即开始完整的一轮监测，并从这一轮起重新计算周期。出口地址经常轮换的服务器不要开启。v0.3.0 起提供 |

相关指标（v0.3.0 起提供）：

| 指标 | 类型 | 含义 |
| --- | --- | --- |
| `media_exporter_probe_failure_streak` | gauge | 每项服务、每种 IP 协议连续多少次为 `restricted`、`blocked` 或 `banned`；始终输出 |
| `media_exporter_public_ip_since_timestamp_seconds` | gauge | 从什么时候起看到的是当前公网 IPv4；仅在开启 `watch_public_ip` 时输出 |
| `media_exporter_public_ip_changes_total` | counter | 程序启动以来公网 IPv4 变化的次数；仅在开启 `watch_public_ip` 时输出 |

指标和日志中都不会出现 IP 地址本身。

> 程序会拒绝无法识别的配置字段，因此早于某个配置项的版本读到它会无法启动。请先升级程序，再修改 `config.json`；退回旧版本时顺序相反，先删除旧版本不支持的配置项，再更换程序。

## HTTP 接口

- `/metrics`：Prometheus 文本指标。
- `/-/healthy`：进程健康检查。
- `/-/ready`：首轮监测完成后返回成功。

## Prometheus 快速接入

在 `prometheus.yml` 中把 Media Exporter 添加为普通抓取目标：

```yaml
scrape_configs:
  - job_name: media-exporter
    scrape_interval: 1m
    scrape_timeout: 10s
    static_configs:
      - targets: ["127.0.0.1:9111"]
```

Prometheus 每次抓取只读取上一轮完成的监测快照，不会触发新的服务商请求。重新加载 Prometheus 后查询 `up{job="media-exporter"}`，结果为 `1` 即表示采集正常。

远程采集、多服务器目标、Docker 网络、防火墙与白名单、指标说明、查询示例和告警规则请参阅[Prometheus 接入指南](docs/prometheus.zh-CN.md)。

## Grafana 仪表盘

仓库在 [`dashboard/grafana/`](dashboard/grafana/) 中提供两种仪表盘布局，每种布局都有独立的简体中文和英文 JSON：

- 节点集群运维仪表盘：多节点状态、趋势、横向比较、按分组拆分的服务矩阵、故障、出口信息和采集诊断。
- 解锁状态大屏：面向单个节点的展示视图，仅显示当前节点和所选 IP 族实际产生结果的服务分组。

仪表盘要求 Media Exporter v0.2.0 或以上版本，并需要 Grafana Prometheus 数据源。target label、导入步骤、变量、指标口径、IPv6 行为、升级说明和排障方法请参阅 [Grafana 仪表盘指南](docs/grafana.zh-CN.md)。

## 安全边界

- 始终允许本机访问；远程地址必须显式加入白名单。
- 白名单依据 TCP 直接连接地址判断，不信任 `X-Forwarded-For`。
- 探针使用服务器直接出口，不读取代理环境变量。
- 单次响应体最多读取 4 MiB，所有外部请求均有超时。
- 指标不会暴露上游响应正文或详细错误文本。
- systemd 服务不具备额外 Linux capabilities，系统目录默认只读。

安全问题提交方式见 [SECURITY.md](SECURITY.md)。

## 文档

- [Prometheus 接入指南](docs/prometheus.zh-CN.md)
- [Prometheus integration](docs/prometheus.md)
- [Grafana 仪表盘指南](docs/grafana.zh-CN.md)
- [Grafana dashboards](docs/grafana.md)
- [中文服务端配置与运维说明](docs/server.zh-CN.md)
- [Server configuration and operations](docs/server.md)

## 开发验证

```bash
go test ./...
go test -race ./...
go vet ./...
bash -n scripts/install.sh
bash scripts/install_test.sh
shellcheck scripts/install.sh scripts/install_test.sh
```

提交新的服务探针前，请先阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 致谢

项目参考了 [RegionRestrictionCheck](https://github.com/1-stream/RegionRestrictionCheck)、[IP.Check.Place](https://ip.check.place) 和 [SpiritYSDX/ecs](https://gitlab.com/spiritysdx/za) 等公开工具可观察到的检测行为。Media Exporter 为独立实现，不将这些项目作为运行依赖。

## License

[MIT](LICENSE)

## 免责声明

Media Exporter 与任何被监测服务商均无关联。请合理使用，并遵守服务条款及适用法律。
