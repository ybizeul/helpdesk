package api

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	t.Cleanup(func() { _ = InitTrustedProxies("", false) })

	tests := []struct {
		name       string
		trusted    string
		trustedSet bool
		remote     string
		xff        []string
		realIP     string
		want       string
	}{
		{
			name:   "direct client cannot choose its address",
			remote: "203.0.113.7:5555",
			xff:    []string{"198.51.100.1"},
			realIP: "198.51.100.2",
			want:   "203.0.113.7",
		},
		{
			name:   "local proxy is trusted by default",
			remote: "127.0.0.1:5555",
			xff:    []string{"203.0.113.7"},
			want:   "203.0.113.7",
		},
		{
			name:   "entries prepended by the client are skipped",
			remote: "127.0.0.1:5555",
			xff:    []string{"198.51.100.1, 203.0.113.7"},
			want:   "203.0.113.7",
		},
		{
			name:       "chain of trusted proxies",
			trusted:    "10.0.0.0/8, 127.0.0.1",
			trustedSet: true,
			remote:     "10.1.2.3:5555",
			xff:        []string{"198.51.100.1", "203.0.113.7, 10.9.9.9"},
			want:       "203.0.113.7",
		},
		{
			name:       "private proxy is not trusted unless listed",
			remote:     "10.1.2.3:5555",
			xff:        []string{"198.51.100.1"},
			want:       "10.1.2.3",
			trustedSet: false,
		},
		{
			name:       "empty list trusts no one",
			trusted:    "",
			trustedSet: true,
			remote:     "127.0.0.1:5555",
			xff:        []string{"198.51.100.1"},
			want:       "127.0.0.1",
		},
		{
			name:   "X-Real-IP from a trusted proxy",
			remote: "[::1]:5555",
			realIP: "2001:db8::1",
			want:   "2001:db8::1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := InitTrustedProxies(tt.trusted, tt.trustedSet); err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
			r.RemoteAddr = tt.remote
			for _, v := range tt.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			if tt.realIP != "" {
				r.Header.Set("X-Real-IP", tt.realIP)
			}
			if got := clientIP(r); got != tt.want {
				t.Fatalf("clientIP() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestInitTrustedProxiesRejectsGarbage(t *testing.T) {
	t.Cleanup(func() { _ = InitTrustedProxies("", false) })
	if err := InitTrustedProxies("10.0.0.0/8, not-an-ip", true); err == nil {
		t.Fatal("expected an error")
	}
}
