package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	rel "github.com/airencracken/arise-release/internal/release"
)

func TestPublicationRejectsStalePMS(t *testing.T) {
	cfg, l := auditReleaseFixture(t)
	cfg.version, l.Version = "0.1.0", "0.1.0"
	l.OverlayValidated, l.SelfHostVerified, l.Verified = true, true, true
	if err := checkPMS(cfg, l); err == nil || !strings.Contains(err.Error(), "PMS") {
		t.Fatalf("old verified ledger accepted: %v", err)
	}
	dir := t.TempDir()
	for _, f := range evidenceFiles {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(f), 0600); err != nil {
			t.Fatal(err)
		}
	}
	digest, err := evidenceDigest(dir, l)
	if err != nil {
		t.Fatal(err)
	}
	l.PMSDigest = digest
	if err := os.Rename(dir, cfg.state+".pms-"+digest); err != nil {
		t.Fatal(err)
	}
	dir = cfg.state + ".pms-" + digest
	for _, k := range []string{"source", "version", "vendor", "binary", "overlay"} {
		other := l
		switch k {
		case "source":
			other.SourceCommit += "1"
		case "version":
			other.Version = "0.1.1"
		case "vendor":
			other.ArtifactSHA256 += "a"
		case "binary":
			other.BinarySHA256 += "b"
		case "overlay":
			other.OverlayBase += "c"
		}
		if err := checkPMS(cfg, other); err == nil || !strings.Contains(err.Error(), "identity") {
			t.Errorf("changed %s: %v", k, err)
		}
	}
	for _, name := range evidenceFiles {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := checkPMS(cfg, l); err == nil || !strings.Contains(err.Error(), "identity") {
			t.Errorf("changed %s: %v", name, err)
		}
		if err := os.WriteFile(path, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Matching digests alone cannot authorize publication. Replay is mandatory.
	if err := checkPMS(cfg, l); err == nil || !strings.Contains(err.Error(), "pms_audit.py") {
		t.Errorf("invalid audit: %v", err)
	}
}

func TestPMSProofRequiresBothGuestsAndTableReplay(t *testing.T) {
	cfg, initial := auditReleaseFixture(t)
	cfg.version, initial.Version = "0.1.0", "0.1.0"
	initial.Verified = false
	if err := rel.Save(cfg.state, initial); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(t.TempDir(), "inputs with spaces")
	if err := os.Mkdir(base, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pms7.html", "pms8.html", "pms9.html"} {
		if err := os.WriteFile(filepath.Join(base, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for name, script := range map[string]string{
		"go": `#!/bin/bash
case $1 in
 test)
  [[ $CGO_ENABLED == 0 && $2 == -c && $4 == -o ]] || exit 20
  printf '%s\n' "$3 $6" >"$5" || exit 21 ;;
 run)
  [[ $2 == */pmstables && $3 == docs/compatibility/pms-cells.tsv ]] || exit 22
  read -r value && [[ $value == observations && $FAIL_STAGE != tables ]] || exit 23 ;;
 *) exit 24 ;;
esac
`,
		"guest": `#!/bin/bash
[[ $1 != "$FAIL_STAGE" ]] || exit 25
case "$1 $(cat "$2")" in
 'ownership -tags=pms_guest,pms_selinux ./internal/merge'|'userpriv -tags=pms_guest ./internal/rebuild') echo "$1";;
 *) exit 26 ;;
esac
`,
		"make": `#!/bin/bash
[[ $* == '-s test' && " $GOFLAGS " == *" -race "* && " $GOFLAGS " == *" -json "* && $FAIL_STAGE != host ]] || exit 27
echo events
`,
		"python3": `#!/bin/bash
[[ $1 == -B && $2 == scripts/pms_audit.py && $3 == --require-reviewed-prose && $4 == --all-tracks && $FAIL_STAGE != audit ]] || exit 28
shift 4
while (( $# ));do
 case "$1" in
 --spec-dir) [[ -s $2/pms7.html && -s $2/pms8.html && -s $2/pms9.html ]] || exit 29 ;;
 --events) grep -qx events "$2" || exit 30 ;;
 --guest-log) grep -qx ownership "$2" || exit 31 ;;
 --userpriv-log) grep -qx userpriv "$2" || exit 32 ;;
 --observations) echo observations > "$2" || exit 33 ;;
 *) exit 34 ;;
 esac
 shift 2 || exit 35
done
`,
	} {
		if err := os.WriteFile(filepath.Join(base, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", base+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("ARISE_PMS_SPEC_DIR", base)
	t.Setenv("ARISE_PMS_GUEST_RUNNER", filepath.Join(base, "guest"))
	for _, stage := range []string{"ownership", "userpriv", "host", "audit", "tables"} {
		t.Setenv("FAIL_STAGE", stage)
		l := initial
		if err := verifyPMS(cfg, &l); err == nil || l.PMSDigest != "" {
			t.Fatalf("failed %s saved evidence: %v", stage, err)
		}
	}
	t.Setenv("FAIL_STAGE", "")
	l := initial
	if err := verifyPMS(cfg, &l); err != nil {
		t.Fatal(err)
	}
	if err := checkPMS(cfg, l); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAIL_STAGE", "tables")
	if err := checkPMS(cfg, l); err == nil {
		t.Fatal("accepted failed publication replay")
	}
}
