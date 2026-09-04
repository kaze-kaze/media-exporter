#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(unset CDPATH; cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=scripts/install.sh
source "${script_dir}/install.sh"
test_dir="$(mktemp -d /tmp/media-exporter-install-test.XXXXXX)"
trap 'rm -rf -- "${test_dir}"' EXIT

fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
reject() { if ("$@"); then fail "unexpectedly accepted: $*"; fi; }

# Only validation functions are called with system paths; no files there change.
for path in / /opt /opt/ /opt/. /opt//./ /usr/local /usr/local/ /usr/local/bin /var/log; do
    reject safe_purge_dir "${path}"
    reject safe_install_dir "${path}"
done
reject normalize_install_dir /opt/../usr/local
reject normalize_install_dir '/opt/with spaces'
for path in /opt/media-exporter /usr/local/media-exporter; do
    safe_install_dir "${path}" || fail "dedicated directory rejected: ${path}"
done
reject safe_install_dir /tmp/media-exporter

ln -s /opt "${test_dir}/shared"
reject safe_purge_dir "${test_dir}/shared/"
reject safe_install_dir "${test_dir}/shared/."
ln -s /tmp "${test_dir}/temporary"
reject safe_install_dir "${test_dir}/temporary/media-exporter"
ln -s "${test_dir}/missing" "${test_dir}/dangling"
reject normalize_install_dir "${test_dir}/dangling"

mkdir "${test_dir}/dedicated"
normalized="$(normalize_install_dir "${test_dir}/dedicated//./child/grandchild/")"
expected="$(cd "${test_dir}/dedicated" && pwd -P)/child/grandchild"
[[ "${normalized}" == "${expected}" ]] || fail "unexpected normalized directory: ${normalized}"
safe_purge_dir "${test_dir}/dedicated" || fail 'dedicated purge directory rejected'

# Exercise retry decisions without invoking any service manager or installer.
detect_installed_directory() { INSTALL_DIR=/opt/media-exporter; }
say() { :; }
ask() { ANSWER="${test_answer}"; }
service_is_active() { [[ "${test_active}" == true ]]; }
test_answer=YES
test_active=true
reject confirm_reinstall
test_active=false
test_answer=NO
reject confirm_reinstall
test_answer=YES
confirm_reinstall
[[ "${REINSTALL_DIR}" == /opt/media-exporter ]] || fail 'retry changed the installation directory'

for pair in '1.2.3 1.3.0 -1' '1.3.0 1.3.0 0' '1.3.0 1.2.9 1' '2.0.0-rc.2 2.0.0 -1'; do
    read -r left right expected <<< "${pair}"
    [[ "$(semver_compare "${left}" "${right}")" == "${expected}" ]] || fail "version comparison: ${pair}"
done
printf 'Installer validation and retry tests passed.\n'
