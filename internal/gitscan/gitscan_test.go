package gitscan

import "testing"

func TestHashContent(t *testing.T) {
	h1 := HashContent([]byte("MIT License"))
	h2 := HashContent([]byte("MIT License"))
	h3 := HashContent([]byte("Apache License"))
	if h1 != h2 {
		t.Fatal("same content should produce same hash")
	}
	if h1 == h3 {
		t.Fatal("different content should produce different hash")
	}
}
