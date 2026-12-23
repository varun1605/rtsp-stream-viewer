package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"example.com/rtsp-stream-viewer/backend/internal/stream"
)

type API struct {
	manager  *stream.Manager
	logger   *slog.Logger
	origins  map[string]struct{}
	upgrader websocket.Upgrader
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorResponse struct {
	Error apiError `json:"error"`
}

type dataResponse[T any] struct {
	Data T `json:"data"`
}

type createStreamRequest struct {
	URL string `json:"url"`
}

type streamsResponse struct {
	Streams []stream.Info `json:"streams"`
}

func NewHandler(manager *stream.Manager, allowedHTTPOrigins, allowedWebSocketOrigins []string, logger *slog.Logger) (http.Handler, error) {
	if manager == nil {
		return nil, errors.New("stream manager is required")
	}
	if logger == nil {
		logger = slog.Default()
	}

	httpOrigins, err := originSet(allowedHTTPOrigins)
	if err != nil {
		return nil, err
	}
	webSocketOrigins, err := originSet(allowedWebSocketOrigins)
	if err != nil {
		return nil, err
	}

	api := &API{
		manager: manager,
		logger:  logger,
		origins: webSocketOrigins,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			CheckOrigin: func(request *http.Request) bool {
				_, ok := webSocketOrigins[normalizeRequestOrigin(request.Header.Get("Origin"))]
				return ok
			},
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", api.health)
	mux.HandleFunc("/api/streams", api.streamCollection)
	mux.HandleFunc("/api/streams/{id}", api.streamItem)
	mux.HandleFunc("/ws/streams/{id}", api.webSocket)
	mux.HandleFunc("/", api.notFound)
	return withHTTPOriginPolicy(httpOrigins, mux), nil
}

func originSet(values []string) (map[string]struct{}, error) {
	origins := make(map[string]struct{}, len(values))
	for _, origin := range values {
		normalized, err := normalizeOrigin(origin)
		if err != nil {
			return nil, err
		}
		origins[normalized] = struct{}{}
	}
	return origins, nil
}

func withHTTPOriginPolicy(allowed map[string]struct{}, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}

		normalized := normalizeRequestOrigin(origin)
		if _, ok := allowed[normalized]; normalized == "" || !ok {
			writeError(w, http.StatusForbidden, "origin_not_allowed", "This HTTP origin is not allowed.")
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", normalized)
		w.Header().Add("Vary", "Origin")

		if r.Method != http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}

		requestedMethod := strings.ToUpper(strings.TrimSpace(r.Header.Get("Access-Control-Request-Method")))
		if requestedMethod != http.MethodGet && requestedMethod != http.MethodPost && requestedMethod != http.MethodDelete {
			writeError(w, http.StatusForbidden, "cors_method_not_allowed", "This cross-origin HTTP method is not allowed.")
			return
		}
		for _, header := range strings.Split(r.Header.Get("Access-Control-Request-Headers"), ",") {
			header = strings.TrimSpace(header)
			if header != "" && !strings.EqualFold(header, "Content-Type") {
				writeError(w, http.StatusForbidden, "cors_header_not_allowed", "This cross-origin HTTP header is not allowed.")
				return
			}
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
	})
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, dataResponse[map[string]string]{
		Data: map[string]string{"status": "ok"},
	})
}

func (a *API) streamCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, dataResponse[streamsResponse]{
			Data: streamsResponse{Streams: a.manager.List()},
		})
	case http.MethodPost:
		a.createStream(w, r)
	default:
		methodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (a *API) createStream(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var request createStreamRequest
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must be a JSON object containing a URL.")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_json", "Request body must contain exactly one JSON object.")
		return
	}

	info, err := a.manager.Add(request.URL)
	if err != nil {
		a.writeStreamError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, dataResponse[stream.Info]{Data: info})
}

func (a *API) streamItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		methodNotAllowed(w, http.MethodDelete)
		return
	}
	id := r.PathValue("id")
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := a.manager.Delete(ctx, id); err != nil {
		a.writeStreamError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, dataResponse[map[string]string]{
		Data: map[string]string{"id": id, "status": "deleted"},
	})
}

