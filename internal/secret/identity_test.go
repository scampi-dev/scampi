// SPDX-License-Identifier: GPL-3.0-only

package secret

import (
	"io/fs"
	"strings"
	"testing"
)

const fakeKeyPath = "/fake/home/.config/scampi/age.key"

func fakeHomeLookup(key string) (string, bool) {
	if key == "HOME" {
		return "/fake/home", true
	}
	return "", false
}

func Test_ResolveIdentities_ReportsCorruptKeyFile(t *testing.T) {
	readFile := func(path string) ([]byte, error) {
		if path == fakeKeyPath {
			return []byte("not-a-key\n"), nil
		}
		return nil, fs.ErrNotExist
	}

	_, err := ResolveIdentities(fakeHomeLookup, readFile)
	if err == nil {
		t.Fatal("expected an error for a corrupt key file")
	}
	if strings.Contains(err.Error(), "no age identity found") {
		t.Errorf("corrupt key file reported as absent: %v", err)
	}
	if !strings.Contains(err.Error(), fakeKeyPath) {
		t.Errorf("error should name the key file, got: %v", err)
	}
}

func Test_ResolveIdentities_ReportsUnreadableKeyFile(t *testing.T) {
	readFile := func(path string) ([]byte, error) {
		if path == fakeKeyPath {
			return nil, fs.ErrPermission
		}
		return nil, fs.ErrNotExist
	}

	_, err := ResolveIdentities(fakeHomeLookup, readFile)
	if err == nil {
		t.Fatal("expected an error for an unreadable key file")
	}
	if strings.Contains(err.Error(), "no age identity found") {
		t.Errorf("unreadable key file reported as absent: %v", err)
	}
}
