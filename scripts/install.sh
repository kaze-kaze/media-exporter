#!/usr/bin/env bash
set -Eeuo pipefail
umask 027

SERVICE_NAME="media-exporter"
SERVICE_USER="media-exporter"
SYSTEMD_SERVICE_FILE="/etc/systemd/system/media-exporter.service"
OPENRC_SERVICE_FILE="/etc/init.d/media-exporter"
UI_LANG="en"
REPOSITORY="${MEDIA_EXPORTER_REPOSITORY:-kaze-kaze/media-exporter}"
RELEASE_VERSION="${MEDIA_EXPORTER_VERSION:-latest}"
LOCAL_BINARY="${MEDIA_EXPORTER_BINARY:-}"
SOURCE_DIR="${MEDIA_EXPORTER_SOURCE_DIR:-}"
SELF_COPY="${MEDIA_EXPORTER_SELF_COPY:-}"
TEMP_DIR=""
ACTION="install"
PURGE="false"
HEALTH_BASE_URL=""
REINSTALL_DIR=""

SCRIPT_DIR="$(
    unset CDPATH
    if cd -- "$(dirname -- "${BASH_SOURCE[0]}")" 2>/dev/null; then
        pwd
    fi
)"
if [[ -z "${SOURCE_DIR}" && -n "${LOCAL_BINARY}" && -f "${SCRIPT_DIR}/../packaging/systemd/media-exporter.service.in" ]]; then
    SOURCE_DIR="$(unset CDPATH; cd -- "${SCRIPT_DIR}/.." && pwd)"
fi

cleanup() {
    if [[ -n "${TEMP_DIR}" && -d "${TEMP_DIR}" && "${TEMP_DIR}" != "/" ]]; then
        rm -rf -- "${TEMP_DIR}"
    fi
    if [[ -n "${SELF_COPY}" && -f "${SELF_COPY}" ]]; then
        rm -f -- "${SELF_COPY}"
    fi
}

fail_bilingual() {
    if [[ "${ACTION}" == "install" ]]; then
        printf '安装失败：%s\nInstallation failed: %s\n' "$1" "$2" >&2
    else
        printf '操作失败：%s\nOperation failed: %s\n' "$1" "$2" >&2
    fi
    exit 1
}

usage() {
    cat <<'EOF'
Usage:
  bash install.sh
  bash install.sh upgrade
  bash install.sh uninstall [--purge]

Commands:
  upgrade      Upgrade only to a newer semantic version and preserve config.json.
  uninstall    Remove the service and binary; preserve config.json by default.
  --purge      With uninstall, also delete configuration, backups, the OpenRC log, and the service account.

用法：
  bash install.sh                 安装
  bash install.sh upgrade         仅升级到更高版本并保留配置
  bash install.sh uninstall       卸载程序并保留配置
  bash install.sh uninstall --purge  彻底删除配置、备份、OpenRC 日志和服务账号
EOF
}

parse_action() {
    if (( $# == 0 )); then
        return
    fi
    case "$1" in
        install) ACTION="install" ;;
        upgrade|--upgrade) ACTION="upgrade" ;;
        uninstall|--uninstall) ACTION="uninstall" ;;
        help|-h|--help) usage; exit 0 ;;
        *) fail_bilingual "未知命令：$1" "unknown command: $1" ;;
    esac
    shift

    if [[ "${ACTION}" == "uninstall" && ${1:-} == "--purge" ]]; then
        PURGE="true"
        shift
    fi
    (( $# == 0 )) || fail_bilingual "存在未知参数：$1" "unknown argument: $1"
}

require_root() {
    (( EUID == 0 )) && return
    local installer_copy
    command -v sudo >/dev/null 2>&1 || fail_bilingual "需要 root 权限，且未找到 sudo" "root access is required and sudo was not found"
    installer_copy="$(mktemp /tmp/media-exporter-installer.XXXXXX)" || fail_bilingual "无法创建临时文件" "could not create a temporary file"
    cp -- "${BASH_SOURCE[0]}" "${installer_copy}"
    chmod 0700 "${installer_copy}"
    exec sudo env \
        MEDIA_EXPORTER_REPOSITORY="${REPOSITORY}" \
        MEDIA_EXPORTER_VERSION="${RELEASE_VERSION}" \
        MEDIA_EXPORTER_BINARY="${LOCAL_BINARY}" \
        MEDIA_EXPORTER_SOURCE_DIR="${SOURCE_DIR}" \
        MEDIA_EXPORTER_SELF_COPY="${installer_copy}" \
        bash "${installer_copy}" "$@"
}

say() {
    if [[ "${UI_LANG}" == "zh" ]]; then
        printf '%s\n' "$2"
    else
        printf '%s\n' "$1"
    fi
}

die() {
    if [[ "${ACTION}" == "install" ]]; then
        say "Installation failed: $1" "安装失败：$2" >&2
    else
        say "Operation failed: $1" "操作失败：$2" >&2
    fi
    exit 1
}

warn() {
    say "Warning: $1" "警告：$2" >&2
}

ask() {
    local prompt_en="$1"
    local prompt_zh="$2"
    if [[ "${UI_LANG}" == "zh" ]]; then
        read -r -p "${prompt_zh}" ANSWER || die "input was interrupted" "输入已中断"
    else
        read -r -p "${prompt_en}" ANSWER || die "input was interrupted" "输入已中断"
    fi
}

trim() {
    local value="$1"
    value="${value#"${value%%[![:space:]]*}"}"
    value="${value%"${value##*[![:space:]]}"}"
    printf '%s' "${value}"
}

download_file() {
    local url="$1"
    local destination="$2"
    if command -v curl >/dev/null 2>&1; then
        curl --fail --location --silent --show-error --connect-timeout 10 --max-time 180 \
            --proto '=https' --tlsv1.2 --output "${destination}" "${url}"
    elif command -v wget >/dev/null 2>&1; then
        wget -q -T 180 -O "${destination}" "${url}"
    else
        return 1
    fi
}

fetch_text_v4() {
    local url="$1"
    if command -v curl >/dev/null 2>&1; then
        curl -4 --fail --location --silent --show-error --connect-timeout 5 --max-time 12 \
            --proto '=https' --tlsv1.2 "${url}"
    elif command -v wget >/dev/null 2>&1; then
        wget -q -T 12 -O - "${url}"
    else
        return 1
    fi
}

sha256_file() {
    local path="$1"
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "${path}" | awk '{print $1}'
    elif command -v openssl >/dev/null 2>&1; then
        openssl dgst -sha256 "${path}" | awk '{print $NF}'
    else
        return 1
    fi
}

detect_architecture() {
    local machine
    machine="$(uname -m)"
    case "${machine}" in
        x86_64|amd64) ASSET_ARCH="amd64" ;;
        aarch64|arm64) ASSET_ARCH="arm64" ;;
        armv7l|armv7*) ASSET_ARCH="armv7" ;;
        armv6l|armv6*) ASSET_ARCH="armv6" ;;
        i386|i486|i586|i686) ASSET_ARCH="386" ;;
        *) fail_bilingual "不支持的处理器架构：${machine}" "unsupported CPU architecture: ${machine}" ;;
    esac
}

