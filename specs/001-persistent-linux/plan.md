# Implementation Plan: Bounded systemd-compatible guest manager

**Feature**: [spec.md](spec.md) | **Revised**: 2026-12-12 | **Baseline**: 15d40e14f2cdda747c5626afe477259f50933800 | **Owner issue**: [#1](https://github.com/dzackgarza/omalauncher/issues/1)

## Summary

Replace the fcron-specific proposal with a standalone, unprivileged systemd-compatible guest manager. Reuse the verified Android shared lifecycle/FGS/s6 work, established service-manager code and systemd's actual expression evaluator. The first four functional milestones (M1–M4, after M0 reuse selection) deliver the original phone capability; M5–M7 are retained as a subsequent optional compatibility roadmap, activated only by demonstrated need and scoped authorization. Neither a full init emulator nor a new timer DSL is required.

## Technical context and decisions

- Existing app: Kotlin/Compose, PRoot, Android API 29–37, actual phone Pixel 10/API 37. Current service lifecycle shipped in 15d40e1; preserve it.
- Guest: aarch64 Arch, same real app UID, systemd 262.2-1-arch evaluator and s6. No privileged PID 1, cgroups, D-Bus, mount or identity switching. First candidate: MIT Go initd at a19238fd4399d5aee2a98c6080801547ce835d49; see [research](research.md). Candidate selection is M0, not a guess that the README implies compatibility.
- Native guest component lives in `guest/systemd-compat/` with a standalone build, command/client and test target, or a pinned integration of the selected upstream dependency; it does not import Android or Kotlin. Prefer upstream changes and a thin adapter, not a copied general-purpose init framework. If a separate upstream fork is needed, the task includes making the change and pinning its exact revision in this repo; no cross-repo orphan work.
- Literal system-style paths, standard symlinks and standard commands. One manager owns unit state, timers and activation. Use existing supervisor/logging; no separate job DB or recurrence evaluator. Durable timestamps and outstanding active timer state belong to the manager; Android's job/alarm registrations are derived, invalidatable deliveries.
- JobScheduler/WorkManager for finite deferrable work, AlarmManager/appropriate actual wake capability for WakeSystem=true. Do not turn every timer into a periodic Android job. Use the existing sticky specialUse FGS and opt-in partial wake lock for continuous authorization. Retain host permission/regrant and stop distinctions; T009 must prove discrimination even when bounded exit history is missing and noninterference of deadline updates with executing OS callbacks.
- Existing build and CI, focused guest and app tests, real systemd 262 differential fixture, physical phone. No weakened test/permission policy; all user-visible strings localized. No code performance target invented.

## Constitution check

Reuse existing tools, preserve installations, both flavors, existing test/comment policies and native workflow. The owner expressly authorizes bounded compatibility semantics, replacing the earlier prohibition on an emulator; all remaining constraints still apply. This design-only run changes specifications, not production source. Previous fcron draft retained in the original implementation checkout; do not land it. M4 migration uses normal managed-file/versioned update mechanisms where appropriate, not deletion or reinstallation.

## Dependency and execution order

| Milestone | Concrete result | Depends on |
|---|---|---|
| M0 | Real-UID source/behavior comparison and selected pinned manager/evaluator/parser; reference test harness | Existing baseline |
| M1 | Standalone verified service lifecycle subset | M0 |
| M2 | Standard administration and filesystem enablement, manager recovery | M1 |
| M3 | Standard persistent calendar timers and list-timers, durable state, reference tests | M2 |
| M4 | Existing Android host adapter, exact/deferrable wake class, reversible deployed migration and full original acceptance | M3 |
| M5 (roadmap) | Relative timers and native clock semantics | M4 + concrete authorized need |
| M6 (roadmap) | Bounded unit dependency graph and targets | Earlier applicable profile + concrete authorized need |
| M7 (roadmap) | Bounded drop-ins/templates/specifiers/transient services/expanded log queries | Earlier applicable profile + concrete authorized need |

All acceptance for the original request is mandatory at the M4 release boundary; no substitution of isolated tests for real device behavior. Later roadmap profiles are cumulative and explicitly scoped, not current open implementation work or an attempt to clone systemd's OS. Core service/job log inspection and the dependency handling needed by the actual original fixtures must be implemented by M4. See [tasks.md](tasks.md) for concrete independently testable work and paths, [contracts/background.md](contracts/background.md) for lifecycle, wake and migration contract, [data-model.md](data-model.md) for state ownership, and [quickstart.md](quickstart.md) for tests.

## Source boundaries

Guest manager and reused dependency adapter: `guest/systemd-compat/`, reproducible build/install scripts and differential fixtures in `scripts/`. Android: existing Runtime, LinuxService, LinuxBootReceiver, Proot, GuestServices, BackgroundPolicy, LinuxDns and localized Linux settings; introduce only the manager/deadline dispatch adapter and required OS callback classes (reuse useful neutral code from the previous draft only after reviewing its invariants). Do not put unit parsing, calendar math or service restart policy in Kotlin. No fcron patch/build integration in the new implementation. Retain the original dirty checkout and prior source evidence unchanged.

The normative [systemd conformance contract](contracts/systemd-conformance.md) binds the pinned real reference, applicable upstream tests, exact expected observations and each milestone's S/A/C/W cases. M0 establishes executable reference fixtures before implementing the candidate; each subsequent unit reruns the relevant cases and earlier regressions. Full supported directive/command contract is the milestone table in the specification; do not replicate it with contradictory meanings in implementation docs.
