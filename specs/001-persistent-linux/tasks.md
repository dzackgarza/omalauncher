# Tasks: Persistent headless Linux

**Input**: [spec.md](spec.md), [plan.md](plan.md), [research.md](research.md), [integration contract](contracts/background.md).

The complete feature is the requested delivery, not any individual unit. All acceptance conditions in SC-001–007 remain binding. Use the existing Gradle focused test selection and upstream CI; record the actual guest/SDK/device fixture before device-dependent work; retain actual commands, exit results and source revisions in the native run. No application test or baseline may be weakened.

## Phase 1: Persistent services and host control (US1, US3)

### Unit 1: T001, T002, T003
Paths: app/src/main/kotlin/dev/omalauncher/Runtime.kt, app/src/main/kotlin/dev/omalauncher/LinuxService.kt, app/src/main/kotlin/dev/omalauncher/LinuxBootReceiver.kt, app/src/main/kotlin/dev/omalauncher/App.kt, app/src/main/kotlin/dev/omalauncher/linux/Proot.kt, app/src/main/kotlin/dev/omalauncher/linux/GuestServices.kt, app/src/main/kotlin/dev/omalauncher/linux/BackgroundPolicy.kt, app/src/main/kotlin/dev/omalauncher/ui/settings/LinuxScreen.kt, app/src/main/AndroidManifest.xml, app/play-permissions.txt, app/src/main/res/values*/strings_linux.xml, app/src/test/kotlin/dev/omalauncher/linux/BackgroundPolicyTest.kt, docs/ARCHITECTURE.md

- [ ] T001 [US1] Preserve the existing real-UID s6 integration from the original laptop checkout. Implement one headless preparation path, supervisor recovery/stop ownership, sticky foreground service restoration and boot/update reception without UI startup in Runtime, LinuxService, Proot, GuestServices and LinuxBootReceiver. Preserve native service enable/disable, rootfs and credentials. FR-001,006–009,011–013.
- [ ] T002 [US3] Persist opt-in host policy and enforce durable explicit Stop, distinguish relevant Android user-requested system stop from ordinary death, acquire/release continuous partial wake lock only under Always available, expose policy and effective power status in existing Session card using localized strings, native battery settings and manifest permissions. FR-008–010,013,016. Scheduled-only mode never starts continuous backend on a headless wake.
- [ ] T003 [US1] Add focused tests of policy decisions and recovery restrictions, exercise source build and unchanged comment policy, and verify s6 supervisor lifecycle and existing service disable/enable and authenticated SSH on actual guest when device access permits. SC-002,003,005,006. Acceptance: existing focused Gradle test (or the same unchanged JVM test via the installed pinned compiler/JUnit), existing CI, actual physical-phone service scenarios. Do not mark phone behavior verified by a unit test.

## Phase 2: Native scheduled jobs (US2, US3)

### Unit 2: T004, T005, T006
Paths: patches/fcron/**, scripts/build-guest-fcron.sh, scripts/test-guest-fcron.sh, app/src/main/kotlin/dev/omalauncher/linux/GuestScheduler.kt, app/src/main/kotlin/dev/omalauncher/linux/BackgroundPolicy.kt, app/src/main/kotlin/dev/omalauncher/LinuxWakeJob.kt, app/src/main/kotlin/dev/omalauncher/LinuxBootReceiver.kt, app/src/main/kotlin/dev/omalauncher/Runtime.kt, app/src/main/kotlin/dev/omalauncher/LinuxService.kt, app/src/main/kotlin/dev/omalauncher/ui/settings/LinuxScreen.kt, app/src/main/AndroidManifest.xml, app/src/main/res/values*/strings_linux.xml, app/play-permissions.txt, app/src/test/kotlin/dev/omalauncher/linux/GuestSchedulerTest.kt, docs/ARCHITECTURE.md, README.md

- [ ] T004 [US2] Use pinned upstream fcron 3.4.1's native nonprivileged mode; prove ordinary fcrontab installation and due-job execution, native persisted catch-up, reload and deadline export against an isolated spool in actual guest. Supply a minimal native integration patch and reproducible install/build command without altering existing user schedules, including native identity and state handling. FR-002–005,015. Acceptance: source build and real native scheduler tests, no custom cron parser or job registry.
- [ ] T005 [US2] Wire foreground native scheduler deadline/activity events to Android's persisted one-shot JobScheduler dispatch and common headless runtime; restore after boot, update, time changes and native reload, preserve missed-run semantics, avoid duplicate dispatch, finish finite OS wake job when native work completes, cancel on explicit stop; scheduled-only wake does not start s6. FR-003–005,007–010,016. No exact permission. Add focused native event/host integration tests and verify actual deep Doze and missed occurrences. SC-001,004,005,006.
- [ ] T006 [US3] Complete effective scheduler status, native configuration instructions and relevant localization. Test ordinary native edits, disabled jobs, multiple due jobs, interrupted jobs, boot/resume and current native manager control. FR-002–005,010,013–016. Acceptance: focused Gradle tests and real scheduler test, target phone scheduled-only lifecycle cases, existing repository CI.

## Phase 3: Complete acceptance

### Unit 3: T007
Paths: specs/001-persistent-linux/tasks.md, docs/ARCHITECTURE.md, README.md, app/src/main/**, app/src/test/**, patches/fcron/**, scripts/build-guest-fcron.sh, scripts/test-guest-fcron.sh, scripts/test-persistent-linux.sh

- [ ] T007 Deliver a runnable scripts/test-persistent-linux.sh physical-device acceptance harness; verify all SC-001–007, including actual locked screen for several hours, cellular-only transition, loss/recovery, ordinary Android process death, supervisor and daemon recovery, system Active apps Stop vs explicit Linux Stop, reboot after first unlock, APK upgrade without reinstall, native disable/enable, deep Doze and eligible dispatch, both build flavors, measured battery cost and actual shell/PTY. Preserve existing configuration; perform destructive removal/uninstall only in a disposable secondary installation; record actual fixture and revision-correlated logs at issue #1. Correct any discovered implementation gaps. Acceptance: complete physical-device and existing CI evidence (FR-014–016), not a declaration.

## Dependencies

Unit 1 establishes the shared lifecycle; Unit 2 reuses it for native timer dispatch. Unit 3 verifies the complete feature. No product implementation is accepted on the basis of planning documents or isolated tests.
