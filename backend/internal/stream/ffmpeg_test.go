package stream

import (
	"strings"
	"testing"
)

func TestRedactCredentials(t *testing.T) {
	const secret = "top-secret"
	input := "connection failed for rtsp://camera-user:" + secret + "@192.0.2.10:554/live"

	output := redactCredentials(input)
	if strings.Contains(output, secret) || strings.Contains(output, "camera-user") {
		t.Fatalf("credentials remain in diagnostic output: %q", output)
	}
	if !strings.Contains(output, "rtsp://<redacted>@192.0.2.10:554/live") {
		t.Fatalf("redacted URL missing from diagnostic output: %q", output)
	}
}
