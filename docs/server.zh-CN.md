# 服务端说明

[English](server.md)

## 安装条件

- 使用 systemd 或 OpenRC 的 Linux 服务器。
- root 权限，或具有 sudo 权限的用户。
- `curl` 或 `wget`、`tar`，以及 SHA-256 工具（`sha256sum` 或 OpenSSL）。
- 能通过 HTTPS 访问 GitHub 和需要监测的服务。

## 安装流程

安装器会先检查 Linux、处理器架构、出口地区和服务管理器，再进入中英文交互。确认配置后，它会：

1. 下载与当前架构匹配的发布包并校验 SHA-256。
2. 创建无登录权限的 `media-exporter` 专用账号。
3. 安装程序和配置文件；覆盖现有配置前先创建备份。
4. 写入 systemd 或 OpenRC 服务并设置开机自启。
5. 启动服务并通过回环地址访问健康检查；失败时打印服务状态和最近日志。

请使用独立的安装目录。`/opt`、`/usr/local` 等系统公共目录及其尾部斜杠、符号链接别名，会在修改权限或文件之前被拒绝。

如果首次安装失败且服务未运行，可以再次执行安装器。输入 `YES` 确认后，脚本会沿用原安装目录，允许重新配置服务，并在覆盖旧配置前创建备份。运行中的安装不会被覆盖，请改用 `upgrade` 或 `uninstall`。

当监听地址是通配地址（`0.0.0.0`、`::`）或回环地址时，安装器会通过回环地址检查 `/-/healthy`，白名单始终包含回环地址。当套接字绑定到某个具体的非回环地址时，本机探测的来源地址就是该地址本身，可能被白名单拒绝，因此安装器改为确认服务持续处于运行状态，并在输出中说明。
默认的仅回环白名单无法访问只绑定到非回环地址的套接字，因此这种情况下安装器会要求显式填写白名单。

默认位置：

- 程序：`/opt/media-exporter/media-exporter`
- 配置：`/opt/media-exporter/config.json`
- systemd：`/etc/systemd/system/media-exporter.service`
- OpenRC：`/etc/init.d/media-exporter`

修改防火墙前，先在服务器本机验证安装结果：

```bash
curl -fsS http://127.0.0.1:9111/-/healthy
curl -fsS http://127.0.0.1:9111/-/ready
curl -fsS http://127.0.0.1:9111/metrics | head
```

首轮监测尚未完成时，`/-/ready` 可能短暂返回 HTTP 503。

## 升级与卸载

升级使用同一个 `install.sh`：

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) upgrade
```

升级流程会从现有 systemd 或 OpenRC 服务定义中读取实际安装目录，然后：

1. 下载与当前架构匹配的发布包并校验 SHA-256。
2. 按语义版本比较当前版本与目标版本；只允许升级到更高版本，相同版本跳过，较低版本拒绝。
3. 使用新程序校验现有 `config.json`，不兼容时在替换前终止。
4. 将当前程序保存为 `media-exporter.previous`，再原子替换主程序；配置文件不会被改写。
5. 重启并检查服务；失败时自动恢复上一版本并再次启动。

指定版本时设置完整的 Release 标签，例如：

```bash
MEDIA_EXPORTER_VERSION=v1.2.3 \
  bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) upgrade
```

默认卸载会移除服务定义、开机自启和程序，但保留配置、配置备份与专用服务账号：

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) uninstall
```

彻底卸载会另外删除整个安装目录、OpenRC 日志和专用服务账号，并要求输入 `PURGE` 确认：

```bash
bash <(curl -fsSL https://github.com/kaze-kaze/media-exporter/releases/latest/download/install.sh) uninstall --purge
```

## 配置字段

