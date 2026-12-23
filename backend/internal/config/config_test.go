package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	setEmptyConfigEnvironment(t)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != "127.0.0.1:8080" {
		t.Fatalf("HTTPAddr = %q, want loopback default", cfg.HTTPAddr)
	}
	if cfg.Environment != "development" || cfg.FFmpegPath != "ffmpeg" {
		t.Fatalf("unexpected defaults: environment=%q ffmpeg=%q", cfg.Environment, cfg.FFmpegPath)
	}
	if cfg.MaxActiveStreams != 8 || cfg.MaxViewersPerStream != 4 {
		t.Fatalf("unexpected limits: streams=%d viewers=%d", cfg.MaxActiveStreams, cfg.MaxViewersPerStream)
	}
	if len(cfg.HTTPAllowedOrigins) != 2 {
		t.Fatalf("development should allow the two local Vite HTTP origins, got %v", cfg.HTTPAllowedOrigins)
	}
	if len(cfg.WebSocketAllowedOrigins) != 2 {
		t.Fatalf("development should allow the two local Vite origins, got %v", cfg.WebSocketAllowedOrigins)
	}
}

func TestLoadUsesPlatformPortAndBindsAllInterfacesInProduction(t *testing.T) {
	setEmptyConfigEnvironment(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("PORT", "12345")
	t.Setenv("RTSP_ALLOWED_PATHS", "/camera1,/camera2,/camera3")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":12345" {
		t.Fatalf("HTTPAddr = %q, want :12345", cfg.HTTPAddr)
	}
	if len(cfg.HTTPAllowedOrigins) != 0 || len(cfg.WebSocketAllowedOrigins) != 0 {
		t.Fatalf("production origins should require explicit allowlists: HTTP=%v WebSocket=%v", cfg.HTTPAllowedOrigins, cfg.WebSocketAllowedOrigins)
	}
	if len(cfg.AllowedRTSPPaths) != 3 {
		t.Fatalf("AllowedRTSPPaths = %v, want three demo paths", cfg.AllowedRTSPPaths)
	}
}

func TestLoadKeepsDevelopmentListenerOnLoopbackWithPlatformPort(t *testing.T) {
	setEmptyConfigEnvironment(t)
	t.Setenv("PORT", "12345")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != "127.0.0.1:12345" {
		t.Fatalf("HTTPAddr = %q, want 127.0.0.1:12345", cfg.HTTPAddr)
	}
}

func TestLoadRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "unknown environment", key: "APP_ENV", value: "staging"},
		{name: "invalid stream limit", key: "MAX_ACTIVE_STREAMS", value: "0"},
		{name: "invalid viewer limit", key: "MAX_VIEWERS_PER_STREAM", value: "many"},
		{name: "invalid log level", key: "LOG_LEVEL", value: "verbose"},
		{name: "invalid platform port", key: "PORT", value: "70000"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setEmptyConfigEnvironment(t)
			t.Setenv(test.key, test.value)
			if _, err := Load(); err == nil {
				t.Fatal("Load() succeeded; expected configuration error")
			}
		})
	}
}

func setEmptyConfigEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"HTTP_ADDR",
		"PORT",
		"APP_ENV",
		"FFMPEG_PATH",
		"MAX_ACTIVE_STREAMS",
		"MAX_VIEWERS_PER_STREAM",
		"HTTP_ALLOWED_ORIGINS",
		"WS_ALLOWED_ORIGINS",
		"RTSP_ALLOWED_ENDPOINTS",
		"RTSP_ALLOWED_PATHS",
		"LOG_LEVEL",
	} {
		t.Setenv(key, "")
	}
}
