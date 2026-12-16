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
        T004|T005|T006) just _accept-native ;;
        T009) just _accept-host ;;
        T010) just _accept-migration ;;
        T011) just _accept-integrated ;;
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
_accept-host:
    ./gradlew :app:testFossDebugUnitTest --tests dev.omalauncher.LinuxWakeTest
    ./gradlew :app:assembleFossDebug :app:compileFossDebugAndroidTestSources

[private]
_accept-migration:
    #!/usr/bin/env bash
    set -euo pipefail
    tmp=$(mktemp -d /dev/shm/oma-migration-binary.XXXXXX)
    trap 'trash "$tmp"' EXIT
    scripts/build-systemd-compat.sh "$(go env GOARCH)" "$tmp/oma-initd"
    if [[ -n ${OMA_NATIVE_RUNNER:-} ]]; then
        "$OMA_NATIVE_RUNNER" acceptance/migration.sh "$tmp/oma-initd"
    else
        guest/systemd-compat/acceptance/migration.sh "$tmp/oma-initd"
    fi

[private]
_accept-integrated:
    scripts/test-persistent-linux.sh
