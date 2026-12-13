# Revised implementation requirements

- [x] Prior shipped lifecycle implementation and source evidence retained.
- [x] fcron-specific uncommitted path superseded; no second active timer backend authorized.
- [x] Standard systemd syntax and bounded milestone profiles established.
- [x] Explicit source/dependency selection and differential reference tests required.
- [x] Real target, exact host/guest lifecycle and reversible migration obligations retained.
- [x] M0 selected dependency, package and reference fixture executed (73dafd7; research.md and T008; no M1–M4 acceptance implied).
- [ ] M1–M3 native compatibility verified.
- [ ] M4 T009 host adapter passes local real-manager protocol/JVM checks, source/API stop-evidence feasibility, APK and OS regression-fixture build; no running Android target required.
- [ ] M4 T010 executable migration and rollback pass disposable legacy-layout Linux tests with actual services.
- [ ] M4 T011 actual representative ARM64/PRoot and Android callback/lifecycle integration, migration/rollback, reusable acceptance harness, both build flavors and full existing CI pass without requiring the production phone.
- [ ] T007 physical release qualification passes all original device, migration/rollback and SC/W obligations on the completed candidate; no skipped or unavailable required case counted as pass.
- [x] M5–M7 retained as conditional roadmap, not active acceptance obligations.

These are separate acceptance gates. T007 is the only production-phone-dependent unit. Neither earlier development acceptance nor the historical M0 evidence certifies physical release.
