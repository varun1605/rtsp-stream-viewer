package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"example.com/rtsp-stream-viewer/backend/internal/stream"
)

const localOrigin = "http://localhost:5173"

func TestHealthAndStreamRESTLifecycle(t *testing.T) {
	server, manager := newTestServer(t)

	response, err := http.Get(server.URL + "/health")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d, want 200", response.StatusCode)
	}
	var health dataResponse[map[string]string]
	if err := json.NewDecoder(response.Body).Decode(&health); err != nil {
		t.Fatal(err)
	}
	if health.Data["status"] != "ok" {
		t.Fatalf("health response = %#v", health.Data)
	}

	body := `{"url":"rtsp://127.0.0.1:8554/camera1"}`
	response = postJSON(t, server.URL+"/api/streams", body)
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, want 201", response.StatusCode)
	}
	var created dataResponse[stream.Info]
	if err := json.NewDecoder(response.Body).Decode(&created); err != nil {
		response.Body.Close()
		t.Fatal(err)
	}
	response.Body.Close()
	if created.Data.ID == "" || created.Data.Status != stream.StatusIdle {
		t.Fatalf("unexpected create response: %#v", created.Data)
	}

	duplicateResponse := postJSON(t, server.URL+"/api/streams", body)
	duplicateResponse.Body.Close()
	if duplicateResponse.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate create status = %d, want 409", duplicateResponse.StatusCode)
	}

	response, err = http.Get(server.URL + "/api/streams")
	if err != nil {
		t.Fatal(err)
	}
	var listed dataResponse[streamsResponse]
	if err := json.NewDecoder(response.Body).Decode(&listed); err != nil {
		response.Body.Close()
		t.Fatal(err)
	}
	response.Body.Close()
	if len(listed.Data.Streams) != 1 || listed.Data.Streams[0].ID != created.Data.ID {
		t.Fatalf("unexpected stream list: %#v", listed.Data.Streams)
	}
	if strings.Contains(string(mustJSON(t, listed)), "127.0.0.1") {
		t.Fatal("stream listing exposed the registered RTSP URL")
	}

	request, err := http.NewRequest(http.MethodDelete, server.URL+"/api/streams/"+created.Data.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d, want 200", response.StatusCode)
	}
	if _, exists := manager.Get(created.Data.ID); exists {
		t.Fatal("deleted stream remains registered")
	}
}

func TestCreateStreamRejectsInvalidAndUntrustedURLs(t *testing.T) {
	server, _ := newTestServer(t)
	tests := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{name: "invalid scheme", body: `{"url":"http://127.0.0.1:8554/camera1"}`, wantStatus: http.StatusBadRequest},
		{name: "untrusted target", body: `{"url":"rtsp://10.0.0.8:554/live"}`, wantStatus: http.StatusForbidden},
		{name: "unknown JSON field", body: `{"url":"rtsp://127.0.0.1:8554/camera1","extra":true}`, wantStatus: http.StatusBadRequest},
		{name: "multiple JSON values", body: `{"url":"rtsp://127.0.0.1:8554/camera1"} {}`, wantStatus: http.StatusBadRequest},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := postJSON(t, server.URL+"/api/streams", test.body)
			defer response.Body.Close()
			if response.StatusCode != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.StatusCode, test.wantStatus)
			}
		})
	}
}

func TestUnknownStreamAndWebSocketOriginErrors(t *testing.T) {
	server, _ := newTestServer(t)

	request, err := http.NewRequest(http.MethodDelete, server.URL+"/api/streams/missing", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown delete status = %d, want 404", response.StatusCode)
	}

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/streams/missing"
	headers := http.Header{"Origin": []string{localOrigin}}
	_, response, err = websocket.DefaultDialer.Dial(wsURL, headers)
	if err == nil || response == nil || response.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown websocket stream: response=%v err=%v, want HTTP 404", response, err)
	}
	response.Body.Close()

	body := `{"url":"rtsp://127.0.0.1:8554/camera1"}`
	createdResponse := postJSON(t, server.URL+"/api/streams", body)
	var created dataResponse[stream.Info]
	if err := json.NewDecoder(createdResponse.Body).Decode(&created); err != nil {
		createdResponse.Body.Close()
		t.Fatal(err)
	}
	createdResponse.Body.Close()

	wsURL = "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/streams/" + created.Data.ID
	headers.Set("Origin", "https://not-allowed.example")
	_, response, err = websocket.DefaultDialer.Dial(wsURL, headers)
	if err == nil || response == nil || response.StatusCode != http.StatusForbidden {
		t.Fatalf("disallowed origin: response=%v err=%v, want HTTP 403", response, err)
	}
	response.Body.Close()
}

func TestMethodNotAllowedUsesJSONResponse(t *testing.T) {
	server, _ := newTestServer(t)
	response, err := http.Post(server.URL+"/health", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", response.StatusCode)
	}
	if response.Header.Get("Allow") != http.MethodGet {
		t.Fatalf("Allow header = %q, want GET", response.Header.Get("Allow"))
	}
}

func TestHTTPOriginPolicyAllowsConfiguredPreflightAndRejectsOtherOrigins(t *testing.T) {
	server, _ := newTestServer(t)

	request, err := http.NewRequest(http.MethodOptions, server.URL+"/api/streams", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", localOrigin)
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "content-type")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", response.StatusCode)
	}
	if response.Header.Get("Access-Control-Allow-Origin") != localOrigin {
		t.Fatalf("allowed origin header = %q, want %q", response.Header.Get("Access-Control-Allow-Origin"), localOrigin)
	}

	request, err = http.NewRequest(http.MethodGet, server.URL+"/api/streams", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", "https://not-allowed.example")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("disallowed origin status = %d, want 403", response.StatusCode)
	}
	if response.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("disallowed origin received an Access-Control-Allow-Origin header")
	}
}

func newTestServer(t *testing.T) (*httptest.Server, *stream.Manager) {
	t.Helper()
	policy, err := stream.NewURLPolicy("development", nil)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := stream.NewManager(context.Background(), stream.ManagerOptions{
		FFmpegPath:          "ffmpeg",
		MaxActiveStreams:    4,
		MaxViewersPerStream: 2,
		Policy:              policy,
		Logger:              slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(manager, []string{localOrigin}, []string{localOrigin}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = manager.Close(ctx)
		server.Close()
	})
	return server, manager
}

func postJSON(t *testing.T, target, body string) *http.Response {
	t.Helper()
	response, err := http.Post(target, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
