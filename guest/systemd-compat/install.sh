#!/usr/bin/env bash
set -euo pipefail
binary=${1:?supply the built oma-initd executable}
[[ $# == 1 && $(id -u) != 0 ]]
root=${OMA_ROOT:-}
if [[ -n $root ]]; then
    [[ $root == /* && $root != / && -d $root ]]
    root=$(realpath "$root")
    [[ $root != / ]]
fi
dest="$root/usr/local/libexec/oma-initd"
ctl="$root/usr/local/bin/systemctl"
units="$root/etc/systemd/system"
legacy=/root/.config/omalauncher/services
manifest="$root/var/lib/oma-initd/installation"
if [[ -e "$root/run/oma-initd/lock" ]]; then
    exec {lockfd}>"$root/run/oma-initd/lock"
    flock -n "$lockfd" || { echo 'Stop the current compatibility manager before installation or rollback' >&2; exit 1; }
fi
if [[ $binary == --rollback ]]; then
    [[ -f $manifest && ! -L $manifest ]]
    while IFS=$'\t' read -r kind value path; do
        case "$path" in
          /usr/local/libexec/oma-initd|/usr/local/bin/systemctl|/etc/systemd/system/omalauncher-*.service|/etc/systemd/system/multi-user.target.wants/omalauncher-*.service) ;;
          *) echo "Invalid installation path: $path" >&2; exit 1 ;;
        esac
        [[ $path != *'/../'* && $path != *'/./'* ]]
        if [[ $kind == link ]]; then
            [[ -L "$root$path" && $(readlink "$root$path") == "$value" ]] || { echo "Changed: $path" >&2; exit 1; }
        else
            [[ $kind == file && -f "$root$path" && ! -L "$root$path" && $(sha256sum "$root$path" | cut -d' ' -f1) == "$value" ]] || { echo "Changed: $path" >&2; exit 1; }
        fi
    done <"$manifest"
    while IFS=$'\t' read -r kind value path; do
        rm -- "$root$path"
    done <"$manifest"
    rm -- "$manifest"
    exit 0
fi
[[ -f "$binary" && -x "$binary" ]]
[[ -f /usr/lib/systemd/libsystemd-shared-262.2-1.so ]] || { echo 'systemd 262.2-1 ABI not installed' >&2; exit 1; }
for path in "$dest" "$ctl" "$manifest"; do
    [[ ! -e "$path" && ! -L "$path" ]] || { echo "occupied: $path" >&2; exit 1; }
done
[[ -d "$units" && -w "$units" ]]
"$binary" --validate-migration
tmp=$(mktemp -d)
created=()
installed=0
cleanup() {
    if [[ $installed != 1 ]]; then
        for ((i=${#created[@]}-1; i>=0; i--)); do rm -f -- "${created[i]}"; done
    fi
    rm -rf "$tmp"
}
trap cleanup EXIT
shopt -s nullglob
for dir in "$root$legacy"/*; do
    [[ -d "$dir" ]] || continue
    name=${dir##*/}
    [[ $name =~ ^[A-Za-z0-9][A-Za-z0-9_.-]*$ && -f "$dir/run" && -x "$dir/run" ]] || { echo "unsupported s6 service: $dir" >&2; exit 1; }
    for extra in finish log notification-fd timeout-kill timeout-finish lock-fd down-signal; do
        [[ ! -e "$dir/$extra" ]] || { echo "manual migration required: $dir/$extra" >&2; exit 1; }
    done
    unit="omalauncher-$name.service"
    for scope in /etc/systemd/system /run/systemd/system /usr/local/lib/systemd/system /usr/lib/systemd/system; do
        [[ ! -e "$root$scope/$unit" && ! -L "$root$scope/$unit" && ! -e "$root$scope/$unit.d" ]] || { echo "occupied: $scope/$unit" >&2; exit 1; }
    done
    link="$units/multi-user.target.wants/$unit"
    [[ ! -e "$link" && ! -L "$link" ]] || { echo "occupied: $link" >&2; exit 1; }
    cat >"$tmp/$unit" <<EOF
[Unit]
Description=$name (existing Omalauncher service)
StartLimitIntervalSec=0
[Service]
Type=simple
ExecStart=$legacy/$name/run
WorkingDirectory=$legacy/$name
Restart=always
RestartSec=1s
[Install]
WantedBy=multi-user.target
EOF
    if [[ ! -e "$dir/down" ]]; then touch "$tmp/$unit.enabled"; fi
done
mkdir -p "$root/usr/local/libexec" "$root/usr/local/bin" "$units/multi-user.target.wants" "$root/var/lib/oma-initd"
for unitfile in "$tmp"/*.service; do
    unit=${unitfile##*/}
    (set -o noclobber; cat "$unitfile" > "$units/$unit")
    created+=("$units/$unit")
    chmod 644 "$units/$unit"
    if [[ -e "$unitfile.enabled" ]]; then
        link="$units/multi-user.target.wants/$unit"
        ln -s "/etc/systemd/system/$unit" "$link"
        created+=("$link")
    fi
done
"$binary" --validate-migration
ln -s /usr/local/libexec/oma-initd "$ctl"
created+=("$ctl")
stage=$(mktemp "$root/usr/local/libexec/.oma-initd.XXXXXX")
created+=("$stage")
install -m 755 "$binary" "$stage"
{
    printf 'file\t%s\t/usr/local/libexec/oma-initd\n' "$(sha256sum "$stage" | cut -d' ' -f1)"
    for path in "${created[@]}"; do
        [[ $path != "$stage" ]] || continue
        if [[ -L "$path" ]]; then
            printf 'link\t%s\t%s\n' "$(readlink "$path")" "${path#"$root"}"
        else
            printf 'file\t%s\t%s\n' "$(sha256sum "$path" | cut -d' ' -f1)" "${path#"$root"}"
        fi
    done
} >"$tmp/manifest"
(set -o noclobber; cat "$tmp/manifest" > "$manifest")
created+=("$manifest")
chmod 600 "$manifest"
mv -T --no-clobber "$stage" "$dest"
[[ ! -e "$stage" ]] || { echo "occupied: $dest" >&2; exit 1; }
created+=("$dest")
installed=1
cat "$manifest"
