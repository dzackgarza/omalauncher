# Data model

- Existing Linux install: Bootstrap's installed journal and rootfs. No automatic installation/removal by boot, job or service entry points.
- Host policy: persisted enum Off, Scheduled jobs, Always available; default Off; existing linux_stopped preference dominates. Only Android host policy is persisted by the app. Last relevant exit evidence is consumed once to avoid repeatedly treating an old stop as current. User-controlled service definitions and crontabs are unchanged.
- Native schedule: fcron spool, native queue head/epoch deadline, active/queued jobs; no per-job Kotlin objects. A derived host dispatch contains only the next epoch and OS job identity.
- Runtime: one shared prepared guest per app process; interactive readiness stays distinct from headless readiness. Native s6 supervisor process and native fcron process are owned by their respective existing lifecycle adapters.
- Effective status: observable permission/power, native process readiness/failure, explicit stop. Do not report network/SSH as verified merely because a notification exists.
