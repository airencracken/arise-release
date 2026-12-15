# Arise release automation

This repository owns cross-repository release orchestration for
[Arise](https://github.com/airencracken/arise), its Gentoo overlay, and the
immutable packaging-assets repository.

```sh
go run ./cmd/arise-release prepare 0.0.38
go run ./cmd/arise-release verify 0.0.38
go run ./cmd/arise-release publish 0.0.38
```

By default the tool expects sibling `arise` and `arise-overlay` repositories.
Override them with `--arise` and `--overlay`. State is stored atomically in
`.release/arise-VERSION.json`; every later stage verifies clean repository
contents, pinned commits, and both artifact digests. Push the committed source
to a branch before verification so GitHub can serve its pinned source archive.

`prepare` requires a clean, committed source version bump and creates both the
vendor artifact and the reproducible static `linux-amd64` binary bundle with an
embedded provenance manifest. Install Texinfo on the release host to
build the offline Info manual. The binary package ships it precompiled. `verify` runs static, correctness, vet, race,
benchmark, and reproducible offline gates. It renders and validates the overlay
in a private copy, retains one previous fallback version, and creates a pinned
commit on `release/arise-VERSION` without changing the caller's overlay checkout.
Local vendor and binary assets are used during validation; no GitHub release
needs to exist yet.

`publish` requires these gates before any release publication, then pushes the
pinned source/tag atomically, reconciles existing releases and immutable assets,
and pushes the already validated overlay commit. Identical existing tags and
assets are accepted on retry; conflicting identities stop publication. Network
and authentication errors are reported rather than treated as missing releases.
Existing drafts become public after both assets have been reconciled and before
the overlay push.
The ledger records the overlay commit before its push, so an interrupted push
can resume. Calling publish again after completion is harmless.

Overlay verification uses Bubblewrap with unprivileged user namespaces to
install the binary ebuild into a private offline image. It also runs `make test-live-phase-contract`, which requires
the EAPI 7/8/9 Portage comparisons and real completion QA regression without
silently skipping missing reference prerequisites.
It then runs `make test-live-self-host` in the pinned source
tree with `ARISE_SELF_EBUILD` and `ARISE_SELF_DISTFILES` pointing at the staged
source ebuild and verified archives. Arise must build and install itself into a
disposable root through its own rebuild driver before publication is allowed.
The ledger records this gate independently. Older prepared ledgers without
that evidence must be verified again; already completed releases remain
idempotent publication retries.

The final live-system install is deliberately outside this tool.

## PMS release policy

0.0.69 is available for fixes and conformance work. Publication of 0.0.70
and subsequent releases is blocked until the full PMS audit for EAPIs
7, 8 and 9 is complete. Preparation and verification can still run.
Replace the hold with the reviewed conformance suite when the
[Arise criteria](https://github.com/airencracken/arise/blob/master/docs/compatibility/PMS.md)
are met. A previously verified ledger cannot bypass the hold.
