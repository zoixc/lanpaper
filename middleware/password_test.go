// SPDX-License-Identifier: MIT

package middleware

import (
	"strings"
	"testing"

	"lanpaper/config"
)

func TestArgon2PasswordHash(t *testing.T) {
	hash, err := GeneratePasswordHash("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("unexpected hash format: %q", hash)
	}
	if !verifyPasswordHash("correct horse battery staple", hash) {
		t.Fatal("correct password rejected")
	}
	if verifyPasswordHash("wrong", hash) {
		t.Fatal("wrong password accepted")
	}
	if verifyPasswordHash("anything", "$argon2id$v=19$m=999999999,t=3,p=2$AA$AA") {
		t.Fatal("unsafe parameters accepted")
	}
}

// The plaintext ADMIN_PASS fallback is gone: the Argon2id hash is the only
// administrator credential, so an unconfigured (empty) hash must simply fail
// closed instead of comparing against anything else.
func TestUnconfiguredHashRejectsEveryPassword(t *testing.T) {
	old := config.Current
	t.Cleanup(func() { config.Current = old })
	config.Current.AdminPasswordHash = ""
	if configuredPasswordOK("") || configuredPasswordOK("anything") {
		t.Fatal("empty hash must not verify any password")
	}
}

func TestCredentialFingerprintChangesOnRotation(t *testing.T) {
	old := config.Current
	t.Cleanup(func() { config.Current = old })
	config.Current.AdminPasswordHash = "first"
	first := credentialFingerprint()
	config.Current.AdminPasswordHash = "second"
	if first == credentialFingerprint() {
		t.Fatal("rotation did not change session credential fingerprint")
	}
}
