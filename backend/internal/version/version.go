package version

// Version is embedded at build time via -ldflags "-X github.com/helpdesk/backend/internal/version.Version=...".
var Version = "dev"

// Get returns the embedded Helpdesk version, falling back to "dev" if empty.
func Get() string {
	if Version == "" {
		return "dev"
	}
	return Version
}
