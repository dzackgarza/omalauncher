# Feature Specification: Persistent headless Linux services and timers

**Feature Directory**: `specs/001-persistent-linux`
**Feature Branch**: `main`
**Created**: 2026-12-12
**Status**: Design and specification independently reviewed and accepted (native run `9d6551b2`)
**Input**: [Issue #1](https://github.com/dzackgarza/omalauncher/issues/1) and its [supporting analysis](https://github.com/dzackgarza/omalauncher/issues/1#issuecomment-7650017580), including the [Android lifecycle audit](https://github.com/dzackgarza/omalauncher/issues/1#issuecomment-7650194703); owner requires standard cron/systemd syntax and durable SSH/tunnel operation on mobile networks.

## User Scenarios & Testing

The existing Arch Linux ARM root filesystem is the host for scripts, coding agents and remote services. The user administers it with the same Linux tools and files they would use on another Linux machine. Android supplies the boot, wake-up, process and network lifecycle that PRoot cannot supply. A launcher activity or terminal is not a prerequisite for enabled background work.

### User Story 1 — Keep the existing guest accessible over SSH (Priority: P1)

As the phone owner I enable ordinary Linux services for the existing SSH server and tunnel. I can put the phone in my pocket, switch to another app, leave Wi-Fi coverage or reboot it, and reconnect to that same guest without opening Omalauncher.

**Why this priority**: The persistent backend is a direct user requirement and the shared headless lifecycle is necessary for all other background execution.

**Independent Test**: Use the installed guest and existing key-authenticated SSH/tunnel configuration. Enable both services through the selected standard manager and choose the always-available host policy. Connect from rack or laptop without using adb to start services; exercise the following events and record actual outcomes.

1. Given enabled backend services, when the screen is locked for several hours and the phone enters its real idle/power-saving regime, then a new authenticated SSH session reaches the original guest while the screen remains off; an interactive shell and PTY work.
2. Given working SSH through the tunnel on Wi-Fi, when Wi-Fi is disabled and mobile data is available, then the tunnel reconnects and a new SSH session reaches the same guest without user action or a Wi-Fi-specific endpoint. Given temporary loss of all connectivity, the same recovery occurs once an eligible network is available.
3. Given running enabled services, when the SSH server or tunnel process exits unexpectedly, then the standard service manager restores the failed process. When the supervisor itself exits unexpectedly, the host runtime restores it and its enabled services. The result is one instance of each enabled service, not orphan processes or duplicate listeners.
4. Given enabled background operation, when Android kills the application process without force-stopping it, then Android's service recreation restores the headless guest and the enabled services. No activity is launched. A new authenticated SSH connection works.
5. Given persistent background operation, when the device reboots and the user performs the first unlock, then the existing enabled services start automatically without the user launching Omalauncher or a terminal. Existing host keys, authorized keys, user identity, guest filesystem and tunnel configuration are retained. An APK update has the same recovery requirement.
6. Given an active SSH backend, when all Linux windows close or the home activity is destroyed or replaced, then the backend remains available. A window returning later attaches to the existing runtime rather than starting a duplicate supervisor.
7. Given a user-supplied foreground service with a native restart policy, when the user installs and enables it using the selected manager's existing service definition and tools, then it starts, can be inspected through the manager's native status/logs, and follows its restart policy without a launcher change. When the user persistently disables it using the native manager, it remains disabled after supervisor recreation, ordinary application-process death, and reboot. Explicit native re-enablement restores it; host recovery does not rewrite native enablement.

### User Story 2 — Run standard scheduled jobs during inactivity (Priority: P1)

As the owner I configure recurring backup, sync, maintenance or agent scripts in literal Linux scheduler files. A job which is due while the phone sleeps executes at the next eligible execution opportunity without manual unlock or a permanently awake CPU. A job explicitly configured to catch up after downtime does so after restart.

**Independent Test**: Enable the scheduled-jobs host policy without enabling continuous availability. Install a recurring calendar job that appends a unique dated record and a persistent daily job through the selected standard scheduler. Verify due times, actual dispatch and exit results in the native scheduler's records and the script's output.

1. Given a configured calendar job with an upcoming deadline, when Android enters deep Doze before that deadline, then the host wake mechanism supplies a permitted execution opportunity and the native scheduler runs due work while the display stays off. For deferrable work this can be an eligible maintenance window; for a supported wake-enabled timer use the host's permitted wakeup mechanism. Do not wait for a user opening the launcher.
2. Given a persistent calendar job whose scheduled time passes while the guest is unavailable or the phone is off, when the guest is restored (after first unlock if rebooted), then the native scheduler makes its documented missed-job catch-up activation without replaying every missed occurrence. Future scheduled times remain governed by the native schedule.
3. Given a scheduled job or timer, when the owner changes the schedule, disables it or removes it through standard administration, then the next host wake registration reflects the resulting earliest eligible deadline or is cancelled. No removed job runs from stale Android wake registrations. Clock/time-zone changes and a guest scheduler restart recompute that deadline through the native scheduler.
4. Given several due jobs or repeated wake signals, when the scheduler evaluates the table, then concurrency, overlap, ordering and dispatch follow the selected scheduler's native configuration; no duplicate dispatch is introduced by the Android bridge. A job interrupted by process death is not claimed to have completed; subsequent execution uses native persistence/retry semantics, not an invented exactly-once promise.
5. Given a job with a normal recurring crontab entry and one with explicit catch-up configuration, then ordinary entries keep native ordinary-cron behavior (no retroactive replay of arbitrary missed jobs), and persistent entries have the configured catch-up behavior. Boot/resume-specific entries keep their established meanings. The host does not silently rewrite entries.
6. Given no due work and no request for always-available operation, the host allows normal sleep; continuous wake locks are not held merely to run a timer. During finite work, any lock is bounded to that work and released when the work exits or is cancelled.

### User Story 3 — Control background operation without replacing Linux administration (Priority: P1)

As the owner I can select an Android power/lifecycle policy without changing my native service or timer definitions. I can explicitly stop Linux and know that it remains stopped until I start it again.

**Independent Test**: On the existing Settings > Linux Session card, select each policy and inspect behavior; test a user stop, explicit start and app update on the deployed installation. Test destructive guest removal and application uninstall only on a disposable installation; never remove the deployed guest.

1. Given an installed guest, the Session card presents the existing Start/Stop controls and one host policy choice: **Off** (default/current interactive behavior), **Scheduled jobs** (deferred execution with normal sleep), or **Always available** (enabled services and scheduled jobs, with continuous availability policy). This control does not define individual services or jobs. Show effective host state alongside the selected policy, including when required Android permission or battery policy is missing; provide a link to the appropriate existing Android system setting. Off does not destroy the guest or modify any Linux configuration.
2. Given an installed guest explicitly stopped by the user, when the device boots, a queued alarm/work item fires, a service restart arrives, or the policy changes, then the guest stays stopped and the pending wake/start requests do not start it. Start Linux is the explicit action that clears the stopped state; then the chosen policy resumes. Stop cancels host wake registration, stops guest processes using the existing stop path and releases locks without deleting schedules or service files.
3. Given Always available, when the user selects Scheduled jobs or Off, then the continuous availability request and any continuous wake lock are withdrawn. Scheduled jobs continues deferrable scheduling when Linux is not explicitly stopped; Off removes automatic background restoration and wake registration. Neither selection kills an otherwise active interactive session merely because it changed the host policy.
4. Given no installed guest, show the existing install state; background choices cannot start an installation, and no boot/worker/service event installs or removes Linux.
5. Given an Android system restriction, denied permission, force-stop, or unavailable network, the application must not report guaranteed availability that it cannot provide. When applicable operating-system restrictions cease, enabled work resumes without new manual launches except where Android itself requires user reactivation. Force-stop is distinct from ordinary process death and is not bypassed.
6. Given existing user service directories, schedules, rootfs and settings, then enabling background operation, restarting or upgrading the application preserves them. No credentials or rootfs are relocated to device-protected storage for pre-first-unlock operation.
7. Given Always available and a pending scheduled job on Android 13+, when the user stops Omalauncher through Android Active apps, then the continuous backend stops and does not return on a later alarm or worker wake. On the first subsequent entry, before backend startup, persist Scheduled jobs in place of Always available. Already configured scheduled work still runs at an eligible opportunity without restoring the continuous SSH/tunnel backend or its indefinite wake lock. Native service definitions and schedules remain intact. Off and Scheduled jobs remain unchanged, and a pre-existing explicit Stop Linux still takes precedence. The user explicitly selects Always available again to restore continuous service operation; ordinary process death still restores it automatically.
8. If the chosen host bridge uses exact-alarm special access, given a fresh installation without access or an existing pending deadline whose access is revoked, then native schedules and catch-up state remain intact, eligible jobs can run through permitted deferrable dispatch, and exact wake capability is shown as unavailable rather than claimed to work. When the user regrants access, host wake registration is rebuilt from the existing scheduler's current deadline without opening a guest window or editing the schedule. Permission restoration does not override explicit stops. If the bridge uses no exact access, this scenario is inapplicable.

### Edge Cases

- Boot before credential-encrypted storage becomes accessible: do not start the guest until first unlock. Reboot while a job is active: native durable scheduling state remains authoritative; no claim that the killed shell process or TCP session survives.
- Doze is not the same as a dim display. Deep idle can suspend networking and ignore ordinary wake locks; a foreground notification alone is not proof of reachability. Test actual idle and the applicable Android permission/battery exemption conditions.
- Repeated boot/unlock/start/sticky callbacks and a simultaneous foreground launch: one initialized guest/scheduler/service manager per applicable runtime lifetime. A background wake must not open an activity, start an install, or race a stop/remove. It must distinguish an involuntary kill, Android Active apps Stop, force-stop, in-app Stop Linux and permission-induced process termination.
- Scheduled-only mode may keep ordinary guest processes while the OS allows them, but does not promise continuous inbound network availability or keep the CPU awake for daemon lifetimes. An interactive session can continue while changing the host policy; native service enablement is not rewritten. A scheduled-only wake, especially after Active apps Stop, initializes only the scheduler and units needed for the due job, not the continuous server target or the whole enabled s6 service tree.
- Multiple network transitions, mobile carrier NAT, unavailable UDP, or no coverage: use the default network and existing transport's reconnect/fallback; do not require Wi-Fi. No promise of reachability when there is no usable network or the device is powered off.
- Missing/incompatible scheduler or supervisor: surface failure through existing Linux service status and native logs; do not label an unsupported setup as working. Choose the implementation by the reuse/compatibility gate below, not by weakening acceptance.

## Requirements

### Functional Requirements

- **FR-001**: Run scheduled commands and enabled services in the existing installed Omalauncher Arch guest with its existing files, identities and guest environment; no separate Termux/ServerBox guest or privileged system requirement.
- **FR-002**: Use unmodified conventional Linux configuration and tools: actual systemd `.timer`/`.service` units and standard administration if a reusable compatible runtime passes the required semantics, otherwise real fcron crontabs and a standard supervisor. Do not introduce an Omalauncher timer/service language, parser, command hierarchy or management database.
- **FR-003**: The selected scheduler is the sole authority for calendar calculations, next deadlines, persistent scheduling state, catch-up, job concurrency and dispatch. Preserve native semantics for normal and persistent jobs. A systemd timer with `Persistent=true` and `OnCalendar=` performs one catch-up activation for one or more missed occurrences during inactivity; a service already active is not restarted merely because its timer elapses. The fcron alternative uses calendar `&bootrun` entries for catch-up after downtime/resume, distinct from unconditional extra `runatreboot`/`runatresume` activations and uptime schedules.
- **FR-004**: Use host-native scheduling/wakeup facilities solely to deliver the scheduler's computed deadline or a permitted deferred execution opportunity. Update/re-arm/cancel the registration when the native schedule changes, the scheduler advances, the clock/zone changes, or the runtime is restored. No independent recurrence calculation or periodic polling of individual schedules.
- **FR-005**: Durable enabled timers and native scheduling state survive ordinary app-process death, reboot and upgrade; reconstruct host wake registration after reboot/first unlock. If exact-alarm access is used, preserve native schedules during denial/revocation, use eligible deferred dispatch with exact wake capability visibly unavailable, and automatically reconstruct registrations upon verified regrant without guest UI interaction, subject to the existing stop policy. Execute persistent due work at the next eligible opportunity without manual launcher interaction.
- **FR-006**: Standard service manager owns start/stop/enablement, process supervision, restart policies, native status and logging for arbitrary user-defined services, not a hard-coded list of daemons. Preserve persistent native enable/disable choices across all recovery paths; temporary and persistent service control retain the selected manager's meanings. Restore supervisor on unexpected exit; do not implement separate per-daemon Kotlin retry/supervision loops, log rotation or a retry queue.
- **FR-007**: The guest runtime is initialized through one shared headless path. The launcher is a consumer; closing windows, leaving Home, activity destruction and process recreation do not constitute an instruction to stop enabled background operation.
- **FR-008**: Persist the user's chosen background host policy and honor the existing durable explicit Stop Linux state on every start, boot, sticky restart and wake. Start Linux clears the stop. Stop/remove terminates managed processes, cancels host work and releases locks; no enabled background action starts an uninstalled or explicitly stopped guest. Android Active apps Stop withdraws continuous authorization (Always available becomes Scheduled jobs) while retaining already configured scheduled work, unless Linux was explicitly stopped. Before any restoration, distinguish that deliberate system stop from ordinary process death; scheduled-only dispatch must not implicitly restore continuous services. Explicit selection of Always available restores continuous authorization.
- **FR-009**: Restore opted-in continuous guest operation when Android recreates its foreground service, including a null-intent restart, and after reboot/first unlock and app upgrade. Restore the selected scheduler/service manager, not individual detached leftovers. Do not promise surviving live processes through reboot.
- **FR-010**: Scheduled jobs policy permits normal sleep between work; finite job wake locks have a bounded lifetime. Always available uses an explicit user-authorized CPU/network availability policy with the necessary Android power permissions, not a display wake. Expose effective availability and applicable permission remedy in existing Linux settings; release continuous locks on opt-out/stop.
- **FR-011**: Enabled backend services stay reachable while the display is off with applicable platform power settings. Continue operation across Wi-Fi/mobile-data transitions and restore connectivity after network loss using Android's default network. Reuse the existing DNS and transport behavior; no Wi-Fi-only address binding or public mobile IP prerequisite.
- **FR-012**: Preserve the actual installed SSH implementation, local listener, authorized keys, user and PTY/shell behavior, and authenticated tunnel configuration. Service examples naming OpenSSH are illustrative; the current deployment uses a PRoot-compatible Dropbear build. Do not replace it with OpenSSH without a demonstrated need.
- **FR-013**: Use the existing private credential-encrypted guest storage, with automatic restoration after first unlock; no credential relocation to achieve pre-unlock access. Preserve ordinary interactive Linux behavior and existing installations, including upgrade/migration mechanisms and Play/FOSS permission boundaries.
- **FR-014**: Supply runnable acceptance tests on the physical target phone, including real deep Doze, screen locked for several hours, remote authenticated connections on cellular, ordinary process death, Android Active apps Stop with a pending schedule, supervisor/daemon death, total network loss, reboot/first unlock, upgrade, UI destruction, explicit stop and schedule edits/catch-up. If exact-alarm access is used, also exercise denied fresh access, revocation with a pending deadline, and regrant without opening a guest window. Record exact fixture/build/device/OS, relevant power state, scheduled deadlines/actual executions and remote outcomes; no success assertion from configuration alone.
- **FR-015**: Investigate an existing no-fork solution for the same guest first and reuse it if it meets every required behavior. A minimal upstreamable extension to the existing lifecycle is authorized if the stock app cannot meet the behavior. Prefer an upstream contribution to maintaining a permanent fork, with the fork available for development and validation. Compare actual compatible dependencies and prove the chosen scheduler/service manager and host bridge on target PRoot; no general-purpose scheduler or init-system implementation.
- **FR-016**: Retain the documented scope of Android restrictions (including explicit force-stop, unavailable power/network, credential lock and OEM policies); disclose missing capability and distinguish recovery from uninterrupted connection. Restrictions are test conditions, not blanket exemptions from the required cases where Android permits execution.

### Key Entities

- **Existing Linux installation**: rootfs, guest identity, installed packages, user-controlled schedules, service configuration and keys. Its storage owner and lifecycle remain unchanged.
- **Desired background policy**: one of Off, Scheduled jobs, Always available, persisted with the existing explicit Linux stopped preference. The preference governs whether restoration is permitted, not which services/timers are configured.
- **Native timer/job**: its schedule, enablement, command, next deadline and durable execution state; owned exclusively by the standard scheduler.
- **Native service**: its enabled state, foreground command, restart policy, status/logs; owned exclusively by the standard supervisor.
- **Host wake registration**: a derived OS-owned dispatch request for the native scheduler's deadline; never an independent timer registry.
- **Effective guest availability**: observable runtime/supervisor/permissions/network readiness, distinct from desired policy; service status is the manager's native status.

## Success Criteria

### Measurable Outcomes

- **SC-001**: All three standard fcron examples or the equivalent actual systemd timer/service examples below are administered through the native tools, without a launcher timer API. Native scheduler output and logs prove execution and the configured missed-run semantics (US2; FR-002–005).
- **SC-002**: Remote authenticated SSH with working shell/PTY reaches the same existing rootfs before and after several hours screen locked, Wi-Fi disabled with cellular data available, network handoff and loss/recovery (US1; FR-001, 010–012).
- **SC-003**: Killing SSH, tunnel, supervisor and separately the Android process demonstrates restoration from persistent state; reboot plus first unlock and APK update restore enabled work without opening the launcher. Closing the launcher/terminals has no effect on the running backend. An independently configured foreground service follows its native restart policy and persistent disable/re-enable choices across supervisor, app and phone restart (US1; FR-006–009, 013–014).
- **SC-004**: A due timer fires in actual eligible Android idle conditions without user wake; a missed persistent timer catches up after reboot/downtime. Editing/removing a native schedule changes/cancels wake registration without stale/duplicate dispatch. If exact access is used, revocation/denial preserves the schedule and allowed deferred work, and verified regrant restores host registration and due dispatch without guest UI interaction. Logs distinguish scheduled time, dispatch and actual completion (US2; FR-003–005, 014).
- **SC-005**: Scheduled-only operation does not hold an indefinite CPU wake lock; Always available works with the required user-authorized power policy and no screen wake. Record measured battery cost on target device, not an invented battery target (US2–3; FR-010, 014, 016).
- **SC-006**: Explicit Stop Linux remains stopped across reboot and wake callbacks; explicit start recovers enabled work. Android Active apps Stop separately suppresses continuous backend recovery while already configured scheduled jobs still execute. Explicit re-enablement restores continuous operation; ordinary Android process death continues to recover automatically. Opt-out releases continuous availability resources; guest removal or application uninstall on a disposable installation does not trigger a new install. User files, keys, schedules and service definitions survive app update (US3; FR-008, 010, 013).
- **SC-007**: Evidence establishes a minimal existing-tool integration satisfying SC-001–006 in the actual guest, with no duplicated scheduling/service authority; both build flavors respect declared permissions and existing installation behavior. A documented dependency name or passing isolated unit test is insufficient (FR-014–016).

## Assumptions

- The target is the existing unrooted Android device, not a replacement environment. Read-only authenticated SSH on 2026-12-12 confirmed an aarch64 guest with fcron 3.4.1-1 and s6 2.15.1.1-1 already installed, the standard s6 service directory present, and s6, Dropbear and cloudflared processes running; no fcron daemon was observed. This establishes the installed candidates, not timer or restart correctness. The installed Omalauncher version, Android version, OEM power rules, PRoot version and actual package compatibility must still be captured in the validation fixture before implementation.
- A reboot acceptance begins after first unlock of credential-encrypted storage. Power-off, absent network, explicit Android force-stop and OS-imposed denial are real boundaries; no root-only bypass is authorized.
- Off/Scheduled jobs/Always available are proposed delegated host-policy labels/defaults; the exact Android native control presentation remains consistent with existing Settings > Linux. No new scheduler administration surface is authorized.
- Prefer the already deployed authenticated SSH/tunnel configuration; actual paths and credentials stay on their owning device. Do not publish key material.
- A deferrable job may run late under Doze; neither Android dispatch nor arbitrary shell effects provide an exactly-once or exact wall-clock delivery guarantee. No additional performance target is imposed.

## Architecture and dependency constraints

| Concern | Authority |
|---|---|
| Calendar syntax, enablement, deadline calculation, persistent missed-run behavior, dispatch | Existing Linux scheduler |
| Service definitions, restart, process status, logs | Existing Linux service manager |
| Boot, process recreation, power/wake-up, connectivity | Android |
| Guest initialization, lifecycle adapter, host policy | Omalauncher |

The launcher consumes the shared runtime. Android boot, lifecycle and wake events enter the existing guest initialization/PRoot API; the scheduler provides a next-deadline hook back to Android; the standard service manager runs the daemon commands. A single authoritative native scheduler and a single chosen service manager are sufficient. No launcher-owned cron parsing, generic init clone, additional job DB, scheduling algorithm, per-daemon supervision, retry queue or log rotation.

### Standard interfaces and selection gate

Investigate real compatible systemd timer and service semantics first (not merely a tool that parses unit files). Under PRoot the app lacks the privileged kernel/PID 1/cgroup environment of a normally booted systemd Linux host. [docker-systemctl-replacement](https://github.com/gdraheim/docker-systemctl-replacement) implements systemctl-like container operations. The complete 7,462-line [systemctl3.py at 15a25095](https://github.com/gdraheim/docker-systemctl-replacement/blob/15a2509551306789afbba32a47360365355a9bc4/files/docker/systemctl3.py), inspected on 2026-12-12, contains no OnCalendar, Persistent=, WakeSystem, list_timers or list-timers implementation; the occurrences of timers.target are target/alias mappings. Do not select this revision as the timer engine. Consider another existing implementation only with concrete evidence of the required semantics, including behavior under PRoot. If a reusable implementation supports the complete behavior, use actual files and standard tools:

```ini
# backup.timer
[Unit]
Description=Scheduled backup
[Timer]
OnCalendar=hourly
Persistent=true
WakeSystem=true
[Install]
WantedBy=timers.target
```

```ini
# backup.service
[Service]
Type=oneshot
ExecStart=/root/bin/backup.sh
```

```ini
# cloudflared.service
[Service]
ExecStart=/usr/bin/cloudflared tunnel run oma
Restart=always
RestartSec=5
[Install]
WantedBy=multi-user.target
```

Use conventional `systemctl daemon-reload`, `enable --now backup.timer`, `list-timers`, `status` and `disable --now` where that implementation actually supports them. For `WakeSystem=true`, validate a wake-up host mechanism, not just parsing the flag. `OnBootSec=` is a native monotonic deadline relative to boot, not an invented boot-only job. Consult [systemd.timer(5), v251](https://www.freedesktop.org/software/systemd/man/251/systemd.timer.html) and [systemd.service(5)](https://www.freedesktop.org/software/systemd/man/latest/systemd.service.html).

If no existing compatible systemd solution passes, use real [fcron](https://fcron.free.fr/) with `fcrontab -e`, ordinary cron syntax plus fcron's documented native options:

```cron
&bootrun */30 * * * * /root/bin/sync.sh
&bootrun 0 3 * * * /root/bin/backup.sh
&bootrun 0 * * * * /root/bin/sync.sh
```

These are independent examples (the first and third are alternative sync schedules, not two jobs to install together). Fcron supports subdaily calendar entries and missed-run handling, unlike traditional anacron's day-based scheduling. Use the native spool and existing `fcrontab` commands. [fcrontab(5)](https://man.archlinux.org/man/fcrontab.5.en) defines `bootrun`, `runatreboot`, `runatresume`, and uptime entries. [fcrondyn(1)](https://man.archlinux.org/man/fcrondyn.1.en) provides `fcrondyn -x ls` with the scheduler-computed SCHEDULE field in the host timezone. [fcron(8)](https://man.archlinux.org/man/fcron.8) supplies foreground operation (`-f`), native reload notifications, state-saving shutdown and Linux suspend handling. Investigate the native dynamic control protocol or minimal next-deadline notification hook, including re-arm after edits/reload and restart, rather than independently parsing a table. Validate actual identity/account/PAM/spool requirements and state retention during Android idle/recovery; Linux suspend detection is not evidence of Android Doze compatibility. A one-shot native due-work invocation may be useful only if native persistence, deadline export and dispatch semantics are verified.

With fcron, prefer the already existing laptop s6 changes (not yet in fork HEAD at baseline): `GuestServices.kt`, Runtime/Proot integration, `~/.config/omalauncher/services/` ordinary s6 scan directories, executable run files, `s6-svscan`, `s6-svscanctl` and real app UID (`fakeRoot=false`). It currently logs supervisor exit; add actual restoration of the supervisor through the host lifecycle. Use standard `s6-svc`/`s6-svstat` and native logging. In particular, `s6-svc -D` and `s6-svc -U` persist down/up intent through the service directory's native state; a restored scan must honor it. See [s6-svc](https://skarnet.org/software/s6/s6-svc.html). With actual systemd, use standard service enable/disable and start/stop; disabling a service does not in itself forbid other explicit native activation paths. Supervisor and runit are mature non-PID-1 alternatives; Supervisor is available in [Arch Linux ARM](https://archlinuxarm.org/packages/aarch64/supervisor). Do not introduce two supervisors. If s6 proves unsuitable, the following existing Supervisor syntax illustrates the same intended process ownership:

```ini
[supervisord]
nodaemon=true
[program:sshd]
command=/usr/bin/sshd -D -e
autostart=true
autorestart=true
startsecs=3
[program:cloudflared]
command=/usr/bin/cloudflared tunnel run oma
autostart=true
autorestart=true
startsecs=3
```

Use the actual deployed SSH command and configured tunnel instead of blindly applying these illustrative commands; retain its authentication, keys and port.

### Android host integration

Baseline fork revision [063d99d4](https://github.com/dzackgarza/omalauncher/tree/063d99d4f1c6ee3153a74ddb34c2d79fd7109b6e). Current `LinuxService` returns `START_NOT_STICKY`, uses process-local `wanted`, watches bootstrap state, and does not restore the runtime independently. `App` lazily owns Runtime, `MainActivity` invokes `Runtime.start()`; `Runtime.withService` starts foreground service and bootstraps PRoot; `setService` logs failed background starts. The manifest declares `specialUse` but lacks explicit boot and wake-lock permissions. `Proot` supplies normal `--kill-on-exit` and app-launch `keepChildren` semantics; [architecture](https://github.com/dzackgarza/omalauncher/blob/063d99d4f1c6ee3153a74ddb34c2d79fd7109b6e/docs/ARCHITECTURE.md) states guest processes die with the app. Reuse these mechanisms rather than starting detached processes. `SessionBus` already has a specialized D-Bus restart loop; no generalization into a bespoke per-service manager is warranted.

| Existing touchpoint | Required integration |
|---|---|
| `app/src/main/AndroidManifest.xml` and flavor manifests | Boot reception, `RECEIVE_BOOT_COMPLETED`, `WAKE_LOCK`, applicable foreground service/host wake permissions. |
| `app/src/main/kotlin/dev/omalauncher/LinuxService.kt` | Sticky opted-in restoration with persisted desired state and null-intent handling; timely foreground notification. |
| `App.kt`, `Runtime.kt`, `MainActivity.kt` in same package | One shared headless startup/stop/remove path independent of activity creation; ensure failed FGS starts are not treated as a running backend. |
| `linux/Proot.kt`, existing `GuestServices.kt` integration | Foreground process execution, native manager lifetime, actual UID, process-tree cleanup. |
| Android boot receiver and selected OS work/alarm adapter | Reconstruct enabled runtime and native deadline registration after boot/unlock/update; dispatch eligible wake events through shared path. |
| `ui/settings/LinuxScreen.kt`, existing settings/permission UI and localized strings | Host policy and effective availability controls only. |
| `linux/LinuxDns.kt` | Reuse default-network callback and existing guest DNS updates. |

Retain `specialUse` if valid for supported SDK and distribution requirements. Android's [Service.START_STICKY](https://developer.android.com/reference/android/app/Service#START_STICKY) explicitly distinguishes sticky recreation from an initial prohibited background FGS start. Do not assume every boot/worker start is exempt. [Android 15 FGS changes](https://developer.android.com/about/versions/15/changes/foreground-service-types) and [timeouts](https://developer.android.com/develop/background-work/services/fgs/timeout) impose restrictions on `dataSync`, including its six-hour budget per 24 hours for applicable target SDKs; do not misclassify an indefinite backend. Respect existing flavor declarations and `app/play-permissions.txt`, rootfs steps and managed/versioned storage rules in AGENTS.md and architecture docs. Do not silently bypass platform user restrictions.

[WorkManager](https://developer.android.com/develop/background-work/background-tasks/persistent) supplies persisted OS dispatch, network constraints, unique work and retries with its own internal SQLite persistence. Periodic work is inexact and has a 15-minute minimum interval; Doze delays work to eligible windows. [AlarmManager](https://developer.android.com/reference/android/app/AlarmManager) provides wake-up alarms; allow-while-idle and exact alarms have platform permissions and quotas. Rearm alarms after reboot. If the chosen solution uses SCHEDULE_EXACT_ALARM, use the [documented grant/revoke lifecycle](https://developer.android.com/develop/background-work/services/alarms#using-exact-alarm-permission): revocation stops the app and cancels future exact alarms; on ACTION_SCHEDULE_EXACT_ALARM_PERMISSION_STATE_CHANGED recheck canScheduleExactAlarms and rebuild registration from the native scheduler state, as on boot. Preserve eligible deferred work during denial; report unavailable exact wake capability. No exact access requirement if the proven bridge does not use it. Select native host facilities based on deadline/dispatch requirements; no recurrence or missed-job computation in WorkManager. Android [Doze/App Standby](https://developer.android.com/training/monitoring-device-state/doze-standby) can restrict network access and ignore ordinary wake locks. Always available may require partial wake lock plus appropriate user-granted battery exemption; evaluate OEM and phantom process restrictions. Scheduled-only jobs use bounded wake resources and ordinary maintenance opportunities. Respect user control and retain visible service notification. Android 13+ [Active apps Stop](https://developer.android.com/develop/background-work/services/fgs/handle-user-stopping) ends the application without callbacks but leaves OS-scheduled alarms and jobs eligible. Recover the latest relevant exit evidence before initiating any continuous backend; ApplicationExitInfo.REASON_USER_REQUESTED is an investigation avenue, not proof of a unique stop classification. Persist withdrawal of continuous operation, preserve scheduled-only work and prevent a finite wake from starting the enabled server tree; distinguish permission-induced termination and ordinary process death. Exercise the documented adb shell cmd activity stop-app PACKAGE_NAME or actual system action and observe both due job execution and backend non-restoration before any UI action. Re-enable explicitly and verify recovery.

For connectivity, use existing default-network DNS synchronization and shared network namespace. Cloudflared initiates outbound QUIC/UDP or HTTP/2/TCP to port 7844 and has protocol fallback ([Cloudflare tunnel connectivity prechecks](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/troubleshoot-tunnels/connectivity-prechecks/), [run parameters](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/configure-tunnels/tunnel-run-parameters/)). Reconnect after handoff/coverage recovery. An Android-native [always-on VPN](https://developer.android.com/develop/connectivity/vpn#always-on), such as Tailscale, may transfer tunnel lifecycle to Android; it does not replace guest service lifecycle. Preserve the existing authenticated transport by default.

### Reuse survey and evidence requirement

| Candidate | What it already owns | Limitation to verify |
|---|---|---|
| Current Omalauncher plus fcron/s6 | Native scheduling and supervision; no fork for configuration alone | Android process restoration and eligible wake/Doze behavior must actually pass. |
| Existing systemd-compatible dependency | Familiar unified units/commands | Full required timer + service behavior under PRoot, not a command shim. |
| [Termux:Boot](https://github.com/termux/termux-boot) and [termux-services](https://github.com/termux/termux-services) | Boot scripts, wake locks, SSH and runit | Separate app sandbox; investigate reusable lifecycle pattern, not a replacement guest. |
| [ServerBox](https://github.com/madeye/ServerBox) | PRoot server, screen-off wake/Wi-Fi locks, boot, restart, guest autostart hooks | GPLv3 UserLAnd derivative, separate rootfs; inspect code/license and actual cellular behavior. |
| Android always-on VPN | OS-managed tunnel | Does not restore guest SSH. |
| External Android automation | OS scheduling and actions | No established stock headless entry into private Omalauncher guest. |
| Minimal upstream lifecycle extension | Existing Omalauncher FGS/PRoot/rootfs | Necessary only if no existing no-fork route passes all acceptance. |

Inspect actual dependency source/version and demonstrate compatibility before selecting it. A systemd emulation layer, new timer DSL, extra app-owned job database, independent cron-utils recurrence layer or per-daemon lifecycle mechanism is outside scope. The existing fcron+s6 path is the fallback **only if it actually meets the required behavior**. If the integration fails, repair at the established scheduler/host boundary; do not silently weaken timer or service semantics.

## Acceptance evidence and traceability

All cases are end-to-end on the actual phone, with remote SSH from the established mesh. Device idle, charging, screen and connectivity state must be recorded; verify authenticated remote execution rather than only observing a PID or notification. Test screen-off/deep idle separately from actual process death. Exercise both normal interactive use and background mode; validate existing installation and update using the project's normal build/install path without deleting app data. Preserve logs and device state evidence at issue #1. Keep credentials private.

| Evidence case | Requirement / story |
|---|---|
| Native scheduler syntax and actual script execution; calendar catch-up; native boot/resume options; enable/disable and edits; no duplicate dispatch; clock/time-zone and restarts | FR-002–005,014; US2.1–5, US3.8; SC-001,004 |
| Remote key-authenticated shell and PTY while display locked for several hours; cellular-only; handoff; UDP fallback where applicable; full outage recovery | FR-001,010–012; US1.1–2; SC-002 |
| Kill daemon, supervisor, ordinary Android process separately; destroy activity; reboot/unlock; APK update; preserve rootfs/keys/configs; independently defined service with native status/restart/disable/re-enable across restarts | FR-006–009,013; US1.3–7; SC-003 |
| Normal sleep between jobs, bounded job wake locks, explicit continuous availability and battery-policy evidence, no screen wake | FR-010,016; US2.6, US3.1,3,5; SC-005 |
| Explicit in-app stop dominates boot, alarm and sticky recovery; Active apps Stop with outstanding wake permits scheduled jobs but no continuous SSH/tunnel; explicit re-enable; ordinary process death still recovers; opt-out; Linux absent; user config preserved | FR-008,009,013,014; US3.1–7; SC-006 |
| Actual reuse comparison and proof of compatibility; minimal Android adapter; no duplicated ownership; both flavors and existing installation | FR-014–016; SC-007 |

This specification records the full design intent. It does not assert that the chosen dependency, Android lifecycle or on-device feature has already passed implementation acceptance. Independent review of the specification is a separate gate in the existing native run.
