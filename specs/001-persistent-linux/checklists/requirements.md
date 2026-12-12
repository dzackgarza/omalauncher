# Requirements checklist: systemd-compatible revision

- [x] All FR-001–016 and SC-001–007 retained; prior fcron-specific choice superseded, original acceptance not reduced.
- [x] Literal standard unit syntax and command workflow; exact cumulative profiles M0–M7, initial M4 release gate, optional later roadmap and explicit non-goals. Basic guest-accessible service/job logs and exit results are mandatory in the core profile.
- [x] Actual existing PRoot evaluator evidence, source-pinned initd and s6 comparison, parser reuse, strict unsupported-feature behavior.
- [x] One unit/timer authority; native enablement/activation distinction; real systemd reference differential tests.
- [x] Durable calendar state, active vs inactive recovery, non-overlap, explicit stop, wake class and permission recovery; explicit stop-evidence feasibility and active-dispatch noninterference obligations and tests.
- [x] Same-rootfs authenticated SSH/PTY, daemon/manager/app recovery, boot/update, cellular/outage, actual deep idle and measured battery acceptance retained.
- [x] Reversible migration and previous test-fixture reconciliation; no deletion of user files or concurrent duplicate supervision.
- [x] Plan, contract, data model, task IDs and milestones correspond to the specification and original issue.
- [x] Independent design, specification and cross-artifact coherence reviews accepted after PD-01/02 and SR-01/02 corrections, run affd374d.
- [ ] Native delivery verified.

All implementation acceptance remains open beyond the published original lifecycle evidence.
