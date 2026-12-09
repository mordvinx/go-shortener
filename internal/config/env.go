package config

import "os"

func parseEnv(cfg *Config) {
	if dsn, ok := os.LookupEnv("DATABASE_DSN"); ok && dsn != "" {
		cfg.Storage.DatabaseDSN = dsn
	}

	if path, ok := os.LookupEnv("FILE_STORAGE_PATH"); ok && path != "" {
		cfg.Storage.FilePath = path
	}

	if address, ok := os.LookupEnv("SERVER_ADDRESS"); ok && address != "" {
		cfg.Server.Address = address
	}

	if base, ok := os.LookupEnv("BASE_URL"); ok && base != "" {
		cfg.Shortener.BaseURL = base
	}
}
