#!/usr/bin/env bash
set -euo pipefail
grep -qw oma_reference_vm /proc/cmdline
systemd-detect-virt --vm --quiet
[[ $(id -u) == 0 && $(systemctl --version | head -1) == 'systemd 262 (262.2-1-arch)'* ]] || exit 2
mode=${1:?reference or candidate}
root=$(mktemp -d /tmp/oma-clock.XXXXXX)
prefix=oma-clock-$$
start=$(date +%s)
uptime0=$(cut -d. -f1 /proc/uptime)
oldzone=$(readlink /etc/localtime)
names=()
case "$mode" in
  reference) unitdir=/run/systemd/system; state=/var/lib/systemd/timers; ctl(){ /usr/bin/systemctl "$@"; }; ;;
  candidate)
    bin=$(realpath "${2:?candidate executable}")
    mkdir -p "$root/etc/systemd/system" "$root/var/lib/systemd/timers"
    unitdir="$root/etc/systemd/system"
    state="$root/var/lib/systemd/timers"
    ln -s "$bin" "$root/systemctl"
    chown -R nobody "$root"
    runuser -u nobody -- env OMA_ROOT="$root" bash -c 'echo $$ > "$OMA_ROOT/owner"; exec "$1" --mode=finite --boot-id=clock-vm' _ "$bin" </dev/null >"$root/events" 2>"$root/errors" &
    owner=$!
    for i in {1..100}; do [[ -S "$root/run/oma-initd/control" ]] && break; sleep .05; done
    [[ -S "$root/run/oma-initd/control" ]]
    ctl(){ runuser -u nobody -- env OMA_ROOT="$root" "$root/systemctl" "$@"; }; ;;
  *) exit 2 ;;
esac
restore_time(){ date --set="@$((start+$(cut -d. -f1 /proc/uptime)-uptime0))" >/dev/null; }
cleanup(){
    set +e
    ln -sfn "$oldzone" /etc/localtime
    restore_time
    ctl stop "${names[@]}" >/dev/null 2>&1
    if [[ $mode == reference ]]; then
        for n in "${names[@]}"; do rm -f "$unitdir/$n" "$state/stamp-$n"; done
        ctl daemon-reload
    else
        kill -TERM "$(cat "$root/owner")" 2>/dev/null
        wait "$owner"
        if [[ -s "$root/errors" ]]; then cat "$root/errors" >&2; fi
    fi
    rm -rf "$root"
}
trap cleanup EXIT
mkunit(){ local n="$prefix-$1"; names+=("$n"); cat >"$unitdir/$n"; [[ $mode == reference ]] || chown nobody "$unitdir/$n"; }
nextsec(){
    if [[ $mode == reference ]]; then date -d "$(ctl show -P NextElapseUSecRealtime "$1")" +%s
    else local value; value=$(ctl status "$1" | sed -n 's/.*NextElapseUSecRealtime=\([0-9]*\).*/\1/p'); echo "$((value/1000000))"; fi
}
await_marker(){ timeout 30 bash -c 'until test -s "$1"; do sleep .1; done' _ "$1"; }
date --set='+3 days' >/dev/null
mkunit waiting.service <<'EOF'
[Service]
Type=oneshot
ExecStart=/bin/true
EOF
mkunit waiting.timer <<'EOF'
[Timer]
OnCalendar=*:0/15:0
EOF
ctl daemon-reload
ctl start "$prefix-waiting.timer"
date --set='-3 days' >/dev/null
ok=0
for i in {1..50}; do
    delta=$(( $(nextsec "$prefix-waiting.timer") - $(date +%s) ))
    if ((delta>=0 && delta<=1200)); then ok=1; break; fi
    sleep .2
done
test "$ok" = 1
ctl stop "$prefix-waiting.timer"
date --set='19:00:00' >/dev/null
mkunit missed.service <<EOF
[Service]
Type=oneshot
ExecStart=/bin/sh -c 'echo x >> $root/missed'
EOF
mkunit missed.timer <<'EOF'
[Timer]
OnCalendar=*-*-* 20:30:00
Persistent=true
AccuracySec=1ms
EOF
touch -d 'yesterday 20:30:00' "$state/stamp-$prefix-missed.timer"
[[ $mode == reference ]] || chown nobody "$state/stamp-$prefix-missed.timer"
ctl daemon-reload
ctl start "$prefix-missed.timer"
test ! -e "$root/missed"
date --set='tomorrow 09:00:00' >/dev/null
await_marker "$root/missed"
test "$(cat "$root/missed")" = x
ctl stop "$prefix-missed.timer"
restore_time
echo C14-clock-change=pass
ln -sfn /usr/share/zoneinfo/UTC /etc/localtime
for n in implicit explicit; do
    mkunit "$n.service" <<'EOF'
[Service]
Type=oneshot
ExecStart=/bin/true
EOF
    expr='*-*-* 00:00:00'
    [[ $n != explicit ]] || expr+=' UTC'
    mkunit "$n.timer" <<EOF
[Timer]
OnCalendar=$expr
EOF
done
ctl daemon-reload
ctl start "$prefix-implicit.timer" "$prefix-explicit.timer"
before=$(nextsec "$prefix-explicit.timer")
test "$(nextsec "$prefix-implicit.timer")" = "$before"
ln -sfn /usr/share/zoneinfo/Europe/Helsinki /etc/localtime
expected=$(TZ=Europe/Helsinki date -d 'tomorrow 00:00:00' +%s)
if [[ $(TZ=Europe/Helsinki date +%H:%M:%S) == 00:00:00 ]]; then sleep 1; fi
for i in {1..50}; do
    [[ $(nextsec "$prefix-implicit.timer") == "$expected" ]] && break
    sleep .2
done
test "$(nextsec "$prefix-implicit.timer")" = "$expected"
test "$(nextsec "$prefix-explicit.timer")" = "$before"
ctl stop "$prefix-implicit.timer" "$prefix-explicit.timer"
ln -sfn /usr/share/zoneinfo/UTC /etc/localtime
echo C14-timezone-change=pass
for n in p n; do
    persistent=false; [[ $n != p ]] || persistent=true
    mkunit "$n.service" <<EOF
[Service]
Type=oneshot
ExecStart=/bin/sh -c 'date +%%s >> $root/$n'
EOF
    mkunit "$n.timer" <<EOF
[Timer]
OnCalendar=$(date -u -d '+5 seconds' '+%F %T UTC')
OnCalendar=$(date -u -d '+7 seconds' '+%F %T UTC')
OnCalendar=$(date -u -d '+9 seconds' '+%F %T UTC')
AccuracySec=1ms
Persistent=$persistent
WakeSystem=false
EOF
done
ctl daemon-reload
ctl start "$prefix-p.timer" "$prefix-n.timer"
rtcwake -m mem -s 14 >&2
for n in p n; do await_marker "$root/$n"; test "$(wc -l <"$root/$n")" = 1; done
echo C15-active-suspend=pass
