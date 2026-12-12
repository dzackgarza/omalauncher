# Omalauncher Constitution

## Core Principles

### I. Preserve Existing Installations

The existing user-controlled Arch rootfs, launcher data, configuration and credentials remain the user's data. Apply the existing rootfs step, managed-file and versioned-data contracts in AGENTS.md and docs/ARCHITECTURE.md when an authorized feature changes those surfaces. Do not delete an installation, overwrite user-owned configuration, or require reinstalling the app to deliver a feature.

### II. Reuse the Existing Runtime and Established Tools

Android owns its application lifecycle and power policy; the app owns the PRoot guest integration. Reuse existing application components and mature external implementations for standard operating-system behavior. Do not implement a new general-purpose mechanism when an established dependency provides the required behavior. Preserve the public interfaces that the assignment requires.

### III. Keep the Two Build Flavors Coherent

The manifest governs available permissions. The FOSS-only manifest declares permissions disallowed in the Play build; the Play permission allowlist must match its merged manifest. Code checks permission declarations rather than the flavor. OWL and its language version remain the same across both builds. Any new visible UI text follows the existing localized resource contract.

### IV. Verify the Requested Behavior

New behavior receives appropriate tests and existing build/CI checks as prescribed in AGENTS.md. Test the actual caller-visible outcome, including the relevant runtime and device conditions for Android lifecycle features. Do not claim physical-device acceptance from unit tests or configuration alone. Preserve the installed guest during device testing and choose the correct target device.

### V. Keep Changes Within the Authorized Work

Use the shared native Spec Kit workflow for substantive work. Keep the feature specification and acceptance aligned with the owning request and repository rules, obtain the required independent reviews, and use workflow-owned Git checkpoints. Do not broaden a specification-only assignment into implementation. Preserve unrelated changes.

## Additional Constraints

AGENTS.md and docs/ARCHITECTURE.md describe the existing source layout, build, update, permission, UI localization, comments and test conventions. These requirements are not replaced by this constitution. The owning issue and its reviewed feature specification define feature-specific behavior and acceptance.

## Development Workflow

Use the installed shared owner-sdd workflow for software work. Native Spec Kit project infrastructure and feature artifacts reside in this repository; machine-local feature pointers and private run records are not published. Execute the review, verification and delivery stages selected by the workflow. Do not replace evidence of a completed stage with an assertion.

## Governance

This initial constitution records existing project and owner constraints for Spec Kit; it adds no independent product requirements. Explicit owner authorization governs changes to behavior, and the existing repository rules remain binding where unchanged. Amendments must reflect actual authorized changes and keep affected specifications and acceptance criteria coherent.

**Version**: 1.0.0 | **Ratified**: 2026-12-12 | **Last Amended**: 2026-12-12
