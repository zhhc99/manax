package core

import (
	"os"
	"testing"
)

func TestKernelRestartAndStop(t *testing.T) {
	// The test binary acts as a disposable child, without a real proxy or network.
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	k := NewKernel(path, "")
	t.Cleanup(k.Stop)
	for range 3 {
		if err := k.Start("dummy", t.TempDir()); err != nil {
			t.Fatal(err)
		}
	}
	k.Stop()
	if k.Running() {
		t.Fatal("still running")
	}
}
