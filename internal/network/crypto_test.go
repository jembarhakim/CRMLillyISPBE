package network

import "testing"

func TestEncryptDecryptSecretRoundTrip(t *testing.T) {
	t.Setenv("ROUTER_CREDENTIALS_KEY", "test-master-key-32-chars-minimum!!")

	cipherText, err := EncryptSecret("rahasiaRouter!2026")
	if err != nil {
		t.Fatalf("EncryptSecret error: %v", err)
	}
	if cipherText == "" || cipherText == "rahasiaRouter!2026" {
		t.Fatalf("expected encrypted base64 payload, got %q", cipherText)
	}

	plain, err := DecryptSecret(cipherText)
	if err != nil {
		t.Fatalf("DecryptSecret error: %v", err)
	}
	if plain != "rahasiaRouter!2026" {
		t.Fatalf("decrypted = %q, want %q", plain, "rahasiaRouter!2026")
	}

	// Tampering should fail authentication
	tampered := cipherText[:len(cipherText)-2] + "XX"
	if _, err := DecryptSecret(tampered); err == nil {
		t.Fatalf("expected error on tampered ciphertext")
	}
}
