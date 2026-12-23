#!/usr/bin/env bash
set -euo pipefail

suite=$(mktemp -d)
echo "Isolated fcron evidence in $suite"
"$(dirname "$0")/build-guest-fcron.sh" --test "$suite/guest"
cd "$suite"
daemon=$suite/guest/install/sbin/fcron
table=$suite/guest/install/bin/fcrontab
pid=
trap 'if [[ -n $pid ]]; then kill -TERM "$pid" || true; fi' EXIT

"$daemon" -V 2>&1 | grep -x OMALAUNCHER_WAKE_V1

start_scheduler() {
    coproc FCRON { exec env OMALAUNCHER_WAKE_V1=1 "$daemon" -f -y 2>>native.log; }
    pid=$FCRON_PID
}

read_record() {
    IFS= read -r -t "${1:-10}" -u "${FCRON[0]}" line
    echo "$line" | tee -a events.log
    [[ $line =~ ^OMALAUNCHER_WAKE_V1\ ([0-9]+)\ ([0-9]+)\ ([0-9]+)$ ]]
    observed=${BASH_REMATCH[1]}
    next=${BASH_REMATCH[2]}
    pending=${BASH_REMATCH[3]}
}

reconcile() {
    printf '\n' >&"${FCRON[1]}"
    while IFS= read -r -t 10 -u "${FCRON[0]}" line; do
        if [[ -z $line ]]; then
            read_record
            return
        fi
    done
    exit 1
}

drain_jobs() {
    while (( pending > 0 )); do read_record; done
    (( next == 0 || next > observed ))
}

stop_scheduler() {
    kill -TERM "$pid"
    wait "$pid"
    pid=
    [[ ! -e guest/run/fcron.pid ]]
}

cat >table <<EOF
&runatreboot,serial 0 0 1 1 * echo start-a >> $suite/order; sleep 1; echo end-a >> $suite/order
&runatreboot,serial 0 0 1 1 * echo start-b >> $suite/order; sleep 1; echo end-b >> $suite/order
&runatreboot 0 0 1 1 * kill -TERM \$\$
&runatresume 0 0 1 1 * touch $suite/resumed
EOF
"$table" table
"$table" -l | grep -F 'runatresume'
start_scheduler
read_record
(( pending == 3 ))
drain_jobs
grep -F 'terminated due to signal 15' native.log
awk 'NR%2 {sub(/^start-/, ""); id=$0; next} $0 != "end-" id {exit 1} END {if (NR!=4) exit 1}' order
stop_scheduler
start_scheduler
read_record
(( pending == 0 ))
reconcile
[[ ! -e resumed && $(wc -l <order) == 4 ]]
stop_scheduler
mv guest/run/fcron.reboot previous-boot
start_scheduler
read_record
(( pending == 3 ))
drain_jobs
[[ $(wc -l <order) == 8 && ! -e resumed ]]

cat >table <<EOF
* * * * * id -un >> $suite/ordinary
&bootrun * * * * * echo catchup >> $suite/persistent
EOF
"$table" table
previous=$next
until (( next != previous )); do read_record; done
(( next > observed && next - observed <= 60 ))
stop_scheduler
sleep "$((next - $(date +%s) + 1))"
start_scheduler
read_record
(( pending == 1 ))
drain_jobs
[[ ! -e ordinary && $(wc -l <persistent) == 1 ]]
stop_scheduler
start_scheduler
read_record
(( pending == 0 ))
[[ $(wc -l <persistent) == 1 ]]
due=$next
while (( observed < due )); do read_record 65; done
drain_jobs
[[ $(cat ordinary) == "$(id -un)" && $(wc -l <persistent) == 2 ]]
"$table" -r
until (( next == 0 && pending == 0 )); do read_record; done
for name in root systab; do
    echo "0 12 * * * echo $name" >named
    "$table" -u "$name" named
    "$table" -u "$name" -l | grep -Fx "0 12 * * * echo $name"
    until (( next > observed )); do read_record; done
    "$table" -u "$name" -r
    until (( next == 0 && pending == 0 )); do read_record; done
done
reconcile
(( next == 0 && pending == 0 ))
stop_scheduler
start_scheduler
read_record
(( next == 0 && pending == 0 ))
stop_scheduler
cat native.log