| 字段 | 说明 |
| --- | --- |
| `language` | `en` 或 `zh` |
| `listen` | HTTP 监听地址，格式为 `host:port`；host 可以为空、主机名或字面 IPv4/IPv6 地址。安装器只接受字面地址，默认写入 `0.0.0.0:9111` |
| `interval_minutes` | 检测周期，最小 1 分钟 |
| `selection` | 自动、地区、AI 组合或全部监测 |
| `detected_country` | 安装时检测到的双字母国家代码，作为自动模式的后备值 |
| `allowlist` | IPv4、IPv6、单 IP 或 CIDR 列表 |
| `concurrency` | 同时运行的探针数量，默认 4 |
| `request_timeout_seconds` | 单个探针超时，默认 12 秒 |
| `recheck_failures` | 可选，默认 `false`，v0.3.0 起提供。服务变为 `restricted`、`blocked` 或 `banned` 时立即再测一次 |
| `watch_public_ip` | 可选，默认 `false`，v0.3.0 起提供。约每分钟查询一次公网 IPv4，变化后立即开始一轮监测 |
| `retry_inconclusive` | 可选，默认 `false`，v0.4.0 起提供。服务的结果为 `timeout`、`network_error`、`parse_error` 或 `unexpected` 时再测，最多两次 |

早于某个可选字段的版本会拒绝该字段并无法启动。请先升级程序再添加；退回旧版本前先删除该字段。

可用的 `selection`：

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

每轮检测会分别判断 IPv4 和 IPv6 出口。`auto` 会运行 Global 项目和各 IP 协议检测到的地区项目；手动选择地区时同样包含 Global 项目；`ai` 会同时运行 Global、服务器地区和 AI 项目。只有 `global` 会单独运行 Global 项目，`all` 则运行完整项目清单。如果实时地区检测不可用，则回退到安装时保存的地区。Prometheus 始终读取上一轮完成的快照，不会触发新的外部检测。

各地区查询来源使用独立的超时预算，首接口缓慢不会耗尽备用请求的时间。如果来源已返回 HTTP 响应，但无法识别国家，该 IP 协议仍参与检测；此时 `ip_available` 为 `1`，而 `ip_info` 缺失。

## Prometheus 接入

Prometheus 与 Media Exporter 位于同一台服务器时，最小抓取配置如下：

```yaml
scrape_configs:
  - job_name: media-exporter
    static_configs:
      - targets: ["127.0.0.1:9111"]
```

Prometheus 位于另一台服务器时，只把它的 IP 或 CIDR 加入 `allowlist`，并在防火墙中仅允许该来源访问 TCP `9111`。安装器不会自动修改防火墙。

`listen` 和 `allowlist` 是两层独立控制：`listen` 决定哪些网卡接受 TCP 连接，`allowlist` 决定哪些来源地址能获得正常响应而不是 HTTP 403。Prometheus 位于本机时，绑定 `127.0.0.1` 可以让套接字完全不暴露到网络。

多目标配置、Docker 网络、验证查询、完整指标表、告警规则和故障排查请参阅[Prometheus 接入指南](prometheus.zh-CN.md)。

## 结果状态

探针评估匿名访问的区域可用性，不验证账号权益或实际播放。网页式检测要求已识别的应用标识；未知页面、缺失字段和失效接口不会被当作已解锁。Channel 4 目前缺少经过验证的成功响应格式：明确拦截仍会正常上报，其余无法识别的 HTTP 200 返回 `unexpected`。

| 状态 | 含义 |
| --- | --- |
| `unlocked` | 服务可用 |
| `restricted` | 仅有限内容可用 |
| `blocked` | 当前地区不可用 |
| `banned` | 上游拒绝此 IP 或触发防护 |
| `rate_limited` | 上游限流 |
| `timeout` | 请求超时 |
| `network_error` | DNS、路由或连接失败 |
| `parse_error` | 上游响应结构发生变化 |
| `unexpected` | 收到尚未识别的响应 |
| `unsupported` | 服务不支持当前 IP 协议版本 |

## 常用维护操作

systemd：

```bash
systemctl status media-exporter
journalctl -u media-exporter -n 50 --no-pager
systemctl restart media-exporter
```

OpenRC：

```bash
rc-service media-exporter status
tail -n 50 /var/log/media-exporter.log
rc-service media-exporter restart
```

修改配置后先校验，再重启服务：

```bash
/opt/media-exporter/media-exporter \
  --config /opt/media-exporter/config.json \
  --check-config
```
