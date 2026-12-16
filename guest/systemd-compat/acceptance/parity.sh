#!/usr/bin/env bash
set -euo pipefail
mode=${1:?reference or candidate}
case "$mode" in
  reference)
    [[ $(cat /proc/1/comm) == systemd ]] || { echo 'use the real isolated systemd manager' >&2; exit 2; }
    [[ -f /run/systemd/container || $(grep -c 'oma_reference_vm' /proc/cmdline) == 1 ]] || { echo 'use an isolated systemd container or the marked reference VM' >&2; exit 2; }
    root=$(mktemp -d /tmp/oma-parity.XXXXXX)
    unitdir=/run/systemd/system
    ctl=/usr/bin/systemctl
    ;;
  candidate)
    root=$(mktemp -d /tmp/oma-parity.XXXXXX)
    bin=$(realpath "${2:?candidate binary}")
    export OMA_ROOT="$root"
    unitdir="$root/etc/systemd/system"
    mkdir -p "$unitdir"
    ln -s "$bin" "$root/systemctl"
    ctl="$root/systemctl"
    ;;
  *) exit 2 ;;
esac
prefix="oma-parity-${RANDOM}-$$"
names=()
cleanup() {
    if [[ ${#names[@]} -gt 0 ]]; then "$ctl" stop "${names[@]}" >/dev/null 2>&1 || true; fi
    if [[ $mode == reference ]]; then
        for n in "${names[@]}"; do rm -f "$unitdir/$n" "/etc/systemd/system/multi-user.target.wants/$n" "/etc/systemd/system/timers.target.wants/$n" "/var/lib/systemd/timers/stamp-$n"; done
        "$ctl" daemon-reload >/dev/null 2>&1 || true
    else
        if [[ -n ${manager:-} ]]; then kill -TERM "$manager" 2>/dev/null || true; wait "$manager" || true; fi
    fi
    rm -rf "$root"
}
trap cleanup EXIT
if [[ $mode == candidate ]]; then
    "$bin" --mode=finite --boot-id=parity </dev/null >"$root/events" 2>"$root/errors" &
    manager=$!
    for i in {1..200}; do [[ -S "$root/run/oma-initd/control" ]] && break; sleep .025; done
    [[ -S "$root/run/oma-initd/control" ]]
fi
makeunit() { local n="$prefix-$1"; names+=("$n"); cat >"$unitdir/$n"; }
call() { "$ctl" "$@" >&2; }
rc() { local result=0; "$ctl" "$@" >/dev/null 2>&1 || result=$?; printf '%s' "$result"; }
prop() {
    if [[ $mode == reference ]]; then "$ctl" show "$1" -p "$2" --value
    else local s; s=$("$ctl" status "$1" 2>&1 || true); s=${s%%$'\n'*}; sed -nE "s/.*(^| )$2=([^ ]*).*/\\2/p" <<<"$s"; fi
}
await_prop() { local unit=$1 key=$2 value=$3; for i in {1..400}; do [[ $(prop "$unit" "$key") == "$value" ]] && return 0; sleep .025; done; echo "$unit $key never reached $value" >&2; return 1; }
await_count() { local path=$1 value=$2; for i in {1..400}; do [[ $(cat "$path" 2>/dev/null || true) == "$value" ]] && return 0; sleep .025; done; echo "marker $path != $value" >&2; return 1; }
one="$prefix-one.service"
makeunit one.service <<EOF
[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/bin/sh -c 'printf x >> $root/one'
ExecStop=/bin/sh -c 'printf s >> $root/one'
EOF
call daemon-reload
call start "$one"
call start "$one"
printf 'S04 start=%s state=%s/%s pid=%s\n' "$(cat "$root/one")" "$(prop "$one" ActiveState)" "$(prop "$one" SubState)" "$(prop "$one" MainPID)"
call restart "$one"
call stop "$one"
printf 'S12 stop-restart=%s\n' "$(cat "$root/one")"
retry="$prefix-retry.service"
makeunit retry.service <<EOF
[Unit]
StartLimitBurst=3
StartLimitIntervalSec=30s
[Service]
Type=oneshot
Restart=on-failure
RestartSec=100ms
ExecStart=/bin/sh -c 'printf a >> $root/retry'
ExecStart=/bin/sh -c 'exit 7'
ExecStart=/bin/sh -c 'printf C >> $root/retry'
EOF
call daemon-reload
echo "S05 first-start-rc=$(rc start "$retry")"
await_prop "$retry" Result start-limit-hit
printf 'S11 attempts=%s result=%s restarts=%s status=%s\n' "$(cat "$root/retry")" "$(prop "$retry" Result)" "$(prop "$retry" NRestarts)" "$(prop "$retry" ExecMainStatus)"
makeunit bad.service <<EOF
[Service]
Type=oneshot
ExecStart=/nonexistent/oma-parity
EOF
makeunit simplebad.service <<EOF
[Service]
ExecStart=/nonexistent/oma-parity
EOF
makeunit cwd.service <<EOF
[Service]
Type=oneshot
WorkingDirectory=$root/absent
ExecStart=/bin/true
EOF
call daemon-reload
echo "S02 simple-start-rc=$(rc start "$prefix-simplebad.service")"
await_prop "$prefix-simplebad.service" ExecMainStatus 203
echo "S02 oneshot-start-rc=$(rc start "$prefix-bad.service") result=$(prop "$prefix-bad.service" Result) status=$(prop "$prefix-bad.service" ExecMainStatus)"
echo "S08 missing-cwd-rc=$(rc start "$prefix-cwd.service") status=$(prop "$prefix-cwd.service" ExecMainStatus)"
cat >"$root/record" <<'EOF'
printf '<%s>\n' "$@" > "$OUT"
echo "$A|$B|${OLD-}|${ANDROID_HOST_SECRET-}" >> "$OUT"
pwd >> "$OUT"
EOF
mkdir "$root/some dir"
makeunit argv.service <<EOF
[Service]
Type=oneshot
Environment=OLD=bad
Environment=
Environment="A=one two" B=three
Environment=B=four OUT=$root/argv
WorkingDirectory=$root/some dir
ExecStart=/bin/sh "$root/record" 'a b' "" c\\sd '\\\\' | '>' * \\
 \${A} \$A \$\$ \${NONE} \$NONE
EOF
call daemon-reload
call start "$prefix-argv.service"
printf 'S06/S07/S08 argv='; sed "s|$root|@ROOT@|g" "$root/argv" | tr '\n' ';'; echo
server="$prefix-server.service"
makeunit server.service <<EOF
[Service]
ExecStart=/bin/sh -c 'printf a >> $root/server; exec sleep infinity'
[Install]
WantedBy=multi-user.target
EOF
call daemon-reload
echo "A05 absent=$(rc is-active "$prefix-absent.service")/$(rc is-enabled "$prefix-absent.service") inactive=$(rc is-active "$server") disabled=$(rc is-enabled "$server")"
call enable "$server"
echo "A02 enabled=$(rc is-enabled "$server") inactive=$(rc is-active "$server") marker=$([[ -e $root/server ]] && cat "$root/server" || true)"
call start "$server"
pid=$(prop "$server" MainPID)
call disable "$server"
echo "A03 disabled=$(rc is-enabled "$server") active=$(rc is-active "$server") same-pid=$([[ $(prop "$server" MainPID) == "$pid" ]] && echo yes || echo no)"
call stop "$server"
call enable --now "$server"
call disable --now "$server"
echo "A04 disabled=$(rc is-enabled "$server") inactive=$(rc is-active "$server") markers=$(cat "$root/server")"
for persistent in p n; do
    value=false; [[ $persistent != p ]] || value=true
    makeunit "$persistent.service" <<EOF
[Service]
Type=oneshot
ExecStart=/bin/sh -c 'printf $persistent >> $root/$persistent'
EOF
    makeunit "$persistent.timer" <<EOF
[Timer]
OnCalendar=$(date -u -d '+5 seconds' '+%Y-%m-%d %H:%M:%S UTC')
Persistent=$value
AccuracySec=1ms
EOF
done
call daemon-reload
call start "$prefix-p.timer" "$prefix-n.timer"
call stop "$prefix-p.timer" "$prefix-n.timer"
sleep 6
call start "$prefix-p.timer" "$prefix-n.timer"
await_count "$root/p" p
await_prop "$prefix-p.timer" SubState elapsed
printf 'C07 persisted=%s nonpersistent=%s state=%s/%s\n' "$(cat "$root/p")" "$(cat "$root/n" 2>/dev/null || true)" "$(prop "$prefix-p.timer" ActiveState)" "$(prop "$prefix-p.timer" SubState)"
echo "C09 active-clean=$(rc clean --what=state "$prefix-p.timer")"
call stop "$prefix-p.timer"
call clean --what=state "$prefix-p.timer"
stamp="/var/lib/systemd/timers/stamp-$prefix-p.timer"
[[ $mode == reference ]] || stamp="$root$stamp"
echo "C09 stamp-removed=$([[ ! -e $stamp ]] && echo yes || echo no)"
makeunit long.service <<EOF
[Service]
Type=oneshot
ExecStart=/bin/sh -c 'printf a >> $root/long; while ! test -e $root/release; do sleep .05; done; printf b >> $root/long'
EOF
makeunit long.timer <<EOF
[Timer]
OnCalendar=$(date -u -d '+3 seconds' '+%Y-%m-%d %H:%M:%S UTC')
AccuracySec=1ms
EOF
call daemon-reload
call start "$prefix-long.timer"
await_count "$root/long" a
call stop "$prefix-long.timer"
touch "$root/release"
await_count "$root/long" ab
await_prop "$prefix-long.service" ActiveState inactive
echo "C12 stop-timer-marker=$(cat "$root/long")"

[[ ${OMA_PARITY_EXTENDED:-0} == 1 ]] || exit 0

simple="$prefix-simple.service"
makeunit simple.service <<EOF
[Service]
ExecStart=/bin/sh -c 'printf x >> $root/simple; exec sleep infinity'
EOF
call daemon-reload
call start "$simple"
await_count "$root/simple" x
pid=$(prop "$simple" MainPID)
call start "$simple"
test "$(prop "$simple" MainPID)" = "$pid"
test "$(cat "$root/simple")" = x
call stop "$simple"
! kill -0 "$pid" 2>/dev/null
call restart "$simple"
await_count "$root/simple" xx
call stop "$simple"
echo S01=pass

block="$prefix-block.service"
makeunit block.service <<EOF
[Service]
Type=oneshot
ExecStart=/bin/sh -c 'printf a >> $root/blocked; while ! test -e $root/unblock; do sleep .025; done; printf b >> $root/blocked'
EOF
call daemon-reload
"$ctl" start "$block" >&2 &
startjob=$!
await_count "$root/blocked" a
kill -0 "$startjob"
await_prop "$block" ActiveState activating
touch "$root/unblock"
wait "$startjob"
await_prop "$block" ActiveState inactive
call start "$block"
test "$(cat "$root/blocked")" = abab
echo S03=pass

for policy in no on-failure always; do
    for signal in 0 7 TERM HUP INT PIPE KILL; do
        n="signal-$policy-$signal"
        case "$signal" in
            0) cmd=/bin/true ;;
            7) cmd="/bin/sh -c 'exit 7'" ;;
            PIPE) cmd="/usr/bin/env --default-signal=PIPE /bin/sleep infinity" ;;
            *) cmd='/bin/sleep infinity' ;;
        esac
        makeunit "$n.service" <<EOF
