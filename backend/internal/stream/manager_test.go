package stream

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestManagerEnforcesRegisteredStreamLimit(t *testing.T) {
	policy, err := NewURLPolicy("development", nil)
	if err != nil {
		t.Fatal(err)
	}
	manager := newTestManager(t, policy, "ffmpeg", 1, 1)

	if _, err := manager.Add("rtsp://127.0.0.1:8554/camera1"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Add("rtsp://127.0.0.1:8554/camera2"); !errors.Is(err, ErrStreamLimit) {
		t.Fatalf("second Add() error = %v, want stream limit", err)
	}
}

func TestManagerRejectsDuplicateSourceRegistrations(t *testing.T) {
	policy, err := NewURLPolicyWithPaths(
		"production",
		[]string{"127.0.0.1:8554"},
		[]string{"/camera1"},
	)
	if err != nil {
		t.Fatal(err)
	}
	manager := newTestManager(t, policy, "ffmpeg", 2, 1)

	if _, err := manager.Add("rtsp://127.0.0.1:8554/camera1"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Add("rtsp://127.0.0.1:08554/%63amera1"); !errors.Is(err, ErrDuplicateStream) {
		t.Fatalf("duplicate Add() error = %v, want duplicate stream", err)
	}
}

func TestMissingFFmpegIsReportedAndReleasesCapacity(t *testing.T) {
	policy, err := NewURLPolicy("development", nil)
	if err != nil {
		t.Fatal(err)
	}
	manager := newTestManager(t, policy, filepath.Join(t.TempDir(), "missing-ffmpeg"), 1, 1)
	info, err := manager.Add("rtsp://127.0.0.1:8554/camera1")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := manager.Subscribe(ctx, info.ID); !errors.Is(err, ErrFFmpegStart) {
		t.Fatalf("Subscribe() error = %v, want FFmpeg start error", err)
	}
	waitForActiveProcesses(t, manager, 0)
	if got, ok := manager.Get(info.ID); !ok || got.Status != StatusFailed {
		t.Fatalf("stream status = %#v, exists=%v; want failed", got, ok)
	}
}

func TestSlowViewerIsDroppedAtBoundedQueueLimit(t *testing.T) {
	runContext, cancel := context.WithCancel(context.Background())
	target := &viewer{frames: make(chan []byte, viewerQueueSize)}
	manager := &Manager{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	stream := &managedStream{
		manager: manager,
		id:      "test-stream",
		viewers: map[*viewer]struct{}{target: {}},
	}
	run := &processRun{
		context:    runContext,
		cancel:     cancel,
		firstFrame: make(chan struct{}),
	}
	stream.run = run

	for range viewerQueueSize + 1 {
		stream.broadcast(run, []byte{0x47})
	}
	if _, exists := stream.viewers[target]; exists {
		t.Fatal("slow viewer remains subscribed after its queue filled")
	}
	if got := len(target.frames); got != viewerQueueSize {
		t.Fatalf("queued frames = %d, want bounded capacity %d", got, viewerQueueSize)
	}
	for range viewerQueueSize {
		<-target.frames
	}
	if _, open := <-target.frames; open {
		t.Fatal("dropped viewer's queue is not closed")
	}
}

func TestSubscribeWaitsForPreviousProcessWhenLastViewerDisconnects(t *testing.T) {
	policy, err := NewURLPolicy("development", nil)
	if err != nil {
		t.Fatal(err)
	}

	ffmpegPath := filepath.Join(t.TempDir(), "fake-ffmpeg")
	script := "#!/bin/sh\ntrap 'sleep 0.1; exit 0' INT\nprintf x\nwhile :; do sleep 1; done\n"
	if err := os.WriteFile(ffmpegPath, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	manager := newTestManager(t, policy, ffmpegPath, 1, 1)
	info, err := manager.Add("rtsp://127.0.0.1:8554/camera1")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	first, err := manager.Subscribe(ctx, info.ID)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case _, open := <-first.Frames:
		if !open {
			t.Fatal("first subscription closed before receiving a frame")
		}
	case <-ctx.Done():
		t.Fatal("first fake FFmpeg process did not emit a frame")
	}
	first.Close()

	second, err := manager.Subscribe(ctx, info.ID)
	if err != nil {
		t.Fatalf("second Subscribe() error = %v", err)
	}
	select {
	case _, open := <-second.Frames:
		if !open {
			t.Fatal("second subscription closed before receiving a frame")
		}
	case <-ctx.Done():
		t.Fatal("second subscription did not receive a frame from a restarted process")
	}
	second.Close()

	waitForActiveProcesses(t, manager, 0)
	if got, ok := manager.Get(info.ID); !ok || got.Status != StatusIdle {
		t.Fatalf("stream status = %#v, exists=%v; want idle after last viewer closes", got, ok)
	}
}

func TestUnreachableRTSPSourceIntegration(t *testing.T) {
	if os.Getenv("RTSP_UNREACHABLE_INTEGRATION") != "1" {
		t.Skip("set RTSP_UNREACHABLE_INTEGRATION=1 to run the FFmpeg failure-path integration test")
	}
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatalf("ffmpeg is required for this integration test: %v", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	endpoint := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	policy, err := NewURLPolicy("production", []string{endpoint})
	if err != nil {
		t.Fatal(err)
	}
	manager := newTestManager(t, policy, ffmpegPath, 1, 1)
	info, err := manager.Add("rtsp://" + endpoint + "/unreachable")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if _, err := manager.Subscribe(ctx, info.ID); !errors.Is(err, ErrStreamUnavailable) {
		t.Fatalf("Subscribe() error = %v, want unavailable-source error", err)
	}
	waitForActiveProcesses(t, manager, 0)
	if got, ok := manager.Get(info.ID); !ok || got.Status != StatusFailed {
		t.Fatalf("stream status = %#v, exists=%v; want failed", got, ok)
	}
}

func newTestManager(t *testing.T, policy URLPolicy, ffmpegPath string, maxStreams, maxViewers int) *Manager {
	t.Helper()
	manager, err := NewManager(context.Background(), ManagerOptions{
		FFmpegPath:          ffmpegPath,
		MaxActiveStreams:    maxStreams,
		MaxViewersPerStream: maxViewers,
		Policy:              policy,
		Logger:              slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := manager.Close(ctx); err != nil {
			t.Errorf("manager cleanup: %v", err)
		}
	})
	return manager
}

func waitForActiveProcesses(t *testing.T, manager *Manager, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if manager.ActiveProcesses() == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("active FFmpeg processes = %d, want %d", manager.ActiveProcesses(), want)
}
