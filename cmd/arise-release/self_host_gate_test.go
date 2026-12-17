package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	rel "github.com/airencracken/arise-release/internal/release"
)

func TestOverlayVerificationRequiresAriseSelfHost(t *testing.T) {
	for _, scenario := range []struct {
		name                                 string
		phaseStatus, selfStatus, imageStatus int
	}{{"pass", 0, 0, 0}, {"phase contract fails", 17, 0, 0}, {"self host fails", 0, 23, 0}, {"binary install fails", 0, 0, 19}} {
		t.Run(scenario.name, func(t *testing.T) {
			status := scenario.selfStatus
			base := t.TempDir()
			cfg := config{version: "0.0.49", arise: filepath.Join(base, "source with spaces"), overlay: filepath.Join(base, "overlay with spaces")}
			fake := filepath.Join(base, "commands")
			for _, directory := range []string{filepath.Join(cfg.arise, "dist"), filepath.Join(cfg.overlay, "sys-apps/arise"), fake} {
				if err := os.MkdirAll(directory, 0755); err != nil {
					t.Fatal(err)
				}
			}
			for _, path := range []string{filepath.Join(cfg.arise, "dist/arise-0.0.49-vendor.tar.xz"), filepath.Join(cfg.arise, "dist/arise-bin-0.0.49-linux-amd64.tar.xz"), filepath.Join(cfg.overlay, "sys-apps/arise/arise-0.0.49.ebuild")} {
				if err := os.WriteFile(path, []byte("fixture"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			for name, script := range map[string]string{
				"ebuild": `#!/bin/bash
if [[ $* == *" compile test" ]]; then
	[[ -d $PORTAGE_TMPDIR ]] || exit 50
	touch "$PORTAGE_TMPDIR/finished-build" || exit 51
	printf '%s' "$PORTAGE_TMPDIR" > "$PORTAGE_BUILD_LOG" || exit 52
fi
exit 0
`,
				"bwrap": `#!/bin/bash
[[ " $* " == *" --unshare-all "* && ${!#} == install ]] || exit 61
exit "${IMAGE_STATUS:-0}"
`,
				"egencache": "#!/bin/bash\nexit 0\n",
				"make": `#!/bin/bash
[[ $1 == check ]] && exit 0
if [[ $1 == test-live-phase-contract ]]; then
	[[ -s $PORTAGE_BUILD_LOG && ! -e $(cat "$PORTAGE_BUILD_LOG")/finished-build ]] || exit 53
	exit "$PHASE_GATE_STATUS"
fi
[[ $1 == test-live-self-host ]] || exit 61
[[ -f $ARISE_SELF_EBUILD && -f $ARISE_SELF_DISTFILES/arise-0.0.49-vendor.tar.xz ]] || exit 62
printf '%s\n%s\n' "$PWD" "$ARISE_SELF_EBUILD" > "$SELF_GATE_LOG"
exit "$SELF_GATE_STATUS"
`,
			} {
				if err := os.WriteFile(filepath.Join(fake, name), []byte(script), 0755); err != nil {
					t.Fatal(err)
				}
			}
			log := filepath.Join(base, "self-host.log")
			t.Setenv("PATH", fake+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("SELF_GATE_LOG", log)
			t.Setenv("PORTAGE_BUILD_LOG", filepath.Join(base, "portage.log"))
			t.Setenv("SELF_GATE_STATUS", strconv.Itoa(status))
			t.Setenv("PHASE_GATE_STATUS", strconv.Itoa(scenario.phaseStatus))
			t.Setenv("IMAGE_STATUS", strconv.Itoa(scenario.imageStatus))
			err := validateOverlay(cfg)
			if scenario.imageStatus != 0 {
				if err == nil || !strings.Contains(err.Error(), "bwrap") || !strings.Contains(err.Error(), "exit status 19") {
					t.Fatalf("binary installation failure ignored: %v", err)
				}
				if _, err := os.Stat(log); !os.IsNotExist(err) {
					t.Fatal("self-host ran after binary install failed")
				}
				return
			}
			if scenario.phaseStatus != 0 {
				if err == nil || !strings.Contains(err.Error(), "make test-live-phase-contract") {
					t.Fatalf("failed phase contract did not stop verification: %v", err)
				}
				if _, err := os.Stat(log); !os.IsNotExist(err) {
					t.Fatal("self-host ran after the phase contract failed")
				}
				return
			}
			if (err == nil) != (status == 0) {
				t.Fatalf("self-host status %d: verification error = %v", status, err)
			}
			data, readErr := os.ReadFile(log)
			if readErr != nil || string(data) != cfg.arise+"\n"+filepath.Join(cfg.overlay, "sys-apps/arise/arise-0.0.49.ebuild")+"\n" {
				t.Fatalf("self-host used wrong source/ebuild or did not run: %q, %v", data, readErr)
			}
			if err != nil && !strings.Contains(err.Error(), "make test-live-self-host") {
				t.Fatalf("self-host failure lost context: %v", err)
			}
		})
	}
}

func TestPreparedLedgerWithoutSelfHostCannotPublish(t *testing.T) {
	cfg, ledger := auditReleaseFixture(t)
	ledger = stageReleaseFixture(t, cfg, ledger)
	ledger.SelfHostVerified = false
	if err := rel.Save(cfg.state, ledger); err != nil {
		t.Fatal(err)
	}
	fake := t.TempDir()
	for name, script := range map[string]string{
		"ebuild": "#!/bin/bash\nexit 0\n",
		"bwrap": `#!/bin/bash
[[ " $* " == *" --unshare-all "* && ${!#} == install ]] || exit 61
exit "${IMAGE_STATUS:-0}"
`,
		"egencache": "#!/bin/bash\nexit 0\n",
		"make":      "#!/bin/bash\n[[ $1 == check || $1 == test-live-phase-contract ]] && exit 0\n[[ $1 == test-live-self-host ]] && exit 23\nexit 61\n",
	} {
		if err := os.WriteFile(filepath.Join(fake, name), []byte(script), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", fake+string(os.PathListSeparator)+os.Getenv("PATH"))
	err := publish(cfg)
	if err == nil || !strings.Contains(err.Error(), "make test-live-self-host") {
		t.Fatalf("prepared ledger bypassed failed self-host gate: %v", err)
	}
	if _, err := output(cfg.arise, "git", "rev-parse", "--verify", "refs/tags/v"+cfg.version); err == nil {
		t.Fatal("source was tagged before self-host verification")
	}
}
