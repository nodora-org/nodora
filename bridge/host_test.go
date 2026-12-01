//go:build cgo

package main

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"nodora.org/nodora/pkg/core"
)

// Test files cannot use cgo, so the exported functions are exercised by a C
// program linked against the bridge.
func TestHostFunctions(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the bridge")
	}
	if runtime.GOOS == "windows" {
		t.Skip("the C program needs pthreads")
	}
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	if _, err := exec.LookPath(cc); err != nil {
		t.Skip("no C compiler")
	}

	dir := t.TempDir()
	lib := filepath.Join(dir, "libnodora.a")
	bin := filepath.Join(dir, "host")

	ccArgs := []string{"-Wall", "-I", dir, "-o", bin, "testdata/host.c", lib, "-lpthread"}
	if runtime.GOOS == "darwin" {
		ccArgs = append(ccArgs, "-framework", "CoreFoundation", "-framework", "Security")
	}

	run(t, "go", "build", "-buildmode=c-archive", "-o", lib, ".")
	run(t, cc, ccArgs...)
	run(t, bin)
}

func run(t *testing.T, name string, args ...string) {
	t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", name, err, out)
	}
}

func TestEncodeHostArgsRejects(t *testing.T) {
	lambda := core.V(&core.Lambda{})
	for name, arg := range map[string]core.Value{
		"lambda":           lambda,
		"lambda in array":  core.V([]core.Value{lambda}),
		"lambda in object": core.V(core.ValueMap{"f": lambda}),
		"NaN":              core.Num(math.NaN()),
	} {
		if b, err := encodeHostArgs([]core.Value{arg}); err == nil {
			t.Errorf("%s: got %s, want an error", name, b)
		}
	}
}

func TestDecodeHostResult(t *testing.T) {
	if v, err := decodeHostResult([]byte(`{"data": null}`)); err != nil || v.IsUndefined() || v.Raw != nil {
		t.Errorf("null: got %v, %v", v, err)
	}
	if v, err := decodeHostResult([]byte(`{}`)); err != nil || !v.IsUndefined() {
		t.Errorf("undefined: got %v, %v", v, err)
	}
	if _, err := decodeHostResult([]byte(`{"error": ""}`)); err == nil {
		t.Error("an empty error must still be an error")
	}
}
