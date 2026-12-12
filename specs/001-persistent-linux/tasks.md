# Tasks: Bounded systemd-compatible guest manager

**Source**: [spec](spec.md), [plan](plan.md), [host contract](contracts/background.md), [research](research.md).
The owner respecification replaces the old unchecked fcron T004–T006 obligations with the systemd-compatible implementation below. The historical fcron draft and run 9186e81a are preserved, not a second active implementation track. Stable T001–T003 retain their shipped evidence; they do not count as acceptance of the new manager. T007 remains the original full physical acceptance obligation. New IDs identify additional actual work. All SC-001–007 remain binding. M0–M4 release gate delivers the original feature; later roadmap milestones extend only the specified profile if separately authorized and retain earlier tests.

## Retained baseline (historical, already landed)

### Unit 1: T001, T002, T003
Paths: app/src/main/kotlin/dev/omalauncher/Runtime.kt, app/src/main/kotlin/dev/omalauncher/LinuxService.kt, app/src/main/kotlin/dev/omalauncher/LinuxBootReceiver.kt, app/src/main/kotlin/dev/omalauncher/linux/Proot.kt, app/src/main/kotlin/dev/omalauncher/linux/GuestServices.kt, app/src/main/kotlin/dev/omalauncher/linux/BackgroundPolicy.kt, app/src/main/kotlin/dev/omalauncher/ui/settings/LinuxScreen.kt, app/src/main/AndroidManifest.xml, app/play-permissions.txt, app/src/main/res/values*/strings_linux.xml, app/src/test/kotlin/dev/omalauncher/linux/BackgroundPolicyTest.kt, app/src/test/resources/comment-baseline.txt, docs/ARCHITECTURE.md

