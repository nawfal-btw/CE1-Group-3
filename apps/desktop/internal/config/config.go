// Package config loads desktop-client configuration from the environment.
package config

import (
	"os"
	"strings"
)

type Config struct {
	APIURL       string
	IssuerURL    string
	OIDCClientID string
	// TerminalResourceID and TerminalSecret bind this installation to one vehicle terminal.
	TerminalResourceID string
	TerminalSecret     string
}

func Load() Config {
	return Config{
		APIURL:             value("EMERGENCY_API_URL", "http://18.185.177.151:30080/api/v1"),
		IssuerURL:          strings.TrimRight(value("EMERGENCY_OIDC_ISSUER_URL", "http://18.185.177.151:30081/realms/emergency"), "/"),
		OIDCClientID:       value("EMERGENCY_OIDC_CLIENT_ID", "emergency-desktop"),
		TerminalResourceID: value("EMERGENCY_TERMINAL_RESOURCE_ID", ""),
		TerminalSecret:     value("EMERGENCY_TERMINAL_SECRET", ""),
	}
}

func value(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