detect_country() {
    local trace country
    trace="$(fetch_text_v4 "https://www.cloudflare.com/cdn-cgi/trace" 2>/dev/null || true)"
    country="$(printf '%s\n' "${trace}" | awk -F= '$1 == "loc" {print toupper($2); exit}')"
    if [[ ! "${country}" =~ ^[A-Z]{2}$ ]]; then
        country="$(fetch_text_v4 "https://ipinfo.io/country" 2>/dev/null | tr -d '[:space:]' | tr '[:lower:]' '[:upper:]' || true)"
    fi
    if [[ "${country}" =~ ^[A-Z]{2}$ ]]; then
        DETECTED_COUNTRY="${country}"
    else
        DETECTED_COUNTRY=""
    fi
}

country_group() {
    case "$1" in
        US|CA|MX) printf 'north-america' ;;
        JP) printf 'japan' ;;
        KR) printf 'korea' ;;
        HK|MO) printf 'hong-kong' ;;
        TW) printf 'taiwan' ;;
        SG|MY|TH|ID|VN|PH|IN|BN|KH|LA|MM) printf 'southeast-asia' ;;
        AU|NZ) printf 'oceania' ;;
        GB|IE|FR|DE|NL|BE|LU|CH|AT|ES|PT|IT|DK|NO|SE|FI|IS|PL|CZ|SK|HU|RO|BG|GR|HR|SI|EE|LV|LT) printf 'europe' ;;
        *) printf 'global' ;;
    esac
}

group_label() {
    local group="$1"
    if [[ "${UI_LANG}" == "zh" ]]; then
        case "${group}" in
            global) printf '全球' ;;
            north-america) printf '北美' ;;
            europe) printf '欧洲' ;;
            japan) printf '日本' ;;
            korea) printf '韩国' ;;
            hong-kong) printf '香港' ;;
            taiwan) printf '台湾' ;;
            southeast-asia) printf '东南亚' ;;
            oceania) printf '大洋洲' ;;
            ai) printf 'AI' ;;
            all) printf '全部' ;;
        esac
    else
        case "${group}" in
            global) printf 'Global' ;;
            north-america) printf 'North America' ;;
            europe) printf 'Europe' ;;
            japan) printf 'Japan' ;;
            korea) printf 'Korea' ;;
            hong-kong) printf 'Hong Kong' ;;
            taiwan) printf 'Taiwan' ;;
            southeast-asia) printf 'Southeast Asia' ;;
            oceania) printf 'Oceania' ;;
            ai) printf 'AI' ;;
            all) printf 'All' ;;
        esac
    fi
}

detect_service_manager() {
    if command -v systemctl >/dev/null 2>&1 && [[ -d /run/systemd/system ]]; then
        SERVICE_MANAGER="systemd"
    elif command -v rc-service >/dev/null 2>&1 && { [[ -x /sbin/openrc-run ]] || [[ -x /usr/sbin/openrc-run ]]; }; then
        SERVICE_MANAGER="openrc"
    else
        fail_bilingual "仅支持 systemd 或 OpenRC，当前系统未检测到可用的服务管理器" "no supported service manager was found; systemd or OpenRC is required"
    fi
}

create_service_account() {
    local account_shell account_uid nologin_shell system_uid_max
    if id "${SERVICE_USER}" >/dev/null 2>&1; then
        account_uid="$(id -u "${SERVICE_USER}")"
        account_shell="$(awk -F: -v name="${SERVICE_USER}" '$1 == name {print $7; exit}' /etc/passwd)"
        system_uid_max="$(awk '$1 == "SYS_UID_MAX" {print $2; exit}' /etc/login.defs 2>/dev/null || true)"
        [[ "${system_uid_max}" =~ ^[0-9]+$ ]] || system_uid_max=999
        if (( account_uid == 0 || account_uid > system_uid_max )); then
            die "an existing media-exporter account is not a system account" "现有 media-exporter 账号不是系统账号"
        fi
        case "${account_shell}" in
            /usr/sbin/nologin|/sbin/nologin|/bin/false) ;;
            *) die "the existing media-exporter account has a login shell" "现有 media-exporter 账号具有登录 Shell" ;;
        esac
        SERVICE_GROUP="$(id -gn "${SERVICE_USER}")"
        return
    fi
    if [[ -x /usr/sbin/nologin ]]; then
        nologin_shell="/usr/sbin/nologin"
    elif [[ -x /sbin/nologin ]]; then
        nologin_shell="/sbin/nologin"
    else
        nologin_shell="/bin/false"
    fi

    if command -v useradd >/dev/null 2>&1 && command -v groupadd >/dev/null 2>&1; then
        if ! awk -F: -v name="${SERVICE_USER}" '$1 == name {found=1} END {exit !found}' /etc/group; then
            groupadd --system "${SERVICE_USER}"
        fi
        useradd --system --gid "${SERVICE_USER}" --home-dir "${INSTALL_DIR}" --shell "${nologin_shell}" --no-create-home "${SERVICE_USER}"
    elif command -v adduser >/dev/null 2>&1 && command -v addgroup >/dev/null 2>&1; then
        if ! awk -F: -v name="${SERVICE_USER}" '$1 == name {found=1} END {exit !found}' /etc/group; then
            addgroup -S "${SERVICE_USER}"
        fi
        adduser -S -D -H -G "${SERVICE_USER}" -h "${INSTALL_DIR}" -s "${nologin_shell}" "${SERVICE_USER}"
    else
        die "could not create the dedicated service account" "无法创建专用服务账号"
    fi
    SERVICE_GROUP="$(id -gn "${SERVICE_USER}")"
}

render_template() {
    local source="$1"
    local destination="$2"
    sed \
        -e "s|@INSTALL_DIR@|${INSTALL_DIR}|g" \
        -e "s|@SERVICE_USER@|${SERVICE_USER}|g" \
        -e "s|@SERVICE_GROUP@|${SERVICE_GROUP}|g" \
        "${source}" > "${destination}"
}

local_health() {
    local path="$1"
    local base_url="${HEALTH_BASE_URL:-http://127.0.0.1:${PORT}}"
    if command -v curl >/dev/null 2>&1; then
        curl --noproxy '*' --fail --silent --max-time 2 "${base_url}${path}" >/dev/null
    else
        no_proxy='*' wget -q -T 2 -O /dev/null "${base_url}${path}"
    fi
}

