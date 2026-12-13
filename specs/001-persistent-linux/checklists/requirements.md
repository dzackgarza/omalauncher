# Requirements checklist: systemd-compatible revision

- [x] All FR-001–016 and SC-001–007 retained; prior fcron-specific choice superseded, original acceptance not reduced.
- [x] Literal standard unit syntax and command workflow; exact cumulative profiles M0–M7, M4 development followed by T007 physical release gate, optional later roadmap and explicit non-goals. Basic guest-accessible service/job logs and exit results are mandatory in the core profile.
- [x] Actual existing PRoot evaluator evidence, source-pinned initd and s6 comparison, parser reuse, strict unsupported-feature behavior.
- [x] One unit/timer authority; native enablement/activation distinction; pinned real systemd v262.2 source, actual upstream tests, exact executable parity cases and explicit negative/host domains in the normative conformance contract.
- [x] Durable calendar state, active vs inactive recovery, non-overlap, explicit stop, wake class and permission recovery; explicit stop-evidence feasibility and active-dispatch noninterference obligations and tests.
- [x] Same-rootfs authenticated SSH/PTY, daemon/manager/app recovery, boot/update, cellular/outage, actual deep idle and measured battery acceptance retained.
- [x] Reversible migration and previous test-fixture reconciliation; no deletion of user files or concurrent duplicate supervision.
- [x] Native/local host/migration acceptance precedes representative ARM64/Android execution at T011; physical qualification remains T007. Independent analysis of f43f163 in fa5d6112 confirmed coverage without identifying a development-environment dependency conflict. Its other findings require independent repair verification.
- [x] Independent design and specification review of the development-boundary revision returned accepted and aligned_replan in fa5d6112; prior conformance and lifecycle evidence retained in c40b4f09 and affd374d.
- [ ] Native delivery verified.

Implementation and release acceptance remain distinct; existing lifecycle and selected-manager evidence is retained, and unchecked implementation tasks require their actual executable development evidence.
