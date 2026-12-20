# ADR-0011: Naming and tagging releases

- **Status:** accepted
- **Date:** 2026-12-20
- **Deciders:** project owner

## Decision
- Every release gets a number, a short name and a Git tag when it is made, never afterwards. Example: `v0.1.0`, "First Live Poll".
- The number is major.minor.patch. Before the public release it starts with 0: a finished step raises the middle number, a fix raises the last one. `v1.0.0` is the first public release.
- A release is tagged only after every check, including the container build, has passed for that commit.
- `CHANGELOG.md` says what changed in plain words. The app reports the same number as the tag, and the checks fail if they differ.
- A published tag is never moved or reused. A mistake is fixed with a new release.
