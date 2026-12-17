# Changelog

## Unreleased

- Bind PMS, interoperability and recovery results to the exact build and replay
  the audit before publication. Require two fresh guest runs during verification.
- Build the Info manual into the static bundle, check binary installation in
  an offline namespace and support archive builds without Git metadata.

## v0.1.2

- Uses GitHub CLI's boolean-flag syntax for draft publication and checks that
  command contract in the publication fixture.

## v0.1.1

- Publishes prepared GitHub drafts only after their immutable assets match,
  before pushing overlay entries that reference their download URLs.

## v0.1.0

- Validates the overlay before publication and retains its committed identity.
- Verifies clean source and overlay contents at each stage and rechecks source
  and artifact identities after validation.
- Resumes matching tags, rendered ebuilds, release objects, assets, and overlay
  pushes without replacing immutable content.
- Uses isolated staging and distfile directories, validates local unpublished
  vendor/binary bundles, and keeps one previous overlay fallback release.
- Propagates Go test failures from the embedded source ebuild template.
