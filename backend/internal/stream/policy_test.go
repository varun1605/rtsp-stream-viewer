package stream

import (
	"errors"
	"testing"
)

func TestDevelopmentPolicyAllowsOnlyLocalTestCameras(t *testing.T) {
	policy, err := NewURLPolicy("development", nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, source := range []string{
		"rtsp://127.0.0.1:8554/camera1",
		"rtsp://localhost:8554/camera2",
		"rtsp://[::1]:8554/camera3",
	} {
		if got, err := policy.Validate(source); err != nil || got != source {
			t.Errorf("Validate(%q) = %q, %v; want same URL and no error", source, got, err)
		}
	}
}

func TestDevelopmentPolicyRejectsUntrustedTargets(t *testing.T) {
	policy, err := NewURLPolicy("development", nil)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		source string
		want   error
	}{
		{source: "http://127.0.0.1:8554/camera1", want: ErrInvalidRTSPURL},
		{source: "rtsp://10.0.0.5:8554/camera1", want: ErrRTSPSourceNotAllowed},
		{source: "rtsp://localhost:80/camera1", want: ErrRTSPSourceNotAllowed},
		{source: "rtsp://localhost:8554/private", want: ErrRTSPSourceNotAllowed},
		{source: "rtsp://user:secret@localhost:8554/camera1", want: ErrRTSPSourceNotAllowed},
		{source: "rtsp://localhost:8554/camera1?token=secret", want: ErrRTSPSourceNotAllowed},
		{source: "rtsp://localhost:99999/camera1", want: ErrInvalidRTSPURL},
		{source: "rtsp:///camera1", want: ErrInvalidRTSPURL},
		{source: "rtsp://localhost:8554/camera1#fragment", want: ErrInvalidRTSPURL},
	}

	for _, test := range tests {
		t.Run(test.source, func(t *testing.T) {
			if _, err := policy.Validate(test.source); !errors.Is(err, test.want) {
				t.Fatalf("Validate() error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestProductionPolicyRequiresExactAllowlistedIPAndPort(t *testing.T) {
	policy, err := NewURLPolicy("production", []string{"192.168.1.50:554", "[2001:db8::10]:8554"})
	if err != nil {
		t.Fatal(err)
	}

	for _, source := range []string{
		"rtsp://192.168.1.50:554/camera/main",
		"rtsps://[2001:db8::10]:8554/live",
	} {
		if _, err := policy.Validate(source); err != nil {
			t.Errorf("Validate(%q) failed for allowed endpoint: %v", source, err)
		}
	}

	for _, source := range []string{
		"rtsp://192.168.1.50:555/camera/main",
		"rtsp://192.168.1.51:554/camera/main",
		"rtsp://camera.example.com:554/camera/main",
		"rtsp://192.168.1.50/camera/main",
	} {
		if _, err := policy.Validate(source); !errors.Is(err, ErrRTSPSourceNotAllowed) {
			t.Errorf("Validate(%q) error = %v, want source-not-allowed", source, err)
		}
	}
}

func TestProductionPolicyRejectsHostnameAllowlistEntries(t *testing.T) {
	if _, err := NewURLPolicy("production", []string{"camera.example.com:554"}); err == nil {
		t.Fatal("hostname allowlist entry accepted; production policy must use literal IP endpoints")
	}
}

func TestProductionPolicyCanRestrictDemoPathsAndRejectCredentials(t *testing.T) {
	policy, err := NewURLPolicyWithPaths(
		"production",
		[]string{"127.0.0.1:8554"},
		[]string{"/camera1", "/camera2", "/camera3"},
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := policy.Validate("rtsp://127.0.0.1:8554/camera1"); err != nil {
		t.Fatalf("allowed demo URL rejected: %v", err)
	}
	if got, err := policy.Validate("rtsp://127.0.0.1:08554/%63amera1"); err != nil || got != "rtsp://127.0.0.1:8554/camera1" {
		t.Fatalf("demo URL canonicalization = %q, %v; want canonical camera1 URL", got, err)
	}
	for _, source := range []string{
		"rtsp://127.0.0.1:8554/private",
		"rtsp://127.0.0.1:8554/camera1?token=value",
		"rtsp://127.0.0.1:8554/camera1?",
		"rtsp://user:secret@127.0.0.1:8554/camera1",
		"rtsps://127.0.0.1:8554/camera1",
	} {
		if _, err := policy.Validate(source); !errors.Is(err, ErrRTSPSourceNotAllowed) {
			t.Errorf("Validate(%q) error = %v, want source-not-allowed", source, err)
		}
	}
}

func TestProductionPolicyRejectsInvalidAllowedPaths(t *testing.T) {
	for _, path := range []string{"camera1", "/", "/camera?1", "/camera\\1"} {
		if _, err := NewURLPolicyWithPaths("production", nil, []string{path}); err == nil {
			t.Errorf("NewURLPolicyWithPaths accepted invalid path %q", path)
		}
	}
}