func (a *API) webSocket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if !websocket.IsWebSocketUpgrade(r) {
		writeError(w, http.StatusBadRequest, "websocket_required", "This endpoint requires a WebSocket connection.")
		return
	}
	if _, ok := a.origins[normalizeRequestOrigin(r.Header.Get("Origin"))]; !ok {
		writeError(w, http.StatusForbidden, "origin_not_allowed", "This WebSocket origin is not allowed.")
		return
	}

	id := r.PathValue("id")
	subscription, err := a.manager.Subscribe(r.Context(), id)
	if err != nil {
		a.writeStreamError(w, err)
		return
	}

	connection, err := a.upgrader.Upgrade(w, r, nil)
	if err != nil {
		subscription.Close()
		a.logger.Warn("WebSocket upgrade failed", "stream_id", id, "error", err)
		return
	}
	defer connection.Close()
	defer subscription.Close()

	readDone := make(chan struct{})
	// This goroutine only reads; the handler loop below is the connection's sole writer.
	go readWebSocket(connection, readDone)

	pingTicker := time.NewTicker(webSocketPingInterval)
	defer pingTicker.Stop()

	for {
		select {
		case frame, open := <-subscription.Frames:
			if !open {
				code, reason := websocket.CloseNormalClosure, "stream stopped"
				if _, exists := a.manager.Get(id); !exists {
					code, reason = websocket.CloseGoingAway, "stream removed"
				} else if info, exists := a.manager.Get(id); exists && info.Status == stream.StatusFailed {
					code, reason = websocket.CloseInternalServerErr, "stream failed"
				}
				writeWebSocketClose(connection, code, reason)
				return
			}
			_ = connection.SetWriteDeadline(time.Now().Add(webSocketWriteTimeout))
			if err := connection.WriteMessage(websocket.BinaryMessage, frame); err != nil {
				return
			}
		case <-readDone:
			return
		case <-r.Context().Done():
			return
		case <-pingTicker.C:
			if err := connection.WriteControl(
				websocket.PingMessage,
				nil,
				time.Now().Add(webSocketWriteTimeout),
			); err != nil {
				return
			}
		}
	}
}

func (a *API) notFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "not_found", "Endpoint not found.")
}

func (a *API) writeStreamError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, stream.ErrInvalidRTSPURL):
		writeError(w, http.StatusBadRequest, "invalid_rtsp_url", "A valid RTSP or RTSPS URL is required.")
	case errors.Is(err, stream.ErrRTSPSourceNotAllowed):
		writeError(w, http.StatusForbidden, "source_not_allowed", "This RTSP source is not allowed by the server policy.")
	case errors.Is(err, stream.ErrDuplicateStream):
		writeError(w, http.StatusConflict, "duplicate_stream", "This RTSP source is already registered.")
	case errors.Is(err, stream.ErrStreamNotFound):
		writeError(w, http.StatusNotFound, "stream_not_found", "Stream not found.")
	case errors.Is(err, stream.ErrStreamLimit), errors.Is(err, stream.ErrActiveStreamLimit), errors.Is(err, stream.ErrViewerLimit):
		writeError(w, http.StatusTooManyRequests, "resource_limit", "The configured stream or viewer limit has been reached.")
	case errors.Is(err, stream.ErrFFmpegStart), errors.Is(err, stream.ErrStreamUnavailable):
		writeError(w, http.StatusBadGateway, "stream_start_failed", "The stream could not be started.")
	case errors.Is(err, stream.ErrStartupTimeout):
		writeError(w, http.StatusGatewayTimeout, "stream_start_timeout", "The stream did not produce video before the startup deadline.")
	case errors.Is(err, stream.ErrManagerClosed):
		writeError(w, http.StatusServiceUnavailable, "server_shutting_down", "The stream service is shutting down.")
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "operation_timeout", "The operation did not complete before its deadline.")
	case errors.Is(err, context.Canceled):
		writeError(w, http.StatusServiceUnavailable, "request_canceled", "The request was canceled.")
	default:
		a.logger.Error("stream request failed", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "The request could not be completed.")
	}
}

func normalizeOrigin(origin string) (string, error) {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || parsed.User != nil ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("WebSocket origins must be exact http or https origins")
	}
	return strings.ToLower(parsed.Scheme + "://" + parsed.Host), nil
}

func normalizeRequestOrigin(origin string) string {
	normalized, err := normalizeOrigin(origin)
	if err != nil {
		return ""
	}
	return normalized
}

func readWebSocket(connection *websocket.Conn, done chan<- struct{}) {
	defer close(done)
	connection.SetReadLimit(1024)
	_ = connection.SetReadDeadline(time.Now().Add(webSocketPongWait))
	connection.SetPongHandler(func(string) error {
		return connection.SetReadDeadline(time.Now().Add(webSocketPongWait))
	})
	for {
		if _, _, err := connection.ReadMessage(); err != nil {
			return
		}
	}
}

func writeWebSocketClose(connection *websocket.Conn, code int, reason string) {
	_ = connection.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(code, reason),
		time.Now().Add(webSocketWriteTimeout),
	)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{
		Error: apiError{Code: code, Message: message},
	})
}

func methodNotAllowed(w http.ResponseWriter, methods ...string) {
	w.Header().Set("Allow", strings.Join(methods, ", "))
	writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
}

const (
	webSocketPingInterval = 25 * time.Second
	webSocketPongWait     = 60 * time.Second
	webSocketWriteTimeout = 5 * time.Second
)