[Unit]
StartLimitIntervalSec=30s
StartLimitBurst=1
[Service]
Restart=$policy
RestartSec=100ms
ExecStart=$cmd
EOF
        if [[ $mode == reference ]]; then
            makeunit "$n.target" <<EOF
[Unit]
Wants=$prefix-$n.service
EOF
            call daemon-reload
            call start "$prefix-$n.target"
        else
            call daemon-reload
            call start "$prefix-$n.service"
        fi
        if [[ $signal != 0 && $signal != 7 ]]; then
            pid=$(prop "$prefix-$n.service" MainPID)
            for i in {1..100}; do [[ $(cat "/proc/$pid/comm" 2>/dev/null || :) == sleep ]] && break; sleep .025; done
            [[ $(cat "/proc/$pid/comm") == sleep ]]
            kill -s "$signal" "$pid"
        fi
        bad=0
        [[ $signal != 7 && $signal != KILL ]] || bad=1
        if [[ $policy == always || $policy == on-failure && $bad == 1 ]]; then
            await_prop "$prefix-$n.service" Result start-limit-hit
        elif [[ $bad == 1 ]]; then
            await_prop "$prefix-$n.service" ActiveState failed
        else
            await_prop "$prefix-$n.service" ActiveState inactive
        fi
        printf 'S09 %s %s %s %s %s %s %s\n' "$policy" "$signal" "$(prop "$prefix-$n.service" ActiveState)" "$(prop "$prefix-$n.service" Result)" "$(prop "$prefix-$n.service" ExecMainCode)" "$(prop "$prefix-$n.service" ExecMainStatus)" "$(prop "$prefix-$n.service" NRestarts)"
    done
