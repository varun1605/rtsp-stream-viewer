package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	HTTPAddr                string
	Environment             string
	FFmpegPath              string
	MaxActiveStreams        int
	MaxViewersPerStream     int
	HTTPAllowedOrigins      []string
	WebSocketAllowedOrigins []string
	AllowedRTSPEndpoints    []string
	AllowedRTSPPaths        []string
	LogLevel                string
}

func Load() (Config, error) {
	environment := strings.ToLower(envOrDefault("APP_ENV", "development"))
	portText := envOrDefault("PORT", "8080")
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("PORT must be an integer between 1 and 65535")
	}

	defaultHTTPAddr := fmt.Sprintf("127.0.0.1:%d", port)
	if environment == "production" {
		defaultHTTPAddr = fmt.Sprintf(":%d", port)
	}
	cfg := Config{
		HTTPAddr:    envOrDefault("HTTP_ADDR", defaultHTTPAddr),
		Environment: environment,
		FFmpegPath:  envOrDefault("FFMPEG_PATH", "ffmpeg"),
		LogLevel:    strings.ToLower(envOrDefault("LOG_LEVEL", "info")),
	}

	if cfg.Environment != "development" && cfg.Environment != "production" {
		return Config{}, fmt.Errorf("APP_ENV must be development or production")
	}
	if cfg.HTTPAddr == "" {
		return Config{}, fmt.Errorf("HTTP_ADDR must not be empty")
	}
	if cfg.FFmpegPath == "" {
		return Config{}, fmt.Errorf("FFMPEG_PATH must not be empty")
	}
	if _, err := ParseLogLevel(cfg.LogLevel); err != nil {
		return Config{}, err
	}

	cfg.MaxActiveStreams, err = positiveInt("MAX_ACTIVE_STREAMS", 8)
	if err != nil {
		return Config{}, err
	}
	cfg.MaxViewersPerStream, err = positiveInt("MAX_VIEWERS_PER_STREAM", 4)
	if err != nil {
		return Config{}, err
	}

	defaultLocalOrigins := "http://localhost:5173,http://127.0.0.1:5173"
	httpOrigins := os.Getenv("HTTP_ALLOWED_ORIGINS")
	if httpOrigins == "" && cfg.Environment == "development" {
		httpOrigins = defaultLocalOrigins
	}
	webSocketOrigins := os.Getenv("WS_ALLOWED_ORIGINS")
	if webSocketOrigins == "" && cfg.Environment == "development" {
		webSocketOrigins = defaultLocalOrigins
	}
	cfg.HTTPAllowedOrigins = splitList(httpOrigins)
	cfg.WebSocketAllowedOrigins = splitList(webSocketOrigins)
	cfg.AllowedRTSPEndpoints = splitList(os.Getenv("RTSP_ALLOWED_ENDPOINTS"))
	cfg.AllowedRTSPPaths = splitList(os.Getenv("RTSP_ALLOWED_PATHS"))
	return cfg, nil
}

func ParseLogLevel(value string) (slog.Level, error) {
	switch strings.ToLower(value) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("LOG_LEVEL must be debug, info, warn, or error")
	}
}

func envOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func positiveInt(key string, fallback int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return parsed, nil
}

func splitList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	items := strings.Split(value, ",")
	result := make([]string, 0, len(items))
	for _, item := range items {
		if item = strings.TrimSpace(item); item != "" {
			result = append(result, item)
		}
	}
	return result
}
