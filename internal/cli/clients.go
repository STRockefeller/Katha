package cli

import (
	"fmt"
	"os"

	"katha/internal/llm"
	"katha/internal/llm/localllm"
	"katha/internal/session"
)

func sessionClients(configs []session.PlayerConfig, cloud func() (llm.Client, error)) (map[string]llm.Client, error) {
	clients := map[string]llm.Client{}
	cache := map[string]llm.Client{}
	for _, cfg := range configs {
		if !session.IsModel(cfg.Backend) {
			continue
		}
		key := cfg.Backend + "|" + cfg.BaseURL + "|" + cfg.APIKeyEnv
		client := cache[key]
		if client == nil {
			var err error
			if cfg.Backend == session.LocalLLM {
				secret := ""
				if cfg.APIKeyEnv != "" {
					secret = os.Getenv(cfg.APIKeyEnv)
					if secret == "" {
						return nil, fmt.Errorf("請設定本機 API 的 %s 環境變數", cfg.APIKeyEnv)
					}
				}
				client, err = localllm.New(cfg.BaseURL, secret, nil)
			} else {
				client, err = cloud()
			}
			if err != nil {
				return nil, err
			}
			cache[key] = client
		}
		clients[cfg.PlayerID] = client
	}
	return clients, nil
}
