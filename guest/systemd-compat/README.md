# Standalone guest manager

Build with `scripts/build-systemd-compat.sh arm64 /tmp/oma-initd`. Run the foreground binary as the real guest UID with separate stdin, stdout and stderr.

```
/usr/local/libexec/oma-initd --mode=finite --boot-id=123
```

Use the Android boot count as the stable boot ID. Supply the durable explicit-stop activation counter with --activation-id; active timer intent is recovered only for matching boot and activation identities. Use `--mode=continuous` to also start enabled multi-user services. Link the same executable as `/usr/local/bin/systemctl`. The client connects to `/run/oma-initd/control`. Set OMA_ROOT to an absolute private fixture directory in both processes for tests. This redirects files only. Payloads run as the caller on the real filesystem.

## Host protocol v1

Read newline-delimited UTF-8 JSON on stdout. Stderr carries diagnostics. The initial event follows startup reconciliation. Each change and each accepted request emits a complete snapshot. Keep stdin open for control. The private Unix socket also accepts a subscription line `{"v":1,"action":"subscribe"}` and the same control messages.

```json
{"v":1,"generation":"024e68f4418b4312a08d3b52ad099997","revision":1,"mode":"finite","deferredUsec":1797000000123456,"wakeUsec":null,"pending":0,"ack":0}
```

Bind to the first generation of the owned process. Accept only that generation and strictly increasing revisions. Deadlines are signed 64-bit Unix microseconds or null. Standalone mode rejects WakeSystem=yes; the internal Android launch flag --host-wake admits it and publishes the wake deadline independently. The host reports permission restrictions and preserves deferred execution. Pending counts outstanding timer service jobs including retries and stop processing. Continuous daemons and retained exited services contribute zero.

Send one line to stdin or the subscribed socket. Use the received generation and increasing positive request IDs per connection.

```json
{"v":1,"generation":"024e68f4418b4312a08d3b52ad099997","id":1,"action":"reconcile"}
```

Wait for ack equal to the request ID, then pending zero in that or a later snapshot. Unsolicited snapshots carry ack zero. Reconcile checks current deadlines. Use action `clock` on time or zone change, `cancel` to interrupt outstanding finite jobs, or `mode` with field `"mode":"continuous"` or `"mode":"finite"`. Downgrade stops automatically restored continuous services; independently started services and timer activations remain owned by their native service transactions. Use `sleep` to exit while retaining active timer intent for same-boot recovery. Use `shutdown` or SIGTERM for explicit Stop and wait for exit. Both stop owned processes. Use a fresh boot ID after reboot. In host-owned mode, loss of the control connection stops owned processes and retains active timer intent; it is not evidence that an interrupted command succeeded.

## Provenance

Scoped MIT derivative of [EdwardLab/initd](https://github.com/EdwardLab/initd/tree/a19238fd4399d5aee2a98c6080801547ce835d49). See LICENSE. Inspect service logs with `tail /var/log/oma-initd/NAME.service.log` or `systemctl status NAME.service`.

## Install into an existing guest

The binary uses the installed Arch systemd 262.2-1 shared library for exact parsing/evaluation. It deliberately fails if that pinned ABI is absent. The Android app detects the binary at `/usr/local/libexec/oma-initd`; without it, the existing s6 backend remains available.

Build for arm64, transfer the binary and `install.sh` to the real-UID guest, and run the installer with the executable path. Do this before switching to the updated Android APK, or while Linux is explicitly stopped using an independent device connection. The script creates standard `omalauncher-NAME.service` units whose ExecStart points to the original executable s6 run file, retaining the working directory and disabled state. It refuses path collisions and unsupported s6 finish/log/readiness features instead of overwriting configuration. It leaves the native systemctl, original s6 scripts and credentials untouched. Keep the list of created files, the old signed APK and a working independent ADB connection during cutover. For rollback, stop Linux and run install.sh --rollback. It verifies the ownership manifest and rejects changed files before removing the installation. Keep the old signed APK and native s6 service definitions; restart the old owner only after the new manager has stopped.

Use ordinary `systemctl enable --now example.timer`, `systemctl list-timers --all` and `systemctl status example.service`. Enable Scheduled or Always in Linux settings for Android background dispatch; exact WakeSystem timers require platform alarm access. Unit directives outside the admitted profile are rejected, not ignored.

Run the same literal fixtures with `acceptance/parity.sh reference` in an isolated systemd 262.2 container and `acceptance/parity.sh candidate /path/to/oma-initd` under an unprivileged UID. Compare stdout with diff. The reference-only smoke is also retained in the feature acceptance directory. The test suite uses the exact pinned upstream calendar corpus.

Run `acceptance/compare.sh /path/to/oma-initd /path/to/candidate-runner /path/to/reference-vm-runner`. The candidate runner supplies the exact evaluator and tzdata and exposes the absolute fixture path and its own sibling artifact directories unchanged inside the sandbox. The reference runner executes inside a real isolated systemd 262.2-1-arch manager through an authenticated control route and exposes those same paths read-only. The comparison asserts 46 recorded observations from actual reference execution and compares the same absolute fixture against the candidate. Missing runner inputs or artifact visibility fail explicitly. The clock/suspend fixture `acceptance/clock-suspend.sh reference` and `acceptance/clock-suspend.sh candidate BINARY` require a disposable VM booted with the oma_reference_vm kernel command-line marker. It changes only the isolated VM clock and exercises actual suspend. The standalone manager uses a CLOCK_REALTIME absolute timerfd and receives time-zone change events through inotify; Android also delivers clock/zone changes through its host protocol. Service processes inherit systemd's default ignored SIGPIPE, while the explicit env --default-signal=PIPE fixture exercises clean signal termination.
