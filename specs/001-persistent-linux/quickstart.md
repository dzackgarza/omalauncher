# Validation: real reference, standalone guest, physical Android

Use the exact versioned systemd 262 manuals and real manager as the oracle. Set up isolated Linux VM/container with real running systemd (not the laptop's production manager). Reuse existing test tooling: identical literal fixture unit files, standard systemctl invocations and recorded results against the reference and chosen compatibility manager. Check observable state/exit status/restart/ordering/timer semantics, not textual log formatting. M0 retains its completed executable real-UID PRoot selection evidence; M1–M3 execute the real host-native candidate as an unprivileged user against the pinned running systemd reference and isolated clock/suspend VM. No Android/ARM64 target provisioning is needed for these units. Actual representative ARM64/PRoot execution remains mandatory at T011. The mandatory [conformance annex](contracts/systemd-conformance.md) defines exact case fixtures, upstream assertions and matching observations. Execute those cases, not merely the examples below. The [reference smoke probe](acceptance/reference-smoke.sh) can corroborate the already-observed subset on an explicit disposable user-manager environment; it is not the system-manager release oracle. See [spec.md](spec.md) milestone table and [tasks.md](tasks.md).

## Core fixture

Create isolated harmless simple service (foreground sleep/controlled exit, restart policies), oneshot appending a timestamp, and calendar timer targeting it. Test standard enable (no start), start, repeated start, disable (no stop), disable --now, reload, status/is-active/is-enabled, list-units/list-timers, restart delay/rate limit, exit/timeout and child cleanup. Inspect actual service stdout/stderr and result from the guest shell, including successful, failed and interrupted timer jobs; no logcat requirement. Test unsupported security/directive/unit failure before execution. Use the actual pinned calendar evaluator on the native host and again in the representative ARM64 guest at T011; differential cases include weekday, leap date, DST, zone and subsecond, repeated/reset expression, invalid/no-next result. Verify persistent catch-up once, fresh nonpersistent no replay vs retained loaded nonpersistent catch-up, active elapsed timer coalescence, no overlapping activation, manager recovery, timer removal, clean state. Test actual unit files in versioned fixture directory, not an alternative config format. If a later M5–M7 profile is authorized, extend those fixtures using its exact milestone criteria.

## Local executable development (T004–T010)

Use the current committed entry points, from the repository root:

```sh
# Build the native candidate; the evaluator ABI must match 262.2-1.
: "${OMA_NATIVE_RUNNER:?Set the Arch evaluator sandbox runner}"
tmp=$(mktemp -d "${OMA_NATIVE_RUNNER%/*}/reference-binary.XXXXXX")
scripts/build-systemd-compat.sh "$(go env GOARCH)" "$tmp/oma-initd"
# One focused test while changing service behavior; select the affected case.
"$OMA_NATIVE_RUNNER" ../../scripts/test-systemd-compat.sh -run '^TestS01S02S03$'
# At the native profile boundary, use the required S/A/C cases in the annex.
"$OMA_NATIVE_RUNNER" ../../scripts/test-systemd-compat.sh
# Supply the Arch evaluator-sandbox runner and independently isolated reference-VM runner explicitly.
guest/systemd-compat/acceptance/compare.sh "$tmp/oma-initd" "$OMA_NATIVE_RUNNER" "$OMA_REFERENCE_RUNNER"
# Disposable installation/migration regression, extended by T010:
migration_tmp=$(mktemp -d "${OMA_NATIVE_RUNNER%/*}/migration-binary.XXXXXX")
scripts/build-systemd-compat.sh "$(go env GOARCH)" "$migration_tmp/oma-initd"
"$OMA_NATIVE_RUNNER" acceptance/migration.sh "$migration_tmp/oma-initd"
```

`OMA_NATIVE_RUNNER` executes the candidate with the pinned evaluator and tzdata visible and exposes both the absolute fixture and its own sibling artifact directories unchanged inside the sandbox. Build generated candidates within the applicable runner's shared sibling directory, not an unrelated temporary directory. `OMA_REFERENCE_RUNNER` executes reference commands inside an actual isolated systemd 262.2-1, tzdata 2026f manager and uses an authenticated control route with the current checkout and candidate visible at identical read-only paths. The comparison asserts real reference and candidate outputs rather than replaying the stored reference alone; a missing runner blocks acceptance.

For C14/C15 run `guest/systemd-compat/acceptance/clock-suspend.sh reference` and `clock-suspend.sh candidate /path/to/oma-initd` inside separate isolated Linux VM runs booted with the required oma_reference_vm marker, never on the host's production clock. `clock-suspend.sh` exercises `WakeSystem=false` suspend/resume; it does not supply W01. The actual W01 reference alarm-wake fixture is a T009-owned prerequisite that must land before T011's first use. `OMA_CLOCK_VM_RUNNER` supplies one fresh marked snapshot per invocation with identical read-only artifact paths. The external runner owns VM launch, authenticated execution and teardown; it is not a candidate or reference simulator. The existing scripts and prior reference evidence are starting fixtures, not a substitute for adding missing actual assertions.

T009 runs the affected local JVM tests, including the real manager subprocess/host protocol and adversarial stop-evidence cases, and compiles the app and OS regression fixtures using the existing Gradle build. For example `./gradlew :app:testFossDebugUnitTest --tests 'dev.omalauncher.LinuxWakeTest'` and `./gradlew :app:assembleFossDebug`. Use the existing native SDK/NDK and generated app inputs per AGENTS.md. T009 proves the supported observation model from public APIs and applicable AOSP source; do not claim that a JVM fixture proves Android callback delivery. T010 exercises real ownership transfer/rollback, collision and data preservation in a disposable legacy-layout Linux guest with actual service processes, temporary SSH credentials, a disposable network and representative tunnel/cron fixtures. Neither stage requires an Android target. Extend actual regression fixtures with the code.

## Integrated candidate (T011)

Provision the disposable compatible Android/ARM64 runtime here, not earlier. Follow the existing SDK emulator or Cuttlefish instructions linked in research.md and select the intended disposable serial. Before the full suite, use the actual APK and guest process path to verify the runtime: `adb -s "$serial" shell getprop ro.product.cpu.abilist`, `ANDROID_SERIAL="$serial" scripts/dev.sh install`, then `ANDROID_SERIAL="$serial" scripts/dev.sh exec 'id -un; uname -m; systemd-analyze --version'` after the disposable guest is initialized. These commands are preflight only; also execute the ARM64 manager and client, native unit fixtures, actual PRoot subprocesses and OS callbacks with matching evaluator ABI/tzdata. Do not infer PRoot compatibility from the ABI list. An x86 translation image must pass this actual probe or be replaced by a matching virtual environment. Do not use the production phone to remedy a development-environment failure.

Finish and exercise the reusable `scripts/test-persistent-linux.sh` harness (T011 deliverable, not an existing command). Execute all applicable S/A/C cases on the ARM64 guest and W01–W06 development counterparts with real Android alarm/job, process/reboot/permission transitions, migration/rollback, logs and network fixtures. Verify the native and actual OS results, not just compilation. Execute the existing CI checks on the completed revision:

```sh
./gradlew :owl:test :app:testFossDebugUnitTest :owl:owlJar
scripts/sanitize-c.sh
./gradlew :app:assembleFossDebug :app:assemblePlayDebug :app:lintFossDebug :app:lintPlayDebug
```

The harness contains runnable physical procedures with safe fixture cleanup and independent-recovery preflight; exercise their reproducible portions before deploying. Keep the actual phone, its keys and live device access exclusively for T007.

## Physical fixture and release gate (T007 only)

Use existing project scripts/dev.sh, explicit adb serial and established authenticated SSH alias, actual phone and installed guest. Verify matching signing certificate and retained rootfs before APK update. Preserve old config, keys, native service state and old APK/recovery path. Clean only prior fcron experiment's temporary fixture; see migration contract. Do not destroy the installed guest.

After T011, T007 must run every US1–3 numbered scenario and SC-001–007 in spec.md. Required: actual several-hour screen locked/idle SSH+PTY; validated cellular-only access with Wi-Fi disabled, both Wi-Fi/cellular handoffs and total outage recovery; independent-network remote probes with no attached computer/shared LAN and USB/wireless debugging disabled during reachability measurement; repeat authenticated SSH/PTY after in-place APK update, record probe timestamps, connection/exit events and measured recovery intervals; killed daemon, selected manager, Android process separately; native disable persisted; actual reboot and first unlock with no activity launch; APK update; close/destroy UI; scheduled-only true deep Doze, no continuous server target or indefinite lock; native timer edits/removal, persistent catch-up, active-timer recovery, no duplicate dispatch, permission deny/revoke/regrant for WakeSystem where applicable; explicit Stop vs Active apps Stop while due work pending, then re-enable. Exercise both ordinary death and deliberate stop with missing, filtered, displaced and unclassified exit evidence; do not accept missing evidence as authorization. Run a real finite command across native deadline advance and reload, check uninterrupted completion and subsequent dispatch, then test explicit cancellation and independent OS timeout separately. Measure battery cost (do not invent target). Verify both flavors and permissions, focused native/app tests and repository's full Gradle + C sanitizer CI for the exact integrated candidate; these checks must already pass before T007, and be rerun as affected by any qualification fix. Record actual build/commit, OS, PRoot/manager versions, power/network, time/deadline/activation/completion and outcome evidence. Reproduce the linked #2 outage safely and retrieve FR-014 retained private-installation diagnostics after recovery or via the independent recovery route, including unavailable history; no continuous ADB or assumed cause. Destructive remove/uninstall only on disposable secondary installation; do not unlock, reboot or disconnect a target with no recovery path. The original deployed SSH config is the acceptance fixture, not replaced by a demonstration daemon.

Use the reusable `scripts/test-persistent-linux.sh` harness delivered in T011 with explicit device selection and safe fixture cleanup, plus the independent systemd differential suite in the guest package. A passed mock, emulator or isolated native test is not a physical-device acceptance result. Missing device access leaves only T007 and release unaccepted, not the completed development work.
