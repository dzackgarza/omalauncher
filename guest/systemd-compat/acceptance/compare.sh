#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
container=${1:?isolated systemd reference container}
candidate=$(realpath "${2:?candidate executable}")
[[ $(docker exec "$container" pacman -Q systemd) == "systemd 262.2-1" ]]
[[ $(docker exec "$container" head -1 /usr/share/zoneinfo/tzdata.zi) == "# version 2026f" ]]
temp=$(mktemp -d)
trap 'rm -rf "$temp"' EXIT
docker exec -i "$container" env OMA_PARITY_EXTENDED=1 /bin/bash -s -- reference < parity.sh > "$temp/reference"
diff -u systemd-262.2.out "$temp/reference"
OMA_PARITY_EXTENDED=1 ./parity.sh candidate "$candidate" > "$temp/candidate"
diff -u "$temp/reference" "$temp/candidate"
cat "$temp/candidate"
