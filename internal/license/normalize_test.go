package license

import "testing"

func TestNormalizeSPDX(t *testing.T) {
	spdx, matched := NormalizeSPDX("License:  None", "License:  None")
	if spdx != "NOASSERTION" {
		t.Fatalf("expected NOASSERTION, got %q", spdx)
	}
	if matched != "NOASSERTION" {
		t.Fatalf("expected NOASSERTION matched, got %q", matched)
	}

	spdx, matched = NormalizeSPDX("MIT", "MIT License")
	if spdx != "MIT" || matched != "MIT License" {
		t.Fatalf("unexpected: %q %q", spdx, matched)
	}

	spdx, matched = NormalizeSPDX("", "mit")
	if spdx != "mit" {
		t.Fatalf("expected mit, got %q", spdx)
	}
}
