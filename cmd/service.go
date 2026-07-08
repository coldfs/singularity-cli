package cmd

import (
	"fmt"

	"singularity-cli/internal/config"
)

func errNotConfigured(service string) error {
	return fmt.Errorf("сервис %s не настроен: запусти 'singularity-cli auth %s' или 'singularity-cli init'", service, service)
}

// loadConfig читает конфиг и накладывает env-переменные.
func loadConfig() (*config.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	cfg.ApplyEnv()
	return cfg, nil
}