show_failure_details() {
    if [[ "${SERVICE_MANAGER}" == "systemd" ]]; then
        systemctl --no-pager --full status "${SERVICE_NAME}" || true
        journalctl --no-pager -u "${SERVICE_NAME}" -n 30 || true
    else
        rc-service "${SERVICE_NAME}" status || true
        if [[ -f /var/log/media-exporter.log ]]; then
            tail -n 30 /var/log/media-exporter.log || true
        fi
    fi
}

valid_install_dir() {
    local path="$1"
    [[ "${path}" =~ ^/[A-Za-z0-9._/-]+$ && "${path}" != "/" && "/${path#/}/" != *"/../"* ]]
}

# Resolve spelling variants and existing symlinked parents before checking or
# changing a directory. Missing child directories are kept for first installs.
normalize_install_dir() {
    valid_install_dir "$1" || return 1
    local part path="" parent suffix=""
    local -a parts
    IFS='/' read -r -a parts <<< "$1"
    for part in "${parts[@]}"; do
        [[ -z "${part}" || "${part}" == "." ]] || path+="/${part}"
    done
    [[ -n "${path}" ]] || return 1
    parent="${path}"
    while [[ ! -d "${parent}" ]]; do
        [[ ! -e "${parent}" && ! -L "${parent}" ]] || return 1
        suffix="/${parent##*/}${suffix}"
        parent="${parent%/*}"
        parent="${parent:-/}"
    done
    parent="$(unset CDPATH; cd -- "${parent}" && pwd -P)" || return 1
    path="${parent%/}${suffix}"
    valid_install_dir "${path}" || return 1
    printf '%s' "${path}"
}

