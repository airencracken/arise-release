# Arise release automation

This repository owns cross-repository release orchestration for
[Arise](https://github.com/airencracken/arise), its Gentoo overlay, and the
immutable packaging-assets repository.

```sh
go run ./cmd/arise-release prepare 0.1.0
go run ./cmd/arise-release verify 0.1.0
go run ./cmd/arise-release publish 0.1.0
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

For versions starting at 0.0.68, `verify` requires two absolute paths.

- `ARISE_PMS_SPEC_DIR` contains `pms7.html`, `pms8.html` and `pms9.html`.
  The [review](https://github.com/airencracken/arise/blob/master/docs/compatibility/PMS_REVIEW.md#before-claiming-compliance)
  pins all three SHA-256 values.
- `ARISE_PMS_GUEST_RUNNER` is the executable that boots your isolated
  guests. It receives the probe name and the absolute path to a static
  test executable built from the clean release checkout. For `ownership`,
  run the merge binary with `-test.v -test.run '^TestPMSGuest'` in an
  enforcing SELinux guest and print `SELinux enforcing 1` after checking
  enforcement. For `userpriv`, run the rebuild binary as root with
  `-test.v -test.run '^TestPMSGuest(Userpriv|PhaseAccess)$'` in a Gentoo
  guest with the portage account, runuser and sandbox. Write the verbose
  test log to stdout, diagnostics to stderr, and fail on guest errors.
  See [guest setup](https://github.com/airencracken/arise/blob/master/docs/compatibility/PMS.md#check-installed-files).

The publisher captures a fresh race-enabled run of all packages. The
source checkout supplies the three manifests, the prose inventory, the
audit code and the Gentooling version. A failed or missing mandatory test,
a skipped prerequisite or a table mismatch blocks publication.

Keep the private `.pms-<digest>` directory beside the ledger. The digest
covers the source commit, version, overlay base, both artifacts, the
specifications, both guest logs and the Go events. After the host checks
pass, a packaging retry can replay that evidence. `publish` checks the
digest and repeats the full audit and table comparison before creating
a tag. An old verified ledger alone cannot authorize a new version.
