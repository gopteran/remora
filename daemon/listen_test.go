package daemon

import "testing"

func TestListenAddr(t *testing.T) {
	t.Setenv(ListenEnv, "")
	if got := ListenAddr(); got != DefaultListen {
		t.Fatalf("default = %q, want %q", got, DefaultListen)
	}
	if got := StatusHost(); got != "localhost:8443" {
		t.Fatalf("StatusHost default = %q", got)
	}
	t.Setenv(ListenEnv, "127.0.0.1:18443")
	if got := ListenAddr(); got != "127.0.0.1:18443" {
		t.Fatalf("override = %q", got)
	}
	if got := StatusHost(); got != "127.0.0.1:18443" {
		t.Fatalf("StatusHost override = %q", got)
	}
}
