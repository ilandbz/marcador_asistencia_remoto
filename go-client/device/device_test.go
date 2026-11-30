package device

import (
	"strings"
	"testing"
)

func TestBuildDeviceCodeFormat(t *testing.T) {
	code := BuildDeviceCode()
	parts := strings.Split(code, "|")
	if len(parts) != 3 {
		t.Fatalf("expected 3 parts separated by |, got %q", code)
	}
	if parts[0] == "" || parts[1] == "" || len(parts[2]) != 12 {
		t.Fatalf("unexpected device code format: %q", code)
	}
}
