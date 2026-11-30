package config

import "flag"

type ServerConfig struct {
	Address string
}

type ShortenerConfig struct {
	BaseURL string
}

type StorageConfig struct {
	FilePath    string
	DatabaseDSN string
}

type Config struct {
	Storage   StorageConfig
	Server    ServerConfig
	Shortener ShortenerConfig
}

func GetConfig() *Config {
	cfg := parseFlags()
	parseEnv(cfg)
	return cfg
}

func parseFlags() *Config {
	parsedOptions := new(Config)

	flag.StringVar(&parsedOptions.Server.Address, "a", ":8080", "Укажите адрес запуска HTTP-сервера (например, localhost:8888)")
	flag.StringVar(&parsedOptions.Shortener.BaseURL, "b", "http://localhost:8080/", "Укажите базовый URL для сокращенных ссылок")
	flag.StringVar(&parsedOptions.Storage.FilePath, "f", "shortener.json", "Путь к JSON-файлу со ссылками")
	flag.StringVar(&parsedOptions.Storage.DatabaseDSN, "d", "", "Строка подключения к PostgreSQL")
	flag.Parse()

	return parsedOptions
}
