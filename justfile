[private]
default:
    @just --list

[doc("Run one guest test file or one exact Go test.")]
test-file file case="":
    #!/usr/bin/env bash
    set -euo pipefail
    file={{quote(file)}}
    case_name={{quote(case)}}
    [[ $file == guest/systemd-compat/*_test.go && -f $file ]]
    if [[ -n $case_name ]]; then
        [[ $case_name =~ ^Test[A-Za-z0-9_]+$ ]]
        grep -q "^func $case_name(t \\*testing.T)" "$file"
        export TEST_TIMEOUT=${TEST_TIMEOUT:-50s}
        timeout --kill-after=5s 60s scripts/test-systemd-compat.sh -run "^${case_name}$"
    else
        export TEST_TIMEOUT=${TEST_TIMEOUT:-50s}
        timeout --kill-after=5s 60s just -f guest/systemd-compat/justfile test-file "${file##*/}"
    fi

[private]
test-commit: _commit-local _commit-acceptance

[private]
_commit-local:
    @ai-review-ci local-check --scope staged

[private]
_commit-acceptance:
    #!/usr/bin/env bash
    set -euo pipefail
    if [[ ${SPECKIT_GIT_STEP:-} != git-commit-execute ]]; then exit 0; fi
    tasks=$(jq -r '.tasks | join(",")' ".specify/workflows/runs/${SPECKIT_GIT_RUN:?}/binding.json")
    case $tasks in
        T004|T005) just _accept-native _accept-reference ;;
        T006) just _accept-native _accept-reference _accept-clock-suspend ;;
        T010) just _accept-migration ;;
        *) printf 'No assigned acceptance for %s\n' "$tasks" >&2; exit 1 ;;
    esac

[private]
test-push:
    @ai-review-ci local-check --scope push

[private]
test-ci:
    ./gradlew :owl:test :app:testFossDebugUnitTest :owl:owlJar
    scripts/sanitize-c.sh
    ./gradlew :app:assembleFossDebug :app:lintFossDebug :app:lintPlayDebug
    scripts/test-systemd-compat.sh

[private]
ambient: test-ci

[private]
_accept-native:
    #!/usr/bin/env bash
    set -euo pipefail
    if [[ -n ${OMA_NATIVE_RUNNER:-} ]]; then
        "$OMA_NATIVE_RUNNER" ../../scripts/test-systemd-compat.sh
    else
        scripts/test-systemd-compat.sh
    fi

[private]
_accept-reference:
    #!/usr/bin/env bash
    set -euo pipefail
    native=${OMA_NATIVE_RUNNER:?Set the candidate's Arch evaluator sandbox runner}
    reference=${OMA_REFERENCE_RUNNER:?Set the isolated systemd 262.2 reference VM runner}
    tmp=$(mktemp -d "${native%/*}/reference-binary.XXXXXX")
    trap 'trash "$tmp"' EXIT
    scripts/build-systemd-compat.sh "$(go env GOARCH)" "$tmp/oma-initd"
    guest/systemd-compat/acceptance/compare.sh "$tmp/oma-initd" "$native" "$reference"

[private]
_accept-clock-suspend:
    #!/usr/bin/env bash
    set -euo pipefail
    runner=${OMA_CLOCK_VM_RUNNER:?Provision the marked clock/suspend VM and set its OMA_CLOCK_VM_RUNNER}
    tmp=$(mktemp -d "${runner%/*}/clock-binary.XXXXXX")
    trap 'trash "$tmp"' EXIT
    scripts/build-systemd-compat.sh "$(go env GOARCH)" "$tmp/oma-initd"
    repo=$(git rev-parse --show-toplevel)
    "$runner" "$repo/guest/systemd-compat/acceptance/clock-suspend.sh" reference
    "$runner" "$repo/guest/systemd-compat/acceptance/clock-suspend.sh" candidate "$tmp/oma-initd"

[private]
_accept-migration:
    #!/usr/bin/env bash
    set -euo pipefail
    if [[ -n ${OMA_NATIVE_RUNNER:-} ]]; then
        tmp=$(mktemp -d "${OMA_NATIVE_RUNNER%/*}/migration-binary.XXXXXX")
    else
        tmp=$(mktemp -d /dev/shm/oma-migration-binary.XXXXXX)
    fi
    trap 'trash "$tmp"' EXIT
    scripts/build-systemd-compat.sh "$(go env GOARCH)" "$tmp/oma-initd"
    if [[ -n ${OMA_NATIVE_RUNNER:-} ]]; then
        "$OMA_NATIVE_RUNNER" acceptance/migration.sh "$tmp/oma-initd"
    else
        guest/systemd-compat/acceptance/migration.sh "$tmp/oma-initd"
    fi
