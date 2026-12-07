package secure

import (
	"strings"
	"testing"
)

func TestPasswordHashRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple 7")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := VerifyPassword(hash, "correct horse battery staple 7")
	if err != nil || !ok {
		t.Fatalf("expected match, got ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword(hash, "wrong password")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("wrong password must not match")
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("unexpected hash format: %s", hash)
	}
}

func TestKeyringBindsAAD(t *testing.T) {
	encoded, err := GenerateKeyBase64()
	if err != nil {
		t.Fatal(err)
	}
	keyring, err := ParseKeyring(encoded, 1)
	if err != nil {
		t.Fatal(err)
	}
	aad := []byte("tenant|connection|openai|1")
	ciphertext, nonce, version, err := keyring.Encrypt([]byte("sk-secret"), aad)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := keyring.Decrypt(ciphertext, nonce, aad, version)
	if err != nil || string(plain) != "sk-secret" {
		t.Fatalf("round trip failed: %q %v", plain, err)
	}
	if _, err := keyring.Decrypt(ciphertext, nonce, []byte("different aad"), version); err == nil {
		t.Fatal("tampered AAD must fail")
	}
	ciphertext[0] ^= 1
	if _, err := keyring.Decrypt(ciphertext, nonce, aad, version); err == nil {
		t.Fatal("tampered ciphertext must fail")
	}
}

func TestParseKeyringRejectsShortKey(t *testing.T) {
	if _, err := ParseKeyring("AAAA", 1); err == nil {
		t.Fatal("short key must fail")
	}
}

func TestHMACAndTokenHash(t *testing.T) {
	secret := []byte("server-secret")
	a := HMAC(secret, []byte("sk_syn_live_abc"))
	b := HMAC(secret, []byte("sk_syn_live_abc"))
	c := HMAC(secret, []byte("sk_syn_live_abd"))
	if !Equal(a, b) || Equal(a, c) {
		t.Fatal("HMAC comparison is incorrect")
	}
	token := "opaque-token"
	if Equal(HashToken(token), HashToken(token+"x")) {
		t.Fatal("token hashes should differ")
	}
}
