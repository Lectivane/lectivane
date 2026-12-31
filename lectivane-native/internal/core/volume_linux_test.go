package core

import (
	"os"
	"strings"
	"testing"
)

func TestDockerMounts(t *testing.T) {
	a := "25 1 7:1 /abc /config rw,nosuid shared:8 - ext4 /dev/x rw\n"
	b := "26 1 7:1 /def /data rw - ext4 /dev/x rw\n"
	if !persistentMounts(strings.NewReader(a + b)) {
		t.Fatal("valid mount refused")
	}
	for _, raw := range []string{a, b, "", strings.Replace(a, "/config ", "/config/public ", 1) + b, strings.Replace(a, "rw,", "ro,", 1) + b, strings.Replace(a, "ext4", "tmpfs", 1) + b} {
		if persistentMounts(strings.NewReader(raw)) {
			t.Fatal("invalid mount accepted")
		}
	}
	dir, data, books := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := lockVolume(dir, dir, books); err == nil {
		t.Fatal("shared config")
	}
	lock, err := lockVolume(dir, data, books)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = lockVolume(dir, data, books); err == nil {
		t.Fatal("duplicate lock")
	}
	lock.Close()
	if err = os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err = lockVolume(dir, data, books); err == nil {
		t.Fatal("permissions")
	}
}
