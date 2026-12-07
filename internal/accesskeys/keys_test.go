package accesskeys

import "testing"

func TestGenerateAndValidate(t *testing.T) {
	generated, err := Generate([]byte("01234567890123456789012345678901"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateFormat(generated.Secret); err != nil {
		t.Fatal(err)
	}
	if len(generated.Hash) != 32 {
		t.Fatalf("unexpected hash length %d", len(generated.Hash))
	}
	if generated.Prefix == generated.Secret {
		t.Fatal("prefix must not contain the full secret")
	}
	if err := ValidateFormat("sk_syn_live_short"); err == nil {
		t.Fatal("short secret must fail")
	}
	if err := ValidateFormat("sk-other_abcdefghijklmnopqrstuvwxyz123456"); err == nil {
		t.Fatal("wrong prefix must fail")
	}
}
