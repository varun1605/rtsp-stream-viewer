package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"example.com/rtsp-stream-viewer/backend/internal/stream"
)

func TestWebSocketMPEGTSIntegration(t *testing.T) {
	source := os.Getenv("RTSP_INTEGRATION_URL")
	if source == "" {
		t.Skip("set RTSP_INTEGRATION_URL to a running local MediaMTX stream")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Fatalf("ffprobe is required for this integration test: %v", err)
	}

	server, manager := newTestServer(t)
	response := postJSON(t, server.URL+"/api/streams", `{"url":`+mustJSONString(t, source)+`}`)
	var created dataResponse[stream.Info]
	if err := json.NewDecoder(response.Body).Decode(&created); err != nil {
		response.Body.Close()
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("register status = %d, want 201", response.StatusCode)
	}

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/streams/" + created.Data.ID
	first := dialTestWebSocket(t, wsURL)
	second := dialTestWebSocket(t, wsURL)
	if got := manager.ActiveProcesses(); got != 1 {
		t.Fatalf("active FFmpeg processes = %d with two viewers, want 1 shared process", got)
	}

	firstData := readBinaryData(t, first, 256*1024)
	secondData := readBinaryData(t, second, 64*1024)
	assertMPEGTSMPEG1Video(t, firstData)
	if len(secondData) < 64*1024 {
		t.Fatalf("second viewer received only %d bytes", len(secondData))
	}

	thirdHeaders := http.Header{"Origin": []string{localOrigin}}
	third, limitResponse, err := websocket.DefaultDialer.Dial(wsURL, thirdHeaders)
	if err == nil || limitResponse == nil || limitResponse.StatusCode != http.StatusTooManyRequests {
		if third != nil {
			_ = third.Close()
		}
		t.Fatalf("third viewer: response=%v err=%v, want HTTP 429", limitResponse, err)
	}
	limitResponse.Body.Close()

	_ = first.Close()
	waitForBackendProcesses(t, manager, 1)
	_ = readBinaryData(t, second, 32*1024)
	_ = second.Close()
	waitForBackendProcesses(t, manager, 0)

	deletingViewer := dialTestWebSocket(t, wsURL)
	_ = readBinaryData(t, deletingViewer, 32*1024)
	deleteRequest, err := http.NewRequest(http.MethodDelete, server.URL+"/api/streams/"+created.Data.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	deleteResponse, err := http.DefaultClient.Do(deleteRequest)
	if err != nil {
		t.Fatal(err)
	}
	deleteResponse.Body.Close()
	if deleteResponse.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d, want 200", deleteResponse.StatusCode)
	}
	waitForBackendProcesses(t, manager, 0)
	if _, exists := manager.Get(created.Data.ID); exists {
		t.Fatal("stream remains registered after DELETE")
	}

	expectWebSocketClose(t, deletingViewer, websocket.CloseGoingAway)
	_ = deletingViewer.Close()

	response = postJSON(t, server.URL+"/api/streams", `{"url":`+mustJSONString(t, source)+`}`)
	var shutdownStream dataResponse[stream.Info]
	if err := json.NewDecoder(response.Body).Decode(&shutdownStream); err != nil {
		response.Body.Close()
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("register before shutdown status = %d, want 201", response.StatusCode)
	}
	shutdownURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/streams/" + shutdownStream.Data.ID
	shutdownViewer := dialTestWebSocket(t, shutdownURL)
	_ = readBinaryData(t, shutdownViewer, 32*1024)
	shutdownContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := manager.Close(shutdownContext); err != nil {
		t.Fatalf("manager shutdown: %v", err)
	}
	waitForBackendProcesses(t, manager, 0)
	expectWebSocketClose(t, shutdownViewer, websocket.CloseGoingAway)
	_ = shutdownViewer.Close()
}

func dialTestWebSocket(t *testing.T, target string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	headers := http.Header{"Origin": []string{localOrigin}}
	connection, response, err := websocket.DefaultDialer.DialContext(ctx, target, headers)
	if err != nil {
		responseDetails := ""
		if response != nil {
			body, _ := io.ReadAll(response.Body)
			response.Body.Close()
			responseDetails = " status=" + response.Status + " body=" + string(body)
		}
		t.Fatalf("WebSocket dial failed: %v%s", err, responseDetails)
	}
	return connection
}

func readBinaryData(t *testing.T, connection *websocket.Conn, minimum int) []byte {
	t.Helper()
	_ = connection.SetReadDeadline(time.Now().Add(20 * time.Second))
	data := make([]byte, 0, minimum)
	for len(data) < minimum {
		messageType, message, err := connection.ReadMessage()
		if err != nil {
			t.Fatalf("read WebSocket video: %v", err)
		}
		if messageType != websocket.BinaryMessage {
			t.Fatalf("received WebSocket message type %d, want binary", messageType)
		}
		data = append(data, message...)
	}
	return data
}

func assertMPEGTSMPEG1Video(t *testing.T, data []byte) {
	t.Helper()
	if len(data) < 188*3 {
		t.Fatalf("received only %d bytes, insufficient for MPEG-TS inspection", len(data))
	}
	for offset := 0; offset < 188*3; offset += 188 {
		if data[offset] != 0x47 {
			t.Fatalf("MPEG-TS sync byte missing at packet offset %d", offset)
		}
	}

	path := filepath.Join(t.TempDir(), "capture.ts")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(
		ctx,
		"ffprobe",
		"-v", "error",
		"-show_entries", "format=format_name:stream=codec_name",
		"-of", "default=noprint_wrappers=1",
		path,
	).CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe could not inspect the WebSocket capture: %v: %s", err, output)
	}
	if !strings.Contains(string(output), "mpeg1video") || !strings.Contains(string(output), "mpegts") {
		t.Fatalf("capture is not MPEG-TS with MPEG-1 video: %s", output)
	}
}

func mustJSONString(t *testing.T, value string) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func waitForBackendProcesses(t *testing.T, manager *stream.Manager, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if manager.ActiveProcesses() == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("active FFmpeg processes = %d, want %d", manager.ActiveProcesses(), want)
}

func expectWebSocketClose(t *testing.T, connection *websocket.Conn, want int) {
	t.Helper()
	_ = connection.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		_, _, err := connection.ReadMessage()
		if err == nil {
			continue
		}
		var closeError *websocket.CloseError
		if !errors.As(err, &closeError) || closeError.Code != want {
			t.Fatalf("WebSocket close = %v, want close code %d", err, want)
		}
		return
	}
}