done

makeunit ignore-pipe.service <<'EOF'
[Service]
ExecStart=/bin/sleep infinity
EOF
call daemon-reload
call start "$prefix-ignore-pipe.service"
pid=$(prop "$prefix-ignore-pipe.service" MainPID)
for i in {1..100}; do [[ $(cat "/proc/$pid/comm" 2>/dev/null || :) == sleep ]] && break; sleep .025; done
kill -PIPE "$pid"
sleep .2
test "$(prop "$prefix-ignore-pipe.service" MainPID)" = "$pid"
call stop "$prefix-ignore-pipe.service"
echo S09-default-ignored-SIGPIPE=pass

makeunit timeout.service <<'EOF'
[Service]
Type=oneshot
ExecStart=/bin/sleep infinity
TimeoutStartSec=300ms
EOF
makeunit tree.service <<EOF
[Service]
ExecStart=/bin/sh -c 'trap "" TERM; setsid sleep infinity & echo \$! > $root/descendant; wait'
TimeoutStopSec=300ms
EOF
call daemon-reload
echo "S13 start-timeout=$(rc start "$prefix-timeout.service")/$(prop "$prefix-timeout.service" Result)"
call start "$prefix-tree.service"
for i in {1..100}; do test -s "$root/descendant" && break; sleep .025; done
child=$(cat "$root/descendant"); main=$(prop "$prefix-tree.service" MainPID)
echo "S13 stop-tree=$(rc stop "$prefix-tree.service")/$(prop "$prefix-tree.service" Result)"
! kill -0 "$main" 2>/dev/null
! kill -0 "$child" 2>/dev/null