# Rejects the address typos that would otherwise only surface as a failed
# service start. --check-config remains the authoritative validation.
valid_listen_host() {
    local value="$1" octet group remainder
    local group_count=0
    local -a octets groups
    if [[ "${value}" == *:* ]]; then
        [[ "${value}" =~ ^[0-9A-Fa-f:]+$ ]] || return 1
        [[ "${value}" != *:::* ]] || return 1
        if [[ "${value}" == *::* ]]; then
            remainder="${value#*::}"
            [[ "${remainder}" != *::* ]] || return 1
        else
            [[ "${value}" != :* && "${value}" != *: ]] || return 1
        fi
        IFS=':' read -r -a groups <<< "${value}"
        for group in "${groups[@]}"; do
            [[ -z "${group}" ]] && continue
            (( ${#group} <= 4 )) || return 1
            (( group_count += 1 ))
        done
        if [[ "${value}" == *::* ]]; then
            (( group_count < 8 )) || return 1
        else
            (( group_count == 8 )) || return 1
        fi
        return 0
    fi
    [[ "${value}" =~ ^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$ ]] || return 1
    IFS='.' read -r -a octets <<< "${value}"
    for octet in "${octets[@]}"; do
        [[ "${octet}" == "0" || "${octet}" != 0* ]] || return 1
        (( 10#${octet} <= 255 )) || return 1
    done
    return 0
}

safe_purge_dir() {
    local path shared resolved
    path="$(normalize_install_dir "$1")" || return 1
    for shared in / /bin /boot /dev /etc /home /lib /lib32 /lib64 /media /mnt /opt /proc /root /run /sbin /srv /sys /tmp \
        /usr /usr/bin /usr/sbin /usr/lib /usr/lib32 /usr/lib64 /usr/share \
        /usr/local /usr/local/bin /usr/local/sbin /usr/local/lib /usr/local/share \
        /var /var/cache /var/lib /var/log /var/opt /var/spool /var/tmp; do
        [[ "${path}" != "${shared}" ]] || return 1
        if [[ -d "${shared}" ]] && resolved="$(unset CDPATH; cd -- "${shared}" 2>/dev/null && pwd -P)"; then
            [[ "${path}" != "${resolved}" ]] || return 1
        fi
    done
    return 0
}

safe_install_dir() {
    local path root
    path="$(normalize_install_dir "$1")" || return 1
    safe_purge_dir "${path}" || return 1
    for root in /home /root /run /tmp /var/tmp; do
        case "${path}" in "${root}"/*) return 1 ;; esac
        if root="$(normalize_install_dir "${root}" 2>/dev/null)"; then
            case "${path}" in "${root}"/*) return 1 ;; esac
        fi
    done
    return 0
}

read_config_string() {
    local key="$1"
    local config_path="${INSTALL_DIR}/config.json"
    [[ -r "${config_path}" ]] || return 0
    sed -n "s/^[[:space:]]*\"${key}\"[[:space:]]*:[[:space:]]*\"\([^\"]*\)\".*/\1/p" "${config_path}" | awk 'NR == 1 {print; exit}'
}

binary_version() {
    local output version
    output="$("$1" --version 2>/dev/null)" || return 1
    [[ "${output}" == "media-exporter "* ]] || return 1
    version="${output#media-exporter }"
    version="${version%% *}"
    [[ -n "${version}" ]] || return 1
    printf '%s' "${version#v}"
}

semver_compare() {
    local LC_ALL=C
    local left="${1#v}" right="${2#v}"
    local left_core right_core left_pre="" right_pre=""
    local left_id right_id
    local -a left_core_parts right_core_parts left_pre_parts right_pre_parts
    local index limit left_number right_number

    left="${left%%+*}"
    right="${right%%+*}"
    [[ "${left}" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || return 2
    [[ "${right}" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || return 2

    left_core="${left%%-*}"
    right_core="${right%%-*}"
    [[ "${left}" != *-* ]] || left_pre="${left#*-}"
    [[ "${right}" != *-* ]] || right_pre="${right#*-}"
    IFS='.' read -r -a left_core_parts <<< "${left_core}"
    IFS='.' read -r -a right_core_parts <<< "${right_core}"

    for index in 0 1 2; do
        [[ "${left_core_parts[index]}" == "0" || "${left_core_parts[index]}" != 0* ]] || return 2
        [[ "${right_core_parts[index]}" == "0" || "${right_core_parts[index]}" != 0* ]] || return 2
        left_number=$((10#${left_core_parts[index]}))
        right_number=$((10#${right_core_parts[index]}))
        if (( left_number < right_number )); then
            printf '%s' '-1'
            return 0
        fi
        if (( left_number > right_number )); then
            printf '%s' '1'
            return 0
        fi
    done

    if [[ -z "${left_pre}" && -z "${right_pre}" ]]; then
        printf '%s' '0'
        return 0
    fi
    if [[ -z "${left_pre}" ]]; then
        printf '%s' '1'
        return 0
    fi
    if [[ -z "${right_pre}" ]]; then
        printf '%s' '-1'
        return 0
    fi

    IFS='.' read -r -a left_pre_parts <<< "${left_pre}"
    IFS='.' read -r -a right_pre_parts <<< "${right_pre}"
    limit=${#left_pre_parts[@]}
    (( ${#right_pre_parts[@]} >= limit )) || limit=${#right_pre_parts[@]}
    for (( index = 0; index < limit; index++ )); do
        left_id="${left_pre_parts[index]:-}"
        right_id="${right_pre_parts[index]:-}"
        [[ -n "${left_id}" && -n "${right_id}" ]] || return 2
        if [[ "${left_id}" =~ ^[0-9]+$ && "${left_id}" != "0" && "${left_id}" == 0* ]]; then
            return 2
        fi
        if [[ "${right_id}" =~ ^[0-9]+$ && "${right_id}" != "0" && "${right_id}" == 0* ]]; then
            return 2
        fi
        [[ "${left_id}" == "${right_id}" ]] && continue
        if [[ "${left_id}" =~ ^[0-9]+$ && "${right_id}" =~ ^[0-9]+$ ]]; then
            left_number=$((10#${left_id}))
            right_number=$((10#${right_id}))
            if (( left_number < right_number )); then
                printf '%s' '-1'
            else
                printf '%s' '1'
            fi
            return 0
        fi
        if [[ "${left_id}" =~ ^[0-9]+$ ]]; then
            printf '%s' '-1'
            return 0
        fi
        if [[ "${right_id}" =~ ^[0-9]+$ ]]; then
            printf '%s' '1'
            return 0
        fi
        if [[ "${left_id}" < "${right_id}" ]]; then
            printf '%s' '-1'
        else
            printf '%s' '1'
        fi
        return 0
    done

    if (( ${#left_pre_parts[@]} < ${#right_pre_parts[@]} )); then
        printf '%s' '-1'
    elif (( ${#left_pre_parts[@]} > ${#right_pre_parts[@]} )); then
        printf '%s' '1'
    else
        printf '%s' '0'
    fi
}

detect_installed_directory() {
    local binary_path installed_language
    if [[ "${SERVICE_MANAGER}" == "systemd" ]]; then
        [[ -f "${SYSTEMD_SERVICE_FILE}" ]] || die "Media Exporter is not installed" "未发现 Media Exporter 的 systemd 服务"
        binary_path="$(awk -F= '$1 == "ExecStart" {value=$2; sub(/[[:space:]].*$/, "", value); print value; exit}' "${SYSTEMD_SERVICE_FILE}")"
    else
        [[ -f "${OPENRC_SERVICE_FILE}" ]] || die "Media Exporter is not installed" "未发现 Media Exporter 的 OpenRC 服务"
        binary_path="$(awk -F'"' '$1 == "command=" {print $2; exit}' "${OPENRC_SERVICE_FILE}")"
    fi
    [[ "${binary_path}" == */media-exporter ]] || die "the service definition has an invalid executable path" "服务定义中的程序路径无效"
    INSTALL_DIR="${binary_path%/media-exporter}"
    INSTALL_DIR="$(normalize_install_dir "${INSTALL_DIR}")" || die "the installation directory is unsafe" "安装目录不安全，已拒绝继续操作"
    safe_purge_dir "${INSTALL_DIR}" || die "the installation directory is unsafe" "安装目录不安全，已拒绝继续操作"

    installed_language="$(read_config_string language)"
    if [[ "${installed_language}" == "zh" ]]; then
        UI_LANG="zh"
    fi
}

prepare_payload() {
    local archive_name release_base expected_hash actual_hash
    TEMP_DIR="$(mktemp -d /tmp/media-exporter.XXXXXX)" || die "could not create a temporary directory" "无法创建临时目录"
    PAYLOAD_DIR=""

    if [[ -n "${LOCAL_BINARY}" ]]; then
        [[ -f "${LOCAL_BINARY}" ]] || die "MEDIA_EXPORTER_BINARY does not point to a file" "MEDIA_EXPORTER_BINARY 指定的文件不存在"
        BINARY_SOURCE="${TEMP_DIR}/media-exporter-local"
        cp -- "${LOCAL_BINARY}" "${BINARY_SOURCE}"
        [[ -n "${SOURCE_DIR}" ]] || die "MEDIA_EXPORTER_SOURCE_DIR is required for a local binary install" "本地二进制安装需要 MEDIA_EXPORTER_SOURCE_DIR"
        PAYLOAD_DIR="${SOURCE_DIR}"
    else
        [[ "${REPOSITORY}" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]] || die "invalid repository name" "仓库名称无效"
        [[ "${RELEASE_VERSION}" == "latest" || "${RELEASE_VERSION}" =~ ^[A-Za-z0-9._-]+$ ]] || die "invalid release version" "发布版本格式无效"
        archive_name="media-exporter_linux_${ASSET_ARCH}.tar.gz"
        if [[ "${RELEASE_VERSION}" == "latest" ]]; then
            release_base="https://github.com/${REPOSITORY}/releases/latest/download"
        else
            release_base="https://github.com/${REPOSITORY}/releases/download/${RELEASE_VERSION}"
        fi
        say "Downloading and verifying the release..." "正在下载并校验发布包……"
        download_file "${release_base}/checksums.txt" "${TEMP_DIR}/checksums.txt" || die "could not download checksums" "无法下载校验文件"
        download_file "${release_base}/${archive_name}" "${TEMP_DIR}/${archive_name}" || die "could not download the release archive" "无法下载发布包"
        expected_hash="$(awk -v file="${archive_name}" '$2 == file {print $1; exit}' "${TEMP_DIR}/checksums.txt")"
        [[ "${expected_hash}" =~ ^[0-9a-fA-F]{64}$ ]] || die "the archive checksum is missing" "发布包校验值缺失"
        actual_hash="$(sha256_file "${TEMP_DIR}/${archive_name}" || true)"
        [[ -n "${actual_hash}" ]] || die "no SHA-256 tool was found" "未找到 SHA-256 校验工具"
        [[ "${actual_hash,,}" == "${expected_hash,,}" ]] || die "SHA-256 verification failed" "SHA-256 校验失败"
        tar -xzf "${TEMP_DIR}/${archive_name}" -C "${TEMP_DIR}"
        PAYLOAD_DIR="${TEMP_DIR}/media-exporter"
        BINARY_SOURCE="${PAYLOAD_DIR}/media-exporter"
    fi

    [[ -f "${BINARY_SOURCE}" ]] || die "the media-exporter binary is missing" "未找到 media-exporter 主程序"
    SYSTEMD_TEMPLATE="${PAYLOAD_DIR}/packaging/systemd/media-exporter.service.in"
    OPENRC_TEMPLATE="${PAYLOAD_DIR}/packaging/openrc/media-exporter.in"
    [[ -f "${SYSTEMD_TEMPLATE}" && -f "${OPENRC_TEMPLATE}" ]] || die "service templates are missing" "服务模板缺失"
    chmod 0755 "${BINARY_SOURCE}"
    "${BINARY_SOURCE}" --version >/dev/null || die "the downloaded binary cannot run on this system" "下载的程序无法在当前系统运行"
}

# Prints a locally reachable base URL for the health endpoints, or nothing.
# Wildcard and loopback binds are reachable over the loopback address, which the
# allowlist always contains. A specific bind address prints nothing: the probe
# would originate from that same address and the allowlist may reject it.
health_base_for_listen() {
    local listen="$1"
    case "${listen}" in
        :*) printf 'http://127.0.0.1:%s' "${listen#:}" ;;
        0.0.0.0:*) printf 'http://127.0.0.1:%s' "${listen#0.0.0.0:}" ;;
        "[::]:"*) printf 'http://[::1]:%s' "${listen#"[::]:"}" ;;
        127.*|localhost:*|"[::1]:"*) printf 'http://%s' "${listen}" ;;
    esac
}

configure_upgrade_health() {
    HEALTH_BASE_URL="$(health_base_for_listen "$(read_config_string listen)")"
}

service_is_active() {
    if [[ "${SERVICE_MANAGER}" == "systemd" ]]; then
        systemctl is-active --quiet "${SERVICE_NAME}"
    else
        rc-service "${SERVICE_NAME}" status >/dev/null 2>&1
    fi
}

confirm_reinstall() {
    detect_installed_directory
    service_is_active && die "Media Exporter is running; use 'upgrade' or 'uninstall'" "Media Exporter 正在运行，请使用 upgrade 或 uninstall"
    safe_install_dir "${INSTALL_DIR}" || die "the installation directory is unsafe" "安装目录不安全，已拒绝继续操作"
    say "The existing service is not running. Reinstall in ${INSTALL_DIR}? The current configuration will be backed up." \
        "现有服务未运行。是否在 ${INSTALL_DIR} 重新安装？当前配置将先备份。"
    ask "Type YES to reconfigure and retry: " "输入 YES 重新配置并重试："
    [[ "${ANSWER}" == "YES" ]] || die "confirmation did not match; nothing was changed" "确认文本不匹配，未修改任何内容"
    REINSTALL_DIR="${INSTALL_DIR}"
}

restart_installed_service() {
    if [[ "${SERVICE_MANAGER}" == "systemd" ]]; then
        systemctl restart "${SERVICE_NAME}"
    else
        rc-service "${SERVICE_NAME}" restart
    fi
}

wait_for_installed_service() {
    if [[ -n "${HEALTH_BASE_URL}" ]]; then
        for _ in {1..30}; do
            if service_is_active && local_health "/-/healthy"; then
                return 0
            fi
            sleep 1
        done
        return 1
    fi

    for _ in {1..5}; do
        sleep 1
        service_is_active || return 1
    done
}

rollback_upgrade() {
    install -m 0755 -o root -g root "${INSTALL_DIR}/media-exporter.previous" "${INSTALL_DIR}/media-exporter.new" || return 1
    mv -f -- "${INSTALL_DIR}/media-exporter.new" "${INSTALL_DIR}/media-exporter" || return 1
    restart_installed_service || return 1
    wait_for_installed_service
}

run_upgrade() {
    local current_version candidate_version comparison
    detect_installed_directory
    [[ -f "${INSTALL_DIR}/media-exporter" ]] || die "the installed binary is missing" "已安装的主程序不存在"
    [[ -f "${INSTALL_DIR}/config.json" ]] || die "the installed configuration is missing" "已安装的配置文件不存在"

    detect_architecture
    prepare_payload
    "${BINARY_SOURCE}" --config "${INSTALL_DIR}/config.json" --check-config >/dev/null || die "the installed configuration is incompatible with the requested release" "现有配置与目标版本不兼容，未执行升级"
    current_version="$(binary_version "${INSTALL_DIR}/media-exporter" || true)"
    candidate_version="$(binary_version "${BINARY_SOURCE}" || true)"
    [[ -n "${current_version}" ]] || die "could not read the installed version" "无法读取当前安装版本"
    [[ -n "${candidate_version}" ]] || die "could not read the requested release version" "无法读取目标版本"

    if comparison="$(semver_compare "${current_version}" "${candidate_version}")"; then
        if [[ "${comparison}" == "0" ]]; then
            say "Media Exporter is already up to date: ${current_version}" "Media Exporter 已是目标版本：${current_version}"
            return
        fi
        if [[ "${comparison}" == "1" ]]; then
            die "refusing to downgrade ${current_version} to ${candidate_version}" "目标版本 ${candidate_version} 低于当前版本 ${current_version}，已拒绝降级"
        fi
    elif [[ -z "${LOCAL_BINARY}" ]]; then
        die "release versions must use semantic versioning" "正式发布版本必须使用语义版本格式"
    else
        warn "local build versions are not comparable; proceeding with the explicit local upgrade" "本地构建版本无法比较；将按显式请求继续升级"
    fi

    say "Upgrading ${current_version} to ${candidate_version}; config.json will be preserved." \
        "正在从 ${current_version} 升级到 ${candidate_version}；config.json 将保持不变。"
    cp -p -- "${INSTALL_DIR}/media-exporter" "${INSTALL_DIR}/media-exporter.previous" || die "could not save the previous binary" "无法保存上一版本程序"
    install -m 0755 -o root -g root "${BINARY_SOURCE}" "${INSTALL_DIR}/media-exporter.new" || die "could not stage the new binary" "无法暂存新版本程序"
    mv -f -- "${INSTALL_DIR}/media-exporter.new" "${INSTALL_DIR}/media-exporter" || die "could not activate the new binary" "无法启用新版本程序"
    configure_upgrade_health

    if ! restart_installed_service || ! wait_for_installed_service; then
        say "The new release failed its runtime check. Rolling back..." "新版本未通过运行检查，正在自动回滚……"
        show_failure_details
        if rollback_upgrade; then
            die "the upgrade failed and the previous version was restored" "升级失败，已恢复上一版本"
        fi
        show_failure_details
        die "the upgrade and automatic rollback both failed; manual recovery is required" "升级与自动回滚均失败，需要手动恢复"
    fi

    say "Upgrade completed successfully: ${candidate_version}" "升级成功：${candidate_version}"
    say "Configuration preserved: ${INSTALL_DIR}/config.json" "配置已原样保留：${INSTALL_DIR}/config.json"
    say "Previous binary: ${INSTALL_DIR}/media-exporter.previous" "上一版本程序：${INSTALL_DIR}/media-exporter.previous"
    if [[ -z "${HEALTH_BASE_URL}" ]]; then
        say "The service remained active for five seconds; the custom listen address was not probed." "服务已连续运行 5 秒；由于使用自定义监听地址，本次未探测 HTTP 健康接口。"
    fi
}

remove_service_account() {
    local service_group
    id "${SERVICE_USER}" >/dev/null 2>&1 || return
    service_group="$(id -gn "${SERVICE_USER}")"
    if command -v userdel >/dev/null 2>&1; then
        userdel "${SERVICE_USER}" || warn "could not remove the service account" "无法删除服务账号"
    elif command -v deluser >/dev/null 2>&1; then
        deluser "${SERVICE_USER}" || warn "could not remove the service account" "无法删除服务账号"
    else
        warn "no supported command was found to remove the service account" "未找到可用于删除服务账号的命令"
        return
    fi

    if [[ "${service_group}" == "${SERVICE_USER}" ]] && awk -F: -v name="${service_group}" '$1 == name && $4 == "" {found=1} END {exit !found}' /etc/group; then
        if command -v groupdel >/dev/null 2>&1; then
            groupdel "${service_group}" || warn "could not remove the service group" "无法删除服务组"
        elif command -v delgroup >/dev/null 2>&1; then
            delgroup "${service_group}" || warn "could not remove the service group" "无法删除服务组"
        fi
    fi
}

run_uninstall() {
    local answer
    detect_installed_directory
    if [[ "${PURGE}" == "true" ]]; then
        safe_purge_dir "${INSTALL_DIR}" || die "refusing to purge an unsafe installation path" "安装路径过于宽泛或不安全，已拒绝彻底删除"
        say "This will permanently delete ${INSTALL_DIR}, including configuration and backups." \
            "这将永久删除 ${INSTALL_DIR}，包括配置和备份。"
        if [[ "${UI_LANG}" == "zh" ]]; then
            read -r -p "输入 PURGE 确认：" answer || die "input was interrupted" "输入已中断"
        else
            read -r -p "Type PURGE to confirm: " answer || die "input was interrupted" "输入已中断"
        fi
        [[ "${answer}" == "PURGE" ]] || die "confirmation did not match; nothing was removed" "确认文本不匹配，未删除任何内容"
    else
        say "This will remove the service and binary but preserve configuration in ${INSTALL_DIR}." \
            "这将删除服务和程序，但保留 ${INSTALL_DIR} 中的配置。"
        if [[ "${UI_LANG}" == "zh" ]]; then
            read -r -p "输入 YES 确认：" answer || die "input was interrupted" "输入已中断"
        else
            read -r -p "Type YES to confirm: " answer || die "input was interrupted" "输入已中断"
        fi
        [[ "${answer}" == "YES" ]] || die "confirmation did not match; nothing was removed" "确认文本不匹配，未删除任何内容"
    fi

    if [[ "${SERVICE_MANAGER}" == "systemd" ]]; then
        systemctl disable --now "${SERVICE_NAME}" >/dev/null 2>&1 || true
        rm -f -- "${SYSTEMD_SERVICE_FILE}"
        systemctl daemon-reload || die "systemd could not reload service definitions" "systemd 无法重新加载服务定义"
        systemctl reset-failed "${SERVICE_NAME}" >/dev/null 2>&1 || true
    else
        rc-service "${SERVICE_NAME}" stop >/dev/null 2>&1 || true
        rc-update del "${SERVICE_NAME}" default >/dev/null 2>&1 || true
        rm -f -- "${OPENRC_SERVICE_FILE}"
    fi

    rm -f -- "${INSTALL_DIR}/media-exporter" "${INSTALL_DIR}/media-exporter.new" "${INSTALL_DIR}/media-exporter.previous"
    if [[ "${PURGE}" == "true" ]]; then
        rm -rf -- "${INSTALL_DIR}"
        [[ "${SERVICE_MANAGER}" != "openrc" ]] || rm -f -- /var/log/media-exporter.log
        remove_service_account
    else
        rmdir "${INSTALL_DIR}" >/dev/null 2>&1 || true
    fi

    say "Media Exporter was uninstalled successfully." "Media Exporter 已卸载。"
    if [[ "${PURGE}" == "true" ]]; then
        say "Configuration and backups were deleted." "配置和备份已删除。"
    else
        say "Configuration and backups were preserved in ${INSTALL_DIR}." "配置和备份已保留在 ${INSTALL_DIR}。"
        say "The dedicated service account was also retained." "专用服务账号也已保留。"
    fi
}

# Sourcing defines helpers only, so regression tests never install a service.
[[ "${BASH_SOURCE[0]}" == "$0" ]] || return 0
trap cleanup EXIT
parse_action "$@"
require_root "$@"

[[ "$(uname -s)" == "Linux" ]] || fail_bilingual "此安装器仅支持 Linux" "this installer supports Linux only"
detect_service_manager

if [[ "${ACTION}" == "uninstall" ]]; then
    run_uninstall
    exit 0
fi

command -v tar >/dev/null 2>&1 || fail_bilingual "未找到 tar" "tar was not found"
if ! command -v curl >/dev/null 2>&1 && ! command -v wget >/dev/null 2>&1; then
    fail_bilingual "需要 curl 或 wget" "curl or wget is required"
fi

if [[ "${ACTION}" == "upgrade" ]]; then
    run_upgrade
    exit 0
fi

if { [[ "${SERVICE_MANAGER}" == "systemd" ]] && [[ -f "${SYSTEMD_SERVICE_FILE}" ]]; } ||
    { [[ "${SERVICE_MANAGER}" == "openrc" ]] && [[ -f "${OPENRC_SERVICE_FILE}" ]]; }; then
    confirm_reinstall
fi

detect_architecture
detect_country
DETECTED_GROUP="$(country_group "${DETECTED_COUNTRY}")"
OS_NAME="Linux"
if [[ -r /etc/os-release ]]; then
    # shellcheck disable=SC1091
    OS_NAME="$(. /etc/os-release; printf '%s' "${PRETTY_NAME:-Linux}")"
fi

while true; do
    read -r -p "Select language / 选择语言 [1 English, 2 中文] (default 1): " language_answer || fail_bilingual "输入已中断" "input was interrupted"
    language_answer="${language_answer:-1}"
    case "${language_answer}" in
        1) UI_LANG="en"; break ;;
        2) UI_LANG="zh"; break ;;
        *) printf 'Invalid choice / 无效选项\n' ;;
    esac
done

say "Detected: ${OS_NAME}, architecture ${ASSET_ARCH}, country ${DETECTED_COUNTRY:-unknown}." \
    "检测结果：${OS_NAME}，架构 ${ASSET_ARCH}，地区 ${DETECTED_COUNTRY:-未知}。"

while true; do
    detected_label="$(group_label "${DETECTED_GROUP}")"
    say "Select monitoring scope:" "请选择监测地区："
    say "  1) Auto — detected ${DETECTED_COUNTRY:-unknown} / ${detected_label} (recommended)" "  1) 自动 — 检测到 ${DETECTED_COUNTRY:-未知} / ${detected_label}（推荐）"
    say "  2) Global" "  2) 全球"
    say "  3) North America" "  3) 北美"
    say "  4) Europe" "  4) 欧洲"
    say "  5) Japan" "  5) 日本"
    say "  6) Korea" "  6) 韩国"
    say "  7) Hong Kong" "  7) 香港"
    say "  8) Taiwan" "  8) 台湾"
    say "  9) Southeast Asia" "  9) 东南亚"
    say " 10) Oceania" " 10) 大洋洲"
    say " 11) AI services — includes Global and detected region" " 11) AI 服务 — 同时包含 Global 和检测到的地区"
    say " 12) Everything" " 12) 全部监测"
    ask "Choice (default 1): " "选项（默认 1）："
    ANSWER="${ANSWER:-1}"
    case "${ANSWER}" in
        1) SELECTION="auto"; break ;;
        2) SELECTION="global"; break ;;
        3) SELECTION="north-america"; break ;;
        4) SELECTION="europe"; break ;;
        5) SELECTION="japan"; break ;;
        6) SELECTION="korea"; break ;;
        7) SELECTION="hong-kong"; break ;;
        8) SELECTION="taiwan"; break ;;
        9) SELECTION="southeast-asia"; break ;;
        10) SELECTION="oceania"; break ;;
        11) SELECTION="ai"; break ;;
        12) SELECTION="all"; break ;;
        *) say "Invalid choice." "无效选项。" ;;
    esac
done

while true; do
    ask "Monitoring interval in minutes (default 30): " "监测频率，单位分钟（默认 30）："
    INTERVAL_MINUTES="${ANSWER:-30}"
    if [[ "${INTERVAL_MINUTES}" =~ ^[0-9]+$ ]] && (( INTERVAL_MINUTES >= 1 )); then
        break
    fi
    say "Enter a whole number of at least 1." "请输入不小于 1 的整数。"
done

while true; do
    ask "Listening address (default 0.0.0.0 for every IPv4 interface; enter 127.0.0.1 to bind this host only): " \
        "监听地址（默认 0.0.0.0 表示监听所有 IPv4 网卡；输入 127.0.0.1 表示仅监听本机）："
    LISTEN_HOST="$(trim "${ANSWER}")"
    LISTEN_HOST="${LISTEN_HOST:-0.0.0.0}"
    LISTEN_HOST="${LISTEN_HOST#[}"
    LISTEN_HOST="${LISTEN_HOST%]}"
    if valid_listen_host "${LISTEN_HOST}"; then
        break
    fi
    say "Enter an IPv4 or IPv6 address, for example 0.0.0.0, 127.0.0.1, :: or ::1." \
        "请输入 IPv4 或 IPv6 地址，例如 0.0.0.0、127.0.0.1、:: 或 ::1。"
done

while true; do
    ask "Listening port, 1024-65535 (default 9111): " "运行端口，范围 1024-65535（默认 9111）："
    PORT="${ANSWER:-9111}"
    if [[ "${PORT}" =~ ^[0-9]+$ ]] && (( PORT >= 1024 && PORT <= 65535 )); then
        break
    fi
    say "Enter an available port between 1024 and 65535." "请输入 1024 到 65535 之间的可用端口。"
done

while true; do
    ask "IP allowlist (IPv4, IPv6 or CIDR, comma-separated; default local only; enter 'all' to allow everyone): " \
        "IP 白名单（支持 IPv4、IPv6、CIDR，逗号分隔；默认仅本机；输入 all 允许全部）："
    allowlist_input="$(trim "${ANSWER}")"
    if [[ -z "${allowlist_input}" ]]; then
        case "${LISTEN_HOST}" in
            0.0.0.0|::|127.*|::1) ;;
            *)
                say "The loopback-only default cannot reach this specific listen address. Enter the Prometheus source IP or CIDR." \
                    "默认的仅回环白名单无法访问这个具体监听地址，请输入 Prometheus 的来源 IP 或 CIDR。"
                continue
                ;;
        esac
        ALLOWLIST=("127.0.0.1/32" "::1/128")
        ALLOW_ALL="false"
        break
    fi
    if [[ "${allowlist_input,,}" == "all" ]]; then
        say "WARNING: This exposes monitoring results to every reachable IP." "警告：这会将监测结果暴露给所有能够访问此端口的 IP。"
        ask "Type YES to confirm: " "输入 YES 二次确认："
        if [[ "${ANSWER}" == "YES" ]]; then
            ALLOWLIST=("0.0.0.0/0" "::/0")
            ALLOW_ALL="true"
            break
        fi
        say "Public access was not enabled." "未启用全部放行。"
        continue
    fi

    IFS=',' read -r -a raw_entries <<< "${allowlist_input}"
    ALLOWLIST=()
    invalid_entry=""
    for raw_entry in "${raw_entries[@]}"; do
        entry="$(trim "${raw_entry}")"
        if [[ -z "${entry}" || ! "${entry}" =~ ^[0-9A-Fa-f:.]+(/[0-9]{1,3})?$ ]]; then
            invalid_entry="${entry:-empty}"
            break
        fi
        ALLOWLIST+=("${entry}")
    done
    if [[ -n "${invalid_entry}" || ${#ALLOWLIST[@]} -eq 0 ]]; then
        say "Invalid address or CIDR: ${invalid_entry}" "无效的 IP 或 CIDR：${invalid_entry}"
        continue
    fi
    ALLOW_ALL="false"
    break
done

INSTALL_DIR="${REINSTALL_DIR}"
while [[ -z "${REINSTALL_DIR}" ]]; do
    ask "Installation directory (default /opt/media-exporter): " "服务安装位置（默认 /opt/media-exporter）："
    if INSTALL_DIR="$(normalize_install_dir "${ANSWER:-/opt/media-exporter}")" && safe_install_dir "${INSTALL_DIR}"; then
        break
    fi
    say "Choose a dedicated persistent directory, not a shared system, home or temporary directory; spaces and '..' are not allowed." \
        "请选择独立的持久化目录，不要使用系统公共目录、用户目录或临时目录；路径不能包含空格或 '..'。"
done

prepare_payload

if [[ "${LISTEN_HOST}" == *:* ]]; then
    LISTEN="[${LISTEN_HOST}]:${PORT}"
else
    LISTEN="${LISTEN_HOST}:${PORT}"
fi
HEALTH_BASE_URL="$(health_base_for_listen "${LISTEN}")"

allowlist_json=""
for entry in "${ALLOWLIST[@]}"; do
    [[ -n "${allowlist_json}" ]] && allowlist_json+=", "
    allowlist_json+="\"${entry}\""
done
config_temp="${TEMP_DIR}/config.json"
{
    printf '{\n'
    printf '  "language": "%s",\n' "${UI_LANG}"
    printf '  "listen": "%s",\n' "${LISTEN}"
    printf '  "interval_minutes": %s,\n' "${INTERVAL_MINUTES}"
    printf '  "selection": "%s",\n' "${SELECTION}"
    if [[ -n "${DETECTED_COUNTRY}" ]]; then
        printf '  "detected_country": "%s",\n' "${DETECTED_COUNTRY}"
    fi
    printf '  "allowlist": [%s],\n' "${allowlist_json}"
    printf '  "concurrency": 4,\n'
    printf '  "request_timeout_seconds": 12\n'
    printf '}\n'
} > "${config_temp}"
"${BINARY_SOURCE}" --config "${config_temp}" --check-config >/dev/null || die "generated configuration is invalid" "生成的配置无效"

create_service_account
install -d -m 0750 -o root -g "${SERVICE_GROUP}" "${INSTALL_DIR}"

if [[ "${SERVICE_MANAGER}" == "systemd" ]]; then
    systemctl stop "${SERVICE_NAME}" >/dev/null 2>&1 || true
else
    rc-service "${SERVICE_NAME}" stop >/dev/null 2>&1 || true
fi

if [[ -f "${INSTALL_DIR}/media-exporter" ]]; then
    cp -p -- "${INSTALL_DIR}/media-exporter" "${INSTALL_DIR}/media-exporter.previous"
fi
if [[ -f "${INSTALL_DIR}/config.json" ]]; then
    backup_stamp="$(date -u +%Y%m%dT%H%M%SZ)"
    cp -p -- "${INSTALL_DIR}/config.json" "${INSTALL_DIR}/config.json.backup.${backup_stamp}"
fi

install -m 0755 -o root -g root "${BINARY_SOURCE}" "${INSTALL_DIR}/media-exporter.new"
mv -f -- "${INSTALL_DIR}/media-exporter.new" "${INSTALL_DIR}/media-exporter"
install -m 0640 -o root -g "${SERVICE_GROUP}" "${config_temp}" "${INSTALL_DIR}/config.json"

if [[ "${SERVICE_MANAGER}" == "systemd" ]]; then
    rendered_service="${TEMP_DIR}/media-exporter.service"
    render_template "${SYSTEMD_TEMPLATE}" "${rendered_service}"
    install -m 0644 -o root -g root "${rendered_service}" "/etc/systemd/system/media-exporter.service"
    systemctl daemon-reload || die "systemd could not reload service definitions" "systemd 无法重新加载服务定义"
    systemctl enable "${SERVICE_NAME}" >/dev/null || die "systemd could not enable the service" "systemd 无法设置开机自启"
    if ! systemctl restart "${SERVICE_NAME}"; then
        say "The service could not start. Details follow:" "服务无法启动，具体原因如下："
        show_failure_details
        exit 1
    fi
else
    rendered_service="${TEMP_DIR}/media-exporter.openrc"
    render_template "${OPENRC_TEMPLATE}" "${rendered_service}"
    install -m 0755 -o root -g root "${rendered_service}" "/etc/init.d/media-exporter"
    touch /var/log/media-exporter.log
    chown "${SERVICE_USER}:${SERVICE_GROUP}" /var/log/media-exporter.log
    chmod 0640 /var/log/media-exporter.log
    rc-update add "${SERVICE_NAME}" default >/dev/null || die "OpenRC could not enable the service" "OpenRC 无法设置开机自启"
    if ! rc-service "${SERVICE_NAME}" restart; then
        say "The service could not start. Details follow:" "服务无法启动，具体原因如下："
        show_failure_details
        exit 1
    fi
fi

if ! wait_for_installed_service; then
    say "The service did not pass its health check. Details follow:" "服务未通过健康检查，具体原因如下："
    show_failure_details
    exit 1
fi

ready="false"
if [[ -n "${HEALTH_BASE_URL}" ]] && local_health "/-/ready" 2>/dev/null; then
    ready="true"
fi
allowlist_summary="$(IFS=', '; printf '%s' "${ALLOWLIST[*]}")"
version_summary="$("${INSTALL_DIR}/media-exporter" --version)"

say "Installation completed successfully." "安装成功。"
say "Version: ${version_summary}" "版本：${version_summary}"
say "Service manager: ${SERVICE_MANAGER} (enabled at boot)" "服务管理器：${SERVICE_MANAGER}（已设置开机自启）"
say "Listen address: ${LISTEN}" "监听地址：${LISTEN}"
say "Metrics: ${HEALTH_BASE_URL:-http://${LISTEN}}/metrics" "指标地址：${HEALTH_BASE_URL:-http://${LISTEN}}/metrics"
say "Configuration: ${INSTALL_DIR}/config.json" "配置文件：${INSTALL_DIR}/config.json"
say "Monitoring scope: ${SELECTION}" "监测范围：${SELECTION}"
say "Interval: ${INTERVAL_MINUTES} minutes" "监测频率：${INTERVAL_MINUTES} 分钟"
say "IP allowlist: ${allowlist_summary}" "IP 白名单：${allowlist_summary}"
if [[ "${ready}" == "true" ]]; then
    say "The first monitoring cycle is complete." "首轮监测已完成。"
elif [[ -n "${HEALTH_BASE_URL}" ]]; then
    say "The service is healthy; the first monitoring cycle is still running." "服务运行正常，首轮监测仍在进行中。"
else
    say "The service is running; the custom listen address was not probed from this host." "服务已在运行；由于使用自定义监听地址，本次未在本机探测 HTTP 接口。"
fi
case "${LISTEN_HOST}" in
    127.*|::1) ;;
    *)
        say "Reminder: the port is reachable from the network; access is enforced by the IP allowlist alone. Restrict it in the firewall as well." \
            "提醒：该端口可从网络访问，访问控制仅由 IP 白名单实施，请同时在防火墙上限制来源。"
        ;;
esac
if [[ "${ALLOW_ALL}" == "true" ]]; then
    say "Reminder: the metrics port is open to all IP addresses." "提醒：当前指标端口允许所有 IP 访问。"
fi
