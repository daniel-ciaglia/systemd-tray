<!--
SYNC IMPACT REPORT
==================
Version change: (none) → 1.0.0  (initial adoption)
Modified principles: N/A — first ratification
Added sections:
  - Core Principles (5 principles)
  - Technical Decision Governance
  - Governance
Removed sections: N/A
Templates requiring updates:
  - .specify/templates/plan-template.md  ✅ Constitution Check section aligned
  - .specify/templates/spec-template.md  ✅ No mandatory section conflicts
  - .specify/templates/tasks-template.md ✅ Task categories (tests, docs) aligned
  - .claude/commands/*.md                ✅ No outdated agent-specific references found
Follow-up TODOs:
  - TODO(RATIFICATION_DATE): Confirm the exact date stakeholders formally adopted
    this constitution; currently set to first-write date 2026-03-15.
-->

# systemd-tray Constitution

## Core Principles

### I. Code Quality

Every change to the codebase MUST meet the following non-negotiable standards:

- Code MUST be readable: names are self-explanatory, functions do one thing, and
  abstractions earn their existence by reducing real duplication (not hypothetical).
- Complexity MUST be justified: each architectural pattern, abstraction layer, or
  third-party dependency requires an explicit rationale documented in the relevant
  plan or PR description.
- Code MUST be reviewed before merge: no self-merges; at minimum one peer review
  focusing on correctness, readability, and adherence to this constitution.
- Dead code, commented-out blocks, and unused imports MUST be removed before merge.
- Linting and formatting gates MUST pass in CI; suppressions require inline comments
  explaining the specific reason.

**Rationale**: Maintainability compounds over time. Consistent quality prevents
technical debt from silently blocking future features.

### II. Testing Standards (NON-NEGOTIABLE)

- Every new feature or bug fix MUST include a corresponding test (unit, integration,
  or contract — whichever best covers the behaviour).
- Tests MUST be written before implementation when following the TDD cycle; the
  Red-Green-Refactor discipline is the default workflow.
- Tests MUST fail for the right reason before implementation begins — a test that
  passes without implementation is invalid.
- Integration tests MUST exercise real dependencies (no mocking the database or
  system bus calls) to prevent mock/production divergence.
- The test suite MUST pass in full before any branch is merged to `main`.
- Test coverage MUST not regress: a PR that deletes tests without replacing them
  requires explicit sign-off and a documented rationale.

**Rationale**: Tests are the primary mechanism for validating behaviour and
preventing regressions. Mocked tests that pass while production fails represent
a systemic risk.

### III. User Experience Consistency

- All UI interactions MUST follow an established, documented interaction model
  (icon states, menu structure, notification patterns) defined in the feature spec.
- Behaviour MUST be predictable: identical inputs in identical states MUST produce
  identical outputs.
- Error states MUST be surfaced visibly and clearly — the user MUST never be left
  with a silently broken tray icon or ambiguous state indicator.
- New visual elements or interaction patterns MUST be reviewed against the existing
  design language before implementation; deviations require explicit approval.
- Accessibility requirements (keyboard navigation, screen reader labels, contrast
  ratios) MUST be considered in every UI change.

**Rationale**: A system-tray application is ambient and persistent. Inconsistency
erodes trust and forces users to compensate for unpredictable software behaviour.

### IV. Performance Requirements

- The application MUST have no perceptible startup delay (target: tray icon visible
  within 500 ms of session login on reference hardware).
- Idle CPU usage MUST remain below 0.5% on a single core when no systemd events
  are in flight.
- Memory footprint MUST not exceed 50 MB RSS during normal operation.
- Any operation that polls or queries systemd MUST use event-driven APIs (D-Bus
  signals / systemd sd-event) rather than busy-wait loops.
- Performance-sensitive paths MUST be profiled before and after significant changes;
  results MUST be included in the PR description.

**Rationale**: As a persistent background application, resource misuse directly
degrades the user's system. Performance requirements are first-class constraints,
not post-launch polish.

### V. Documentation Synchronization (NON-NEGOTIABLE)

- Every code change MUST be reflected in documentation before the corresponding
  PR is merged. This is a hard gate, not a best-effort guideline.
- Documentation includes: README.md, inline code comments for public APIs, any
  relevant spec or plan files under `specs/`, and quickstart guides.
- A PR that changes observable behaviour without updating documentation MUST be
  rejected during review.
- Documentation MUST be accurate: if a documented behaviour no longer matches the
  code, the documentation MUST be corrected in the same PR that changes the code.
- Architectural decisions that affect future contributors MUST be captured in the
  relevant plan or ADR file, not only in commit messages.

**Rationale**: Code without documentation transfers hidden knowledge debt to every
future contributor. Synchronization at merge time is far cheaper than reconstruction
after the fact.

## Technical Decision Governance

These rules translate principles into concrete decision gates:

- **Constitution Check** (mandatory in every plan): Before beginning Phase 0
  research on any feature, the plan MUST include a Constitution Check section
  verifying that the proposed approach does not violate any principle. The check
  MUST be repeated after Phase 1 design.
- **Complexity Justification**: Any violation of the Code Quality or Performance
  principles MUST be documented in the Complexity Tracking table of the plan with
  a specific reason and a description of the simpler alternative that was rejected.
- **Documentation Gate**: CI MUST include a documentation-freshness check or, where
  automated checking is not feasible, the PR template MUST include an explicit
  documentation checkbox that reviewers are required to verify.
- **Test Gate**: CI MUST run the full test suite on every PR; failures block merge
  with no exceptions except explicit release-freeze overrides approved by the
  maintainer.
- **Performance Budget**: Any change to a hot path (startup, event handling, menu
  rendering) MUST include before/after profiling results in the PR description.

## Governance

This constitution supersedes all informal practices, README guidelines, and prior
verbal agreements regarding how the project is developed.

**Amendment procedure**:

1. Propose the amendment in a PR modifying this file.
2. Summarise: what changes, why, and which existing features or workflows are
   affected.
3. At least one maintainer review and approval is required.
4. Update `LAST_AMENDED_DATE` and increment `CONSTITUTION_VERSION` following the
   semantic versioning policy below.
5. Propagate changes to any dependent template files listed in the Sync Impact
   Report appended to the amended constitution.

**Versioning policy**:

- **MAJOR**: Removal or incompatible redefinition of an existing principle.
- **MINOR**: New principle added or existing principle materially expanded.
- **PATCH**: Clarifications, wording improvements, or non-semantic refinements.

**Compliance review**:

- Constitution Check MUST appear in every `plan.md` before work begins.
- Code reviewers are responsible for verifying compliance during PR review.
- Any observed deviation that cannot be justified via the Complexity Tracking
  table MUST block merge until resolved or the constitution is formally amended.
- A lightweight compliance audit SHOULD be performed at the start of each
  development cycle to identify drift between the codebase and these principles.

**Version**: 1.0.0 | **Ratified**: 2026-03-15 | **Last Amended**: 2026-03-15
