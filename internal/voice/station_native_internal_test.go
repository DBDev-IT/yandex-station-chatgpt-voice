package voice

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestNativeSpotterConstructorReportsVendorFailure(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "spotter-abi")
	args := []string{"-std=c11", "-Wall", "-Wextra", "-Werror", "testdata/spotter_abi.c", "-o", binary}
	if runtime.GOOS == "linux" {
		args = append(args, "-ldl")
	}
	//nolint:gosec // Run the fixed host compiler with bundled fixture source and no shell.
	if output, err := exec.CommandContext(t.Context(), "cc", args...).CombinedOutput(); err != nil {
		t.Fatalf("cannot build native ABI fixture: %v\n%s", err, output)
	}
	//nolint:gosec // Execute only the current client executable or the locally compiled ABI test fixture.
	if output, err := exec.CommandContext(t.Context(), binary).CombinedOutput(); err != nil {
		t.Fatalf("native constructor did not return the vendor error safely: %v\n%s", err, output)
	}
}

func TestMusic19WakeProfiles(t *testing.T) {
 stock := "thresholds 0.44\nsubthresholds 0.22\nfreq-filter-threshold -3.6\n"
 if got:=wakeFlags(stock,"normal");got!="thresholds 0.40\nsubthresholds 0.20\nfreq-filter-threshold -3.6\n"{t.Fatal(got)}
 if got:=wakeFlags(stock,"stock");got!=stock{t.Fatal(got)}
 if got:=wakeFlags(stock,"high");got!="thresholds 0.36\nsubthresholds 0.18\nfreq-filter-threshold -3.6\n"{t.Fatal(got)}
}
