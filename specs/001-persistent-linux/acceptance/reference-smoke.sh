#!/usr/bin/env bash
set -euo pipefail
(
set -euo pipefail
dir=$(mktemp -d)
prefix=oma-oracle-$(date +%s)-$$
units=("$prefix-simple.service" "$prefix-one.service" "$prefix-retry.service" "$prefix-calendar.timer" "$prefix-calendar.service")
cleanup() {
  systemctl --user stop "${units[@]}" >/dev/null 2>&1 || :
  systemctl --user reset-failed "${units[@]}" >/dev/null 2>&1 || :
  rm -rf -- "$dir"
}
trap cleanup EXIT
rc() { local expected=$1 actual; shift; set +e; "$@"; actual=$?; set -e; printf 'exit expected=%d actual=%d: %s\n' "$expected" "$actual" "$*"; [[ $actual == "$expected" ]]; }
systemctl --version | head -1
systemctl --user show -p DefaultRestartUSec -p DefaultTimeoutStartUSec -p DefaultTimeoutStopUSec -p DefaultStartLimitIntervalUSec -p DefaultStartLimitBurst
printf '\n--- system-style offline native enablement ---\n'
root=$dir/root
mkdir -p "$root/etc/systemd/system" "$root/usr/lib/systemd/system"
cat > "$root/usr/lib/systemd/system/$prefix.service" <<EOF
[Service]
ExecStart=/bin/sleep infinity
[Install]
WantedBy=multi-user.target
EOF
touch "$root/usr/lib/systemd/system/multi-user.target"
rc 1 systemctl --root="$root" is-enabled "$prefix.service"
systemctl --root="$root" enable "$prefix.service"
rc 0 systemctl --root="$root" is-enabled "$prefix.service"
test -L "$root/etc/systemd/system/multi-user.target.wants/$prefix.service"
readlink "$root/etc/systemd/system/multi-user.target.wants/$prefix.service"
mkdir -p "$root/etc/systemd/system/timers.target.wants"
ln -s "/usr/lib/systemd/system/$prefix.service" "$root/etc/systemd/system/timers.target.wants/$prefix.service"
systemctl --root="$root" disable "$prefix.service"
test ! -L "$root/etc/systemd/system/multi-user.target.wants/$prefix.service"
test ! -L "$root/etc/systemd/system/timers.target.wants/$prefix.service"
rc 1 systemctl --root="$root" is-enabled "$prefix.service"
printf '\n--- actual user manager: oneshot retained state ---\n'
systemd-run --user --unit="$prefix-one" -p Type=oneshot -p RemainAfterExit=yes /bin/sh -c "printf a >> '$dir/one'"
systemctl --user show "$prefix-one.service" -p ActiveState -p SubState -p Result -p ExecMainStatus -p MainPID
rc 0 systemctl --user is-active "$prefix-one.service"
systemctl --user start "$prefix-one.service"
test "$(cat "$dir/one")" = a
systemctl --user restart "$prefix-one.service"
test "$(cat "$dir/one")" = aa
systemctl --user stop "$prefix-one.service"
printf 'Retained oneshot: repeated start=1; restart=2 executions\n'
printf '\n--- actual user manager: failure retry + start limit ---\n'
set +e
systemd-run --user --unit="$prefix-retry" -p Type=oneshot -p Restart=on-failure -p RestartSec=100ms -p StartLimitIntervalSec=30s -p StartLimitBurst=3 -p "ExecStart=/bin/sh -c 'printf a >> $dir/retry'" /bin/sh -c 'exit 1'
initial=$?
set -e
printf 'initial oneshot start rc=%s\n' "$initial"
for i in {1..100}; do
  [[ $(cat "$dir/retry" 2>/dev/null || :) == aaa ]] && [[ $(systemctl --user show "$prefix-retry.service" -P Result) == start-limit-hit ]] && break
  sleep .1
done
test "$(cat "$dir/retry")" = aaa
systemctl --user show "$prefix-retry.service" -p ActiveState -p SubState -p Result -p NRestarts -p ExecMainStatus
test "$(systemctl --user show "$prefix-retry.service" -P Result)" = start-limit-hit
sleep .5
test "$(cat "$dir/retry")" = aaa
)
(
set -euo pipefail
d=$(mktemp -d)
prefix=oma-oracle-timer-$(date +%s)-$$
ud="${XDG_RUNTIME_DIR:?}/systemd/user"
names=("$prefix-p.timer" "$prefix-p.service" "$prefix-n.timer" "$prefix-n.service" "$prefix-over.timer" "$prefix-over.service")
cleanup() {
  systemctl --user stop "${names[@]}" >/dev/null 2>&1 || :
  systemctl --user clean --what=state "$prefix-p.timer" >/dev/null 2>&1 || :
  for n in "${names[@]}"; do
    if [[ -L "$ud/$n" ]] && [[ $(readlink "$ud/$n") == "$d/$n" ]]; then rm "$ud/$n"; fi
  done
  systemctl --user daemon-reload >/dev/null 2>&1 || :
  rm -rf -- "$d"
}
trap cleanup EXIT
for n in "${names[@]}"; do test ! -e "$ud/$n" && test ! -L "$ud/$n"; done
deadline=$(date -u -d '+7 seconds' '+%F %T UTC')
for mode in p n; do
  persistent=false; [[ $mode == p ]] && persistent=true
  cat > "$d/$prefix-$mode.service" <<EOF
[Service]
Type=oneshot
ExecStart=/bin/sh -c "echo $mode >> $d/$mode.log"
EOF
  cat > "$d/$prefix-$mode.timer" <<EOF
[Timer]
OnCalendar=$deadline
AccuracySec=1ms
Persistent=$persistent
EOF
done
cat > "$d/$prefix-over.service" <<EOF
[Service]
Type=oneshot
ExecStart=/bin/sh -c "echo start >> $d/over.log; sleep 4; echo end >> $d/over.log"
EOF
cat > "$d/$prefix-over.timer" <<EOF
[Timer]
OnCalendar=*-*-* *:*:0/1
AccuracySec=1ms
EOF
systemctl --user link --runtime "${names[@]/#/$d/}"
systemctl --user start "$prefix-p.timer" "$prefix-n.timer"
systemctl --user stop "$prefix-p.timer" "$prefix-n.timer"
test ! -e "$d/p.log" && test ! -e "$d/n.log"
sleep 8
systemctl --user start "$prefix-p.timer" "$prefix-n.timer"
for i in {1..60}; do test -e "$d/p.log" && break; sleep .1; done
test "$(cat "$d/p.log")" = p
test ! -e "$d/n.log"
systemctl --user show "$prefix-p.timer" "$prefix-n.timer" -p ActiveState -p SubState -p LastTriggerUSec -p NextElapseUSecRealtime --timestamp=unix
systemctl --user restart "$prefix-p.timer"
sleep .5
test "$(cat "$d/p.log")" = p
printf 'Persistent one-time missed occurrence=1, inactive nonpersistent=0; persistent restart no replay.\n'
if systemctl --user clean --what=state "$prefix-p.timer"; then echo 'active clean unexpectedly succeeded'; exit 1; fi
systemctl --user stop "$prefix-p.timer"
data_home=$(systemctl --user show-environment | sed -n 's/^XDG_DATA_HOME=//p')
manager_home=$(systemctl --user show-environment | sed -n 's/^HOME=//p')
stamp="${data_home:-$manager_home/.local/share}/systemd/timers/stamp-$prefix-p.timer"
test -f "$stamp"
stat -c 'Persistent stamp mtime: %y' "$stamp"
systemctl --user clean --what=state "$prefix-p.timer"
test ! -e "$stamp"
printf 'Verified native persistent stamp removed.\n'
systemctl --user start "$prefix-p.timer"
sleep .5
test "$(cat "$d/p.log")" = p
printf 'Stopped clean removed catch-up state; no replay from deleted stamp.\n'
systemctl --user start "$prefix-over.timer"
for i in {1..60}; do test -s "$d/over.log" && break; sleep .1; done
test "$(cat "$d/over.log")" = start
systemctl --user stop "$prefix-over.timer"
for i in {1..60}; do test "$(cat "$d/over.log")" = $'start\nend' && break; sleep .1; done
test "$(cat "$d/over.log")" = $'start\nend'
printf 'Stopping timer does not terminate running associated service.\n'
printf 'REFERENCE TIMER PROBES PASS\n'
)
(
set -euo pipefail
d=$(mktemp -d); n=oma-oracle-retained-$$
ud="${XDG_RUNTIME_DIR:?}/systemd/user"
cleanup() {
 systemctl --user stop "$n.target" "$n.timer" "$n.service" >/dev/null 2>&1 || :
 for f in "$n.target" "$n.timer" "$n.service"; do if [[ -L "$ud/$f" ]] && [[ $(readlink "$ud/$f") == "$d/$f" ]]; then rm "$ud/$f"; fi; done
 systemctl --user daemon-reload >/dev/null 2>&1 || :
 rm -rf "$d"
}
trap cleanup EXIT
a=$(date -u -d '+4 seconds' '+%F %T UTC')
b=$(date -u -d '+8 seconds' '+%F %T UTC')
printf '[Unit]\nWants=%s.timer\n' "$n" > "$d/$n.target"
printf '[Timer]\nOnCalendar=%s\nOnCalendar=%s\nAccuracySec=1ms\nPersistent=false\n' "$a" "$b" > "$d/$n.timer"
printf '[Service]\nType=oneshot\nExecStart=/bin/sh -c "echo ran >> %s/markers"\n' "$d" > "$d/$n.service"
systemctl --user link --runtime "$d/$n.target" "$d/$n.timer" "$d/$n.service"
systemctl --user start "$n.target"
for i in {1..70}; do test -s "$d/markers" && break; sleep .1; done
test "$(wc -l < "$d/markers")" = 1
systemctl --user stop "$n.timer"
systemctl --user show "$n.timer" -p ActiveState -p LastTriggerUSec --timestamp=unix
sleep 5
systemctl --user start "$n.timer"
sleep 1
systemctl --user show "$n.timer" -p ActiveState -p SubState -p LastTriggerUSec --timestamp=unix
test "$(wc -l < "$d/markers")" = 2
printf 'Retained nonpersistent timer: markers=2\n'
)
