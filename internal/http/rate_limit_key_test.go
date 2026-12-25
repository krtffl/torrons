package http

import (
	"net/http/httptest"
	"testing"
)

// Two addresses share a rate-limit budget only when they are the same client:
// one IPv4 address, or one IPv6 /64 (what a provider gives one home).
func TestKeyByClientIP(t *testing.T) {
	key := func(addr string) string {
		t.Helper()
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = addr
		k, err := keyByClientIP(r)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"203.0.113.7", "203.0.113.7", true},
		{"203.0.113.7", "203.0.113.8", false},
		{"2001:db8:1:2::1", "2001:db8:1:2:ffff::9", true},
		{"2001:db8:1:2::1", "2001:db8:1:3::1", false},
	} {
		if got := key(c.a) == key(c.b); got != c.same {
			t.Errorf("%s and %s share a budget: %v, want %v", c.a, c.b, got, c.same)
		}
	}
}
