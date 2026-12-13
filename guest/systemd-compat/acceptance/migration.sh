#!/usr/bin/env bash
set -euo pipefail
binary=$(realpath "${1:?manager binary}")
installer=$(realpath "$(dirname "$0")/../install.sh")
export OMA_ROOT=$(mktemp -d /tmp/oma-migration.XXXXXX)
trap 'rm -rf "$OMA_ROOT"' EXIT
root=$OMA_ROOT
legacy="$root/root/.config/omalauncher/services"
etc="$root/etc/systemd/system"
vendor="$root/usr/lib/systemd/system"
mkdir -p "$legacy/enabled" "$legacy/disabled" "$etc/multi-user.target.wants" "$vendor"
for n in enabled disabled; do printf '#!/bin/sh\nexec sleep infinity\n' >"$legacy/$n/run"; chmod 755 "$legacy/$n/run"; done
touch "$legacy/disabled/down"
printf '[Service]\nExecStart=/bin/true\n' >"$vendor/distribution.service"
ln -s /usr/lib/systemd/system/distribution.service "$etc/multi-user.target.wants/distribution.service"
if "$installer" "$binary"; then echo 'Unexpected implicit distribution activation' >&2; exit 1; fi
[[ ! -e "$root/usr/local/libexec/oma-initd" && ! -e "$etc/omalauncher-enabled.service" ]]
printf '[Service]\nExecStart=/bin/true\nProtectSystem=strict\n' >"$vendor/distribution.service"
printf '[Service]\nExecStart=/bin/true\n[Install]\nWantedBy=multi-user.target\n' >"$etc/local.service"
ln -s /etc/systemd/system/local.service "$etc/multi-user.target.wants/local.service"
before=$(sha256sum "$vendor/distribution.service" "$etc/local.service" "$legacy/enabled/run" "$legacy/disabled/run")
"$installer" "$binary"
test -x "$root/usr/local/libexec/oma-initd"
test "$(readlink "$root/usr/local/bin/systemctl")" = /usr/local/libexec/oma-initd
test "$(readlink "$etc/multi-user.target.wants/omalauncher-enabled.service")" = /etc/systemd/system/omalauncher-enabled.service
test ! -e "$etc/multi-user.target.wants/omalauncher-disabled.service"
test -f "$legacy/disabled/down"
grep -Fx 'ExecStart=/root/.config/omalauncher/services/enabled/run' "$etc/omalauncher-enabled.service"
grep -Fx 'WorkingDirectory=/root/.config/omalauncher/services/disabled' "$etc/omalauncher-disabled.service"
grep -Fx 'StartLimitIntervalSec=0' "$etc/omalauncher-enabled.service"
cp "$etc/omalauncher-enabled.service" "$root/original"
printf '\nEnvironment=USER_CHANGED=yes\n' >>"$etc/omalauncher-enabled.service"
if "$installer" --rollback; then echo 'Rollback deleted modified file' >&2; exit 1; fi
test -x "$root/usr/local/libexec/oma-initd"
cp "$root/original" "$etc/omalauncher-enabled.service"
"$installer" --rollback
test ! -e "$root/usr/local/libexec/oma-initd"
test ! -L "$root/usr/local/bin/systemctl"
test ! -e "$etc/omalauncher-enabled.service"
test ! -e "$etc/omalauncher-disabled.service"
test -L "$etc/multi-user.target.wants/distribution.service"
test -L "$etc/multi-user.target.wants/local.service"
test "$before" = "$(sha256sum "$vendor/distribution.service" "$etc/local.service" "$legacy/enabled/run" "$legacy/disabled/run")"
echo 'MIGRATION FIXTURE PASS'
