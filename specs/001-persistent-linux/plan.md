# Implementation Plan: Persistent headless Linux

**Branch**: main | **Date**: 2026-12-12 | **Spec**: [spec.md](spec.md)

## Summary

Keep native fcron and s6 responsible for guest scheduling and service supervision; Android owns the minimal lifecycle/wake bridge. Preserve the existing rootfs and user service configurations. Import the original laptop's uncommitted s6 integration into this clean, current fork checkout without changing the original. The existing standard manager is not replaced.

## Technical Context

Kotlin 2.5, Android API 29–37, existing PRoot, Compose settings, s6 2.15.1.1 and fcron 3.4.1. Android JobScheduler supplies persisted one-shot eligible dispatch, and the existing specialUse foreground service supplies opted-in continuous operation. No exact-alarm permission, duplicate calendar engine or periodic per-job polling. The existing app prefs persist host policy; fcron owns spool state; s6 owns service directories. No new database. Build/test through existing Gradle and CI, plus actual installed phone. No new performance goals. Preserve Play/FOSS manifests, localization, existing update paths and user data.

## Constitution Check

Pass: use existing tools and native administration; retain existing installations and settings; retain the two flavors, native permission checks and existing comment/test policies. Verification is caller-visible and on-device. Changes are scoped to issue #1. Current original checkout is dirty; the isolated current checkout is the implementation workspace, not a replacement for it.

## Phase 0: Dependency and device evidence

See [research.md](research.md). Native s6 and fcron are already installed on the target. The installed fcron real-UID execution fails identity switching; use its upstream nonprivileged mode, preserving standard commands and native spool. Use a tiny, independently buildable native patch to report the existing scheduler's wake deadline and activity state; upstream nonprivileged mode disables fcrondyn and exposes no event-driven deadline interface. Do not implement calendar calculation or missed-job tracking. The actual real-UID isolated build and native table install/list succeeded; complete the due-job and catch-up experiment before touching the existing spool. Obtain the target SDK/device fixture and build access before device-dependent verification.

## Phase 1: Design & contracts

See [data model](data-model.md), [integration contract](contracts/background.md) and [validation](quickstart.md). The native scheduler's own epoch deadline is the sole input to OS scheduling; on eligible host dispatch, wake/reconstruct the native daemon and hold the OS job until native work completes or Android stops it. No recurrence calculation in Kotlin. In-app Stop always wins; Android Active apps Stop on supported versions withdraws continuous authorization but preserves scheduled work. Exact access is not required with deferrable JobScheduler dispatch. Use existing runtime preparation, DNS and s6 service ownership; no UI dependency.

## Source structure

- `app/src/main/kotlin/dev/omalauncher/Runtime.kt`, `LinuxService.kt`, `App.kt`: shared runtime and Android foreground service.
- `linux/Proot.kt`, `linux/GuestServices.kt`: preserve existing real-UID supervisor integration, stop/recovery ownership.
- `linux/BackgroundPolicy.kt`, `linux/GuestScheduler.kt`, `LinuxWakeJob.kt`, `LinuxBootReceiver.kt`: minimal host policy/deadline adapter and native lifecycle entry points.
- `app/src/main/AndroidManifest.xml`, `app/play-permissions.txt`, existing localized Linux settings: host permissions and controls only.
- `patches/fcron/`, `scripts/build-guest-fcron.sh`: pinned upstream fcron integration/build only; native commands and persistent spool retained.
- Existing app test directory and physical-phone validation, no application test baseline changes except legitimate reductions required by the comment policy.

## Delivery order

1. Existing s6 + shared headless lifecycle and persistent host policy, recovery, boot and explicit stop.
2. Native fcron dependency compatibility, host deadline hook, JobScheduler and finite wake dispatch with native scheduler state.
3. Settings, localized user instructions, runnable physical-device acceptance harness and full physical-device acceptance across service control, power, reboot, update and cellular transitions.

The implementation is not complete until all SC-001–007 pass. A lack of device/SDK access does not license weakening them. Use exact focused checks during edits, actual repository CI at the delivery boundary, and retained revision-correlated evidence.
