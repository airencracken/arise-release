package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	rel "github.com/airencracken/arise-release/internal/release"
)

var evidenceFiles = []string{"pms7.html", "pms8.html", "pms9.html", "events.jsonl", "ownership.log", "userpriv.log"}

// The source commit pins the test manifests, audit scripts and Gentooling.
// The other inputs are external to Git and must travel with the ledger.
func evidenceDigest(dir string, l rel.Ledger) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "arise-pms-v1\n%q\n%q\n%q\n%q\n%q\n", l.Version, l.SourceCommit, l.OverlayBase, l.ArtifactSHA256, l.BinarySHA256)
	for _, name := range evidenceFiles {
		sum, err := hashFile(filepath.Join(dir, name))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s %s\n", name, sum)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func checkPMS(cfg config, l rel.Ledger) error {
	if raw, err := hex.DecodeString(l.PMSDigest); err != nil || len(raw) != sha256.Size {
		return fmt.Errorf("missing or invalid PMS evidence, run verify for %s", cfg.version)
	}
	dir := cfg.state + ".pms-" + l.PMSDigest
	sum, err := evidenceDigest(dir, l)
	if err != nil {
		return err
	}
	if sum != l.PMSDigest {
		return fmt.Errorf("PMS evidence identity changed for %s", l.SourceCommit)
	}
	return auditPMS(cfg, dir)
}

func auditPMS(cfg config, dir string) error {
	tmp, err := os.MkdirTemp("", "arise-table-audit-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	observations := filepath.Join(tmp, "observations.jsonl")
	if err := run(cfg.arise, nil, "python3", "-B", "scripts/pms_audit.py", "--require-reviewed-prose", "--all-tracks",
		"--spec-dir", dir, "--events", filepath.Join(dir, "events.jsonl"),
		"--guest-log", filepath.Join(dir, "ownership.log"), "--userpriv-log", filepath.Join(dir, "userpriv.log"),
		"--observations", observations); err != nil {
		return err
	}
	in, err := os.Open(observations)
	if err != nil {
		return err
	}
	defer in.Close()
	cmd := exec.Command("go", "run", "github.com/airencracken/gentooling/cmd/pmstables", "docs/compatibility/pms-cells.tsv")
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = cfg.arise, in, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("PMS table replay: %w", err)
	}
	return nil
}

func capturePMS(dir, path string, env []string, name string, args ...string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, append(os.Environ(), env...), f, os.Stderr
	runErr := cmd.Run()
	closeErr := f.Close()
	if runErr != nil {
		return fmt.Errorf("%s failed (%s): %w", name, path, runErr)
	}
	return closeErr
}

func verifyPMS(cfg config, l *rel.Ledger) error {
	spec, runner := os.Getenv("ARISE_PMS_SPEC_DIR"), os.Getenv("ARISE_PMS_GUEST_RUNNER")
	if !filepath.IsAbs(spec) || !filepath.IsAbs(runner) {
		return fmt.Errorf("set absolute ARISE_PMS_SPEC_DIR and ARISE_PMS_GUEST_RUNNER paths")
	}
	dir, err := os.MkdirTemp(filepath.Dir(cfg.state), ".pms-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for _, name := range evidenceFiles[:3] {
		if err := copyFile(filepath.Join(spec, name), filepath.Join(dir, name), 0600); err != nil {
			return err
		}
	}
	for _, probe := range []struct{ name, tags, pkg string }{
		{"ownership", "pms_guest,pms_selinux", "./internal/merge"},
		{"userpriv", "pms_guest", "./internal/rebuild"},
	} {
		bin := filepath.Join(dir, probe.name+".test")
		if err := run(cfg.arise, []string{"CGO_ENABLED=0"}, "go", "test", "-c", "-tags="+probe.tags, "-o", bin, probe.pkg); err != nil {
			return err
		}
		if err := capturePMS(cfg.arise, filepath.Join(dir, probe.name+".log"), nil, runner, probe.name, bin); err != nil {
			return err
		}
		if err := os.Remove(bin); err != nil {
			return err
		}
	}
	fmt.Println("Running all host packages under the race detector for", l.SourceCommit)
	if err := capturePMS(cfg.arise, filepath.Join(dir, "events.jsonl"), []string{"GOFLAGS=-race -json -p=6 -parallel=8"}, "make", "-s", "test"); err != nil {
		return err
	}
	sum, err := evidenceDigest(dir, *l)
	if err != nil {
		return err
	}
	if err := auditPMS(cfg, dir); err != nil {
		return err
	}
	if _, err := loadAndCheck(cfg, true); err != nil {
		return err
	}
	if err := os.Rename(dir, cfg.state+".pms-"+sum); err != nil {
		return err
	}
	l.PMSDigest = sum
	return nil
}
