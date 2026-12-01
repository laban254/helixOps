package output

import "testing"

func TestSanitizeFilePart(t *testing.T) {
	for in, want := range map[string]string{
		"../../etc/passwd": "______etc_passwd",
		"checkout-api":     "checkout-api",
		"":                 "unknown",
	} {
		if got := sanitizeFilePart(in); got != want {
			t.Errorf("sanitizeFilePart(%q)=%q want %q", in, got, want)
		}
	}
}
