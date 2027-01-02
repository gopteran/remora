package filesystem

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInitUsesDataDirEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the env override is for unix paths")
	}
	base := t.TempDir()
	t.Setenv(DataDirEnv, base)
	if err := Init(nil); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(base, "certs"); CertsDir != want {
		t.Fatalf("CertsDir = %q, want %q", CertsDir, want)
	}
	if want := filepath.Join(base, "servers"); ServersDir != want {
		t.Fatalf("ServersDir = %q, want %q", ServersDir, want)
	}
	if st, err := os.Stat(ServersDir); err != nil || !st.IsDir() {
		t.Fatalf("servers dir not created: %v", err)
	}
}
