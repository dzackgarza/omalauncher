#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
candidate=$(realpath "${1:?candidate executable}")
native_runner=$(realpath "${2:?candidate evaluator-sandbox runner}")
reference_runner=$(realpath "${3:?isolated systemd 262.2 reference runner}")
fixture=$(realpath parity.sh)
[[ "$("$reference_runner" pacman -Q systemd)" == "systemd 262.2-1" ]]
[[ "$("$reference_runner" head -1 /usr/share/zoneinfo/tzdata.zi)" == "# version 2026f" ]]
temp=$(mktemp -d)
trap 'trash "$temp"' EXIT
"$reference_runner" env OMA_PARITY_EXTENDED=1 /bin/bash -s -- reference < "$fixture" > "$temp/reference"
diff -u systemd-262.2.out "$temp/reference"
"$native_runner" env OMA_PARITY_EXTENDED=1 "$fixture" candidate "$candidate" > "$temp/candidate"
diff -u "$temp/reference" "$temp/candidate"
cat "$temp/candidate"
