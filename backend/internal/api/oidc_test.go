package api

import "testing"

func TestOIDCEmailVerifiedClaim(t *testing.T) {
	tests := []struct {
		name       string
		claims     map[string]any
		unverified bool
	}{
		{name: "verified", claims: map[string]any{"email_verified": true}},
		{name: "claim absent", claims: map[string]any{}},
		{name: "explicitly unverified", claims: map[string]any{"email_verified": false}, unverified: true},
		{name: "string true", claims: map[string]any{"email_verified": "true"}},
		{name: "string false", claims: map[string]any{"email_verified": "false"}, unverified: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.claims["email"] = "alice@example.com"
			var info oidcUserInfo
			if err := mapClaimsToOIDCUserInfo(tt.claims, &info); err != nil {
				t.Fatal(err)
			}
			if got := info.emailMarkedUnverified(); got != tt.unverified {
				t.Fatalf("emailMarkedUnverified() = %v, want %v", got, tt.unverified)
			}
		})
	}
}