edit="$prefix-edit.service"
makeunit edit.service <<EOF
[Service]
ExecStart=/bin/sh -c 'printf A >> $root/edit; exec sleep infinity'
EOF
call daemon-reload
call start "$edit"
await_count "$root/edit" A
cat >"$unitdir/$edit" <<EOF
[Service]
ExecStart=/bin/sh -c 'printf B >> $root/edit; exec sleep infinity'
EOF
call restart "$edit"
await_count "$root/edit" AA
pid=$(prop "$edit" MainPID)
call daemon-reload
test "$(prop "$edit" MainPID)" = "$pid"
call restart "$edit"
await_count "$root/edit" AAB
call stop "$edit"
echo A07=pass

makeunit wrong.service <<EOF
[Service]
Type=oneshot
ExecStart=/bin/sh -c 'echo wrong >> $root/wrong'
EOF
makeunit selected.service <<EOF
[Service]
Type=oneshot
ExecStart=/bin/sh -c 'printf a >> $root/selected'
EOF
deadline=$(date -u -d '+5 seconds' '+%F %T UTC')
later=$(date -u -d '+7 seconds' '+%F %T UTC')
makeunit wrong.timer <<EOF
[Timer]
OnCalendar=$(date -u -d '+1 second' '+%F %T UTC')
OnCalendar=
OnCalendar=$deadline
OnCalendar=$deadline
OnCalendar=$later
Unit=$prefix-selected.service
AccuracySec=1ms
EOF
call daemon-reload
call start "$prefix-wrong.timer"
await_prop "$prefix-wrong.timer" SubState waiting
await_count "$root/selected" a
await_count "$root/selected" aa
await_prop "$prefix-wrong.timer" SubState elapsed
test ! -e "$root/wrong"
call stop "$prefix-wrong.timer"
printf 'C02/C03/C04 target=%s stopped=%s/%s\n' "$(cat "$root/selected")" "$(prop "$prefix-wrong.timer" ActiveState)" "$(prop "$prefix-wrong.timer" SubState)"

makeunit stamp.service <<EOF
[Service]
Type=oneshot
ExecStart=/bin/sh -c 'printf f >> $root/stamp; exit 7'
EOF
makeunit stamp.timer <<EOF
[Timer]
OnCalendar=$(date -u -d '+3 seconds' '+%F %T UTC')
Persistent=true
AccuracySec=1ms
EOF
call daemon-reload
call start "$prefix-stamp.timer"
await_count "$root/stamp" f
await_prop "$prefix-stamp.service" ActiveState failed
await_prop "$prefix-stamp.timer" SubState elapsed
stamp="/var/lib/systemd/timers/stamp-$prefix-stamp.timer"
[[ $mode == reference ]] || stamp="$root$stamp"
test -f "$stamp"
mtime=$(stat -c %Y "$stamp")
call restart "$prefix-stamp.timer"
sleep .2
test "$(cat "$root/stamp")" = f
test "$(stat -c %Y "$stamp")" = "$mtime"
echo "C08 failed-trigger=$(prop "$prefix-stamp.service" Result) count=$(cat "$root/stamp")"

makeunit change.service <<EOF
[Service]
Type=oneshot
ExecStart=/bin/sh -c 'printf z >> $root/change'
EOF
makeunit change.timer <<EOF
[Timer]
OnCalendar=$(date -u -d '+3 seconds' '+%F %T UTC')
AccuracySec=1ms
EOF
call daemon-reload
call start "$prefix-change.timer"
cat >"$unitdir/$prefix-change.timer" <<EOF
[Timer]
OnCalendar=$(date -u -d '+6 seconds' '+%F %T UTC')
AccuracySec=1ms
EOF
call daemon-reload
sleep 3.5
test ! -e "$root/change"
await_count "$root/change" z
await_prop "$prefix-change.timer" SubState elapsed
echo C13=pass
