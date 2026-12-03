package main

import (
	"os"
	"path/filepath"
	"testing"
)

const testKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl ada@laptop\n"

// With sudo, the key file is made by root. It must end up owned by whoever
// owns the data folder, or pierd can't read it and refuses every push.
func TestKeysBelongToPierd(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("only root can give a file away")
	}
	data := t.TempDir()
	if err := os.Chown(data, 1234, 1234); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "ada.pub")
	if err := os.WriteFile(file, []byte(testKey), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, when := range []string{"made", "already there"} {
		if code := keys([]string{"add", "-data", data, file}); code != 0 {
			t.Fatalf("keys add: exit %d", code)
		}
		path := layout(data).keys
		if uid, gid := dirOwner(path); uid != 1234 || gid != 1234 {
			t.Fatalf("%s: the key file belongs to %d:%d, want 1234:1234", when, uid, gid)
		}
		// As an older pierd left it.
		if err := os.Chown(path, 0, 0); err != nil {
			t.Fatal(err)
		}
	}
	if code := token([]string{"-data", data}); code != 0 {
		t.Fatalf("token: exit %d", code)
	}
	if uid, _ := dirOwner(layout(data).token); uid != 1234 {
		t.Fatalf("the token file belongs to %d, want 1234", uid)
	}
}
