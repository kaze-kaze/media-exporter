# 服务端说明

[English](server.md)

## 安装流程

安装器会先检查 Linux、处理器架构、出口地区和服务管理器，再进入中英文交互。确认配置后，它会：

1. 下载与当前架构匹配的发布包并校验 SHA-256。
2. 创建无登录权限的 `media-exporter` 专用账号。
3. 安装程序和配置文件；如果已经存在服务定义，安装模式会停止并提示改用 `upgrade`。
4. 写入 systemd 或 OpenRC 服务并设置开机自启。
5. 启动服务并访问本机健康检查；失败时打印服务状态和最近日志。

默认位置：

- 程序：`/opt/media-exporter/media-exporter`
- 配置：`/opt/media-exporter/config.json`
- systemd：`/etc/systemd/system/media-exporter.service`
- OpenRC：`/etc/init.d/media-exporter`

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
| `listen` | HTTP 监听地址，默认 `:9111` |
| `interval_minutes` | 检测周期，最小 1 分钟 |
| `selection` | 自动、地区、AI 组合或全部监测 |
| `detected_country` | 安装时检测到的双字母国家代码，作为自动模式的后备值 |
| `allowlist` | IPv4、IPv6、单 IP 或 CIDR 列表 |
| `concurrency` | 同时运行的探针数量，默认 4 |
| `request_timeout_seconds` | 单个探针超时，默认 12 秒 |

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

## 结果状态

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
