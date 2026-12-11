package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"katha/internal/session"
)

func sameDebugPath(a, b string) bool {
	a, errA := filepath.Abs(a)
	b, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// Collect only credentials used by this session, never the entire environment.
func debugSecrets(configs []session.PlayerConfig) []string {
	var secrets []string
	for _, c := range configs {
		name := ""
		if c.Backend == session.DeepSeek {
			name = "DEEPSEEK_API_KEY"
		} else if c.Backend == session.LocalLLM {
			name = c.APIKeyEnv
		}
		if name != "" {
			if value := os.Getenv(name); value != "" {
				secrets = append(secrets, value, strings.TrimSpace(value))
			}
		}
	}
	return secrets
}
