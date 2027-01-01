package config

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
)

type UpstreamConfig struct {
	Name      string `json:"name"`
	Model     string `json:"model"`
	URL       string `json:"url"`
	APIKeyEnv string `json:"api_key_env"`
	APIKey    string `json:"-"`
}

// LoadRoutes 读取逻辑模型的有序候选，校验上游地址并加载供应商凭证。
func LoadRoutes(path string) (map[string][]UpstreamConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read routes file: %w", err)
	}

	var file struct {
		Models map[string][]UpstreamConfig `json:"models"`
	}

	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("parse routes file: %w", err)
	}

	if len(file.Models) == 0 {
		return nil, fmt.Errorf("routes must contain at least one logical model")
	}

	for logicalModel, targets := range file.Models {
		if strings.TrimSpace(logicalModel) == "" {
			return nil, fmt.Errorf("logical model name must not be empty")
		}
		if len(targets) < 1 || len(targets) > 2 {
			return nil, fmt.Errorf("model %q must have one or two upstreams", logicalModel)
		}

		for i := range targets {
			target := &targets[i]

			if target.Name == "" || target.Model == "" || target.APIKeyEnv == "" {
				return nil, fmt.Errorf("model %q upstream %d requires name, model and api_key_env",
					logicalModel, i)
			}

			endpoint, err := url.Parse(target.URL)
			if err != nil || endpoint.Hostname() == "" ||
				(endpoint.Scheme != "http" && endpoint.Scheme != "https") ||
				endpoint.User != nil || endpoint.Fragment != "" {
				return nil, fmt.Errorf("model %q upstream %q has an invalid URL",
					logicalModel, target.Name)
			}

			target.APIKey = strings.TrimSpace(os.Getenv(target.APIKeyEnv))
			if target.APIKey == "" {
				return nil, fmt.Errorf("model %q upstream %q requires environment variable %s",
					logicalModel, target.Name, target.APIKeyEnv)
			}
		}
	}

	return file.Models, nil
}