- [x] T001 Shared headless lifecycle and real-UID s6 service manager, sticky restore and boot/update reception (15d40e1).
- [x] T002 Android host policy, explicit stop, user-stop classification, wake-lock ownership and localized settings (15d40e1).
- [x] T003 Focused policy tests and actual s6/SSH/PTY/process-recovery/native-disable evidence ([issue evidence](https://github.com/dzackgarza/omalauncher/issues/1#issuecomment-7653826848)); LTE handoff in subsequent comment. No claim of full CI, reboot, long-idle or integrated scheduler acceptance; revalidate all relevant cases in T007.

## M0 — Reuse selection (prerequisite)

### Unit 2: T008
Paths: guest/systemd-compat/**, scripts/test-systemd-compat.sh, scripts/build-systemd-compat.sh, specs/001-persistent-linux/research.md

- [ ] T008 [M0] Pin initd a19238fd and test actual standalone service/client behavior and direct installed systemd-analyze under same real UID/PRoot. Compare working minimal s6-based unit adaptation and feasibility of genuine systemd user manager; use actual systemd 262 reference in isolated Linux VM/container, same fixed harmless unit files and commands. Inspect strict parser, quoting, reaping, lifecycle, IPC authorization, restart, enablement, missing timer engine. Select smallest proven reused manager/evaluator/parser by code-level delta and tests; preserve dependency pin/license and runnable reference fixture, actual target logs and selected decision in research.md. If changes belong upstream or in a separate manager fork, implement there and pin exact revision here within the corresponding task. No third service supervisor, no new DSL. Acceptance: actual executable comparison and pinned selected component; not a planning-only report (FR-002,003,006,015; SC-007).

## M1 — Minimal services

### Unit 3: T004
Paths: guest/systemd-compat/**, scripts/build-systemd-compat.sh, scripts/test-systemd-compat.sh

- [ ] T004 [M1] Implement the M1 service profile from spec.md using chosen manager/supervisor; strict effective-unit validation and standard literal unit syntax; Type=simple/oneshot, ExecStart/Stop, working directory, environment, native quoting, RemainAfterExit, restart/no/on-failure/always, RestartSec, applicable timeouts and start limits. Use existing process/logging backend; no implicit shell, no unsafe ignored restrictions, no host init/power paths, no fake privilege switch. Native CLI start/stop/status fixture (M2 completes administration). Test exact allowed vs rejected directives, successful/failed start and exit, restart timing/rate, repeated start/non-overlap, deliberate stop/timeout and process cleanup against actual reference and target real UID. Acceptance: runnable independent package, real native service tests and reference comparisons (FR-002,006,015; SC-001,007).

## M2 — Native administration

### Unit 4: T005
Paths: guest/systemd-compat/**, scripts/build-systemd-compat.sh, scripts/test-systemd-compat.sh

- [ ] T005 [M2] Implement conventional systemctl start/stop/restart/enable/disable/status/is-active/is-enabled/list-units/list-unit-files/daemon-reload and --now, standard unit load/enablement symlinks for scoped targets, strict resolution/reload and existing native logs. Persist enablement separately from runtime state; disable not mask or stop without --now; restore enabled services under manager recovery without duplicates; reject unsupported explicit dependencies and unsafe files. Test native symlink graph and commands, exit/status, guest-accessible logs and exit results, reload failure/no unexpected restart and manager death/disable/re-enable against actual systemd and target PRoot (FR-002,006–009; SC-001,003,007).

## M3 — Calendar timer semantics

### Unit 5: T006
Paths: guest/systemd-compat/**, scripts/build-systemd-compat.sh, scripts/test-systemd-compat.sh

- [ ] T006 [M3] Extend selected manager with literal .timer unit support and standard administration/list-timers/clean state. Use real evaluator and native time semantics, supported M3 directive set including repeated/reset OnCalendar, Persistent, Unit default, AccuracySec and false WakeSystem. Store manager-owned native trigger timestamps and active timer recovery intent; no Android recurrence calculation. Expose deadline/activity via selected manager's existing IPC with versioned generation/reconciliation. Test reference and target hourly/daily/weekday/timezone/DST/leap/fractional/invalid/no-next, active suspend coalescing, persistent one-shot catch-up, inactive nonpersistent no replay, service active no restart, edit/reload/removal, state clean, race/manager recreation. WakeSystem=true explicitly unavailable until M4; no silent degradation. Acceptance: actual standalone manager executes the same literal fixtures as reference, not merely parsed units (FR-002–005,014–015; SC-001,004,007).

## M4 — Host bridge, migration and complete original acceptance

### Unit 6: T009
Paths: app/src/main/kotlin/dev/omalauncher/Runtime.kt, app/src/main/kotlin/dev/omalauncher/LinuxService.kt, app/src/main/kotlin/dev/omalauncher/LinuxBootReceiver.kt, app/src/main/kotlin/dev/omalauncher/LinuxWakeJob.kt, app/src/main/kotlin/dev/omalauncher/LinuxWakeReceiver.kt, app/src/main/kotlin/dev/omalauncher/linux/GuestServices.kt, app/src/main/kotlin/dev/omalauncher/linux/GuestUnitManager.kt, app/src/main/kotlin/dev/omalauncher/linux/GuestScheduler.kt, app/src/main/kotlin/dev/omalauncher/linux/BackgroundPolicy.kt, app/src/main/kotlin/dev/omalauncher/linux/Proot.kt, app/src/main/kotlin/dev/omalauncher/ui/settings/LinuxScreen.kt, app/src/main/AndroidManifest.xml, app/src/foss/AndroidManifest.xml, app/play-permissions.txt, app/src/main/res/values*/strings_linux.xml, app/src/test/kotlin/dev/omalauncher/linux/GuestUnitManagerTest.kt, app/src/test/kotlin/dev/omalauncher/linux/GuestSchedulerTest.kt, app/src/test/kotlin/dev/omalauncher/linux/BackgroundPolicyTest.kt, app/src/test/resources/comment-baseline.txt, guest/systemd-compat/**

- [ ] T009 [M4] Integrate chosen standalone manager with existing headless lifecycle, one manager process and OS-native deferrable/actual wakeup dispatch; no fcron adapter. Implement wake-class/generation acknowledgment, active-timer recovery, finite job lifetime, rearm/cancel/clock-zone/boot-update and correct stale-callback cancellation. Implement actual WakeSystem=true wake path with platform permissions and regrant, visible unavailable/deferred behavior on denial. Resolve OMA-001-STOP-EVIDENCE-04: prove reliable discrimination of Active apps Stop vs in-app stop vs involuntary death on all restore paths, including missing, filtered, displaced and unclassified exit evidence. If allowed platform observations are provably identical, obtain explicit owner resolution before changing either required behavior; no inferred authorization from absence. Resolve OMA-001-WAKE-REPLACE-03: ensure advanced/reloaded deadline publication cannot replace or cancel an executing OS callback; retain only latest desired next registration until finish or prove noninterference; scheduled-only wakes only due finite closure, not continuous server target; no indefinite lock in Scheduled; localized existing settings status, both flavor checks. Test a long-running actual due command across changed next deadline and reload, uninterrupted completion, subsequent eligible dispatch, explicit Stop cancellation and independent OS timeout, plus missing/filtered/displaced/unclassified exit evidence for both deliberate stop and ordinary kill. Test Android boundary races and real due work in idle. Keep useful neutral prior code only if verified, fix Compose lint rather than copying it. Acceptance: focused app tests, actual host dispatch and permission/recovery cases on phone (FR-004–005,007–011,013–016; SC-004–007).

### Unit 7: T010
Paths: guest/systemd-compat/**, scripts/build-systemd-compat.sh, scripts/test-systemd-compat.sh, app/src/main/kotlin/dev/omalauncher/Runtime.kt, app/src/main/kotlin/dev/omalauncher/linux/GuestServices.kt, app/src/main/kotlin/dev/omalauncher/linux/Bootstrap.kt, app/src/main/assets/**, README.md, docs/ARCHITECTURE.md

- [ ] T010 [M4] Reversible migration per contracts/background.md: reconcile prior experimental fcron fixture by its exact saved original/current entries, retain user tables, packages and rootfs, install collision-safe standalone manager/client, actual Dropbear/tunnel and other configured service units from existing native commands, preserve persistent disable state, transfer ownership once with independent rollback path, keep old definitions and keys. Demonstrate no duplicate service/timer owner and successful authenticated SSH/PTY plus native status after transfer. Use existing managed/update mechanisms where required; no destructive production reinstall. Document literal standard examples and supported profile, not a proprietary CLI. Acceptance: actual cutover/rollback proof and native service control on existing phone (FR-001,002,006,011–015; SC-002,003,006,007).

### Unit 8: T007
Paths: scripts/test-persistent-linux.sh, README.md, docs/ARCHITECTURE.md

- [ ] T007 [M4 release gate] Implement reusable safe acceptance harness and execute every US1–3 and SC-001–007: real several-hour locked idle SSH/PTY, cellular-only and outage/recovery, real daemon/manager/app kills, service disable, UI independence, reboot/first unlock and APK update, actual deep Doze and native persistent catch-up, active due timer after app loss, explicit stop and Active apps Stop with outstanding work, ordinary death vs deliberate stop with missing/filtered/displaced/unclassified evidence, noninterfering deadline advance and reload during executing finite work, separate explicit cancellation and OS timeout, wake permission revoke/regrant, schedule edits/removal, battery measurement, both build flavors and full existing CI including C sanitizers. From an ordinary guest shell, inspect service and timer-triggered job output, actual exit status and interrupted-execution evidence using documented native tools; no Android logcat prerequisite. Verify same existing guest and credentials; destructive tests only disposable installation. Correct actual source defects in their owning task paths, not just record them. Retain revision-correlated commands, logs, actual observed outcomes and issue evidence. Original feature complete only when every criterion passes.

## M5–M7 — Subsequent compatibility roadmap (not active tasks)

The proposed later profiles are retained in spec.md with concrete behavioral tests. Relative timers (M5), general dependencies/targets (M6), and drop-ins/templates/specifiers/transient execution/expanded log queries (M7) are candidates for subsequent narrowly authorized work. Do not bind new implementation units for them absent an actual required use case. Any dependency behavior necessary for the original phone units must be included in M1–M4, and basic guest-accessible service and job status/log inspection is a core requirement. The current task list does not delay the original release for broad systemd completeness.

## Dependencies and delivery

Order: retained baseline → T008 → T004 → T005 → T006 → T009 → T010 → T007. The first M4 release does not require general compatibility beyond its declared profile. Later profiles are an ordered extension roadmap, not active units or a substitute for that release's full acceptance. Do not mark a milestone complete on design, stub, documentation or isolated mocks. Native checkpoints own implementation commits; a new implementation assignment must bind this revised task list, never the preserved stale fcron binding.
