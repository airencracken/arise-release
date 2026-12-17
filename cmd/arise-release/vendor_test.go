package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVendorSourceTestEnvironment(t *testing.T) {
	dir := t.TempDir()
	// Test the rendered shell function, including the environment inherited
	// by the EAPI audit's go list subprocess in an archive without .git.
	probe := `#!/bin/bash
printf '%s\n' "$GOPROXY" "$GOFLAGS" "$@"
exit 23
`
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte(probe), 0755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "--norc", "--noprofile", "-c", `
inherit() { :; }
die() { exit 42; }
source ./arise-vendor.ebuild.in || exit 2
src_test
`)
	cmd.Env = []string{"PATH=" + dir + ":/usr/bin:/bin", "T=" + dir, "GOFLAGS=-mod=mod"}
	out, err := cmd.CombinedOutput()
	if err == nil || cmd.ProcessState.ExitCode() != 42 {
		t.Fatalf("src_test did not propagate test failure: %v, %s", err, out)
	}
	if got := strings.Fields(string(out)); strings.Join(got, " ") != "off -buildvcs=false test -mod=vendor ./... -timeout 480s" {
		t.Fatalf("offline test environment and arguments: %q", got)
	}
}
