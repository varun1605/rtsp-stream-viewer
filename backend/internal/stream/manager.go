package stream

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"
)

var (
	ErrStreamNotFound    = errors.New("stream not found")
	ErrStreamLimit       = errors.New("stream limit reached")
	ErrDuplicateStream   = errors.New("stream source is already registered")
	ErrViewerLimit       = errors.New("viewer limit reached")
	ErrActiveStreamLimit = errors.New("active stream limit reached")
	ErrFFmpegStart       = errors.New("FFmpeg could not start")
	ErrStreamUnavailable = errors.New("stream is unavailable")
	ErrStartupTimeout    = errors.New("stream startup timed out")
	ErrManagerClosed     = errors.New("stream manager is closed")
)

type Status string

const (
	StatusIdle     Status = "idle"
	StatusStarting Status = "starting"
	StatusLive     Status = "live"
	StatusStopping Status = "stopping"
	StatusFailed   Status = "failed"
	StatusDeleted  Status = "deleted"
)

type Info struct {
	ID     string `json:"id"`
	Status Status `json:"status"`
}

type ManagerOptions struct {
	FFmpegPath          string
	MaxActiveStreams    int
	MaxViewersPerStream int
	StartupTimeout      time.Duration
	Policy              URLPolicy
	Logger              *slog.Logger
}

type Manager struct {
	mu                  sync.RWMutex
	streams             map[string]*managedStream
	activeProcesses     int
	closed              bool
	parentContext       context.Context
	ffmpegPath          string
	maxActiveStreams    int
	maxViewersPerStream int
	startupTimeout      time.Duration
	policy              URLPolicy
	logger              *slog.Logger
}

type managedStream struct {
	manager *Manager
	id      string
	source  string

	mu      sync.Mutex
	viewers map[*viewer]struct{}
	run     *processRun
	status  Status
	deleted bool
}

type viewer struct {
	frames chan []byte
}

// processRun is shared by every viewer attached to the same registered stream.
type processRun struct {
	context     context.Context
	cancel      context.CancelFunc
	started     chan struct{}
	startErr    error
	firstFrame  chan struct{}
	done        chan struct{}
	stopping    bool
	firstOnce   sync.Once
	startedOnce sync.Once
}

type Subscription struct {
	Frames <-chan []byte
	stream *managedStream
	viewer *viewer
	once   sync.Once
}

const (
	viewerQueueSize = 16
	frameChunkSize  = 32 * 1024
)

func NewManager(parent context.Context, options ManagerOptions) (*Manager, error) {
	if parent == nil {
		return nil, errors.New("parent context is required")
	}
	if options.FFmpegPath == "" {
		return nil, errors.New("FFMPEG_PATH must not be empty")
	}
	if options.MaxActiveStreams < 1 || options.MaxViewersPerStream < 1 {
		return nil, errors.New("stream and viewer limits must be positive")
	}
	if options.StartupTimeout <= 0 {
		options.StartupTimeout = 10 * time.Second
	}
	if options.Logger == nil {
		options.Logger = slog.Default()
	}

	return &Manager{
		streams:             make(map[string]*managedStream),
		parentContext:       parent,
		ffmpegPath:          options.FFmpegPath,
		maxActiveStreams:    options.MaxActiveStreams,
		maxViewersPerStream: options.MaxViewersPerStream,
		startupTimeout:      options.StartupTimeout,
		policy:              options.Policy,
		logger:              options.Logger,
	}, nil
}

func (m *Manager) Add(rawURL string) (Info, error) {
	source, err := m.policy.Validate(rawURL)
	if err != nil {
		return Info{}, err
	}

	id, err := newID()
	if err != nil {
		return Info{}, fmt.Errorf("generate stream ID: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Info{}, ErrManagerClosed
	}
	for _, existing := range m.streams {
		if existing.source == source {
			return Info{}, ErrDuplicateStream
		}
	}
	if len(m.streams) >= m.maxActiveStreams {
		return Info{}, ErrStreamLimit
	}

	stream := &managedStream{
		manager: m,
		id:      id,
		source:  source,
		viewers: make(map[*viewer]struct{}),
		status:  StatusIdle,
	}
	m.streams[id] = stream
	return Info{ID: id, Status: StatusIdle}, nil
}

func (m *Manager) Get(id string) (Info, bool) {
	m.mu.RLock()
	stream, ok := m.streams[id]
	m.mu.RUnlock()
	if !ok {
		return Info{}, false
	}
	return stream.info(), true
}

func (m *Manager) List() []Info {
	m.mu.RLock()
	streams := make([]*managedStream, 0, len(m.streams))
	for _, stream := range m.streams {
		streams = append(streams, stream)
	}
	m.mu.RUnlock()

	result := make([]Info, 0, len(streams))
	for _, stream := range streams {
		result = append(result, stream.info())
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func (m *Manager) Subscribe(ctx context.Context, id string) (*Subscription, error) {
	m.mu.RLock()
	stream, ok := m.streams[id]
	m.mu.RUnlock()
	if !ok {
		return nil, ErrStreamNotFound
	}
	return stream.subscribe(ctx)
}

func (m *Manager) Delete(ctx context.Context, id string) error {
	m.mu.Lock()
	stream, ok := m.streams[id]
	if ok {
		delete(m.streams, id)
	}
	m.mu.Unlock()
	if !ok {
		return ErrStreamNotFound
	}

	done := stream.remove()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) ActiveProcesses() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.activeProcesses
}

func (m *Manager) Close(ctx context.Context) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	streams := make([]*managedStream, 0, len(m.streams))
	for _, stream := range m.streams {
		streams = append(streams, stream)
	}
	m.streams = make(map[string]*managedStream)
	m.mu.Unlock()

	doneChannels := make([]<-chan struct{}, 0, len(streams))
	for _, stream := range streams {
		if done := stream.remove(); done != nil {
			doneChannels = append(doneChannels, done)
		}
	}
	for _, done := range doneChannels {
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (m *Manager) reserveProcess() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return ErrManagerClosed
	}
	if m.activeProcesses >= m.maxActiveStreams {
		return ErrActiveStreamLimit
	}
	m.activeProcesses++
	return nil
}

func (m *Manager) releaseProcess() {
	m.mu.Lock()
	m.activeProcesses--
	m.mu.Unlock()
}

func (s *managedStream) info() Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Info{ID: s.id, Status: s.status}
}

func (s *managedStream) subscribe(ctx context.Context) (*Subscription, error) {
	for {
		s.mu.Lock()
		if s.deleted {
			s.mu.Unlock()
			return nil, ErrStreamNotFound
		}
		if s.run != nil && s.run.stopping {
			done := s.run.done
			s.mu.Unlock()
			select {
			case <-done:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if len(s.viewers) >= s.manager.maxViewersPerStream {
			s.mu.Unlock()
			return nil, ErrViewerLimit
		}

		if s.run == nil {
			if err := s.manager.reserveProcess(); err != nil {
				s.mu.Unlock()
				return nil, err
			}
			runContext, cancel := context.WithCancel(s.manager.parentContext)
			s.run = &processRun{
				context:    runContext,
				cancel:     cancel,
				started:    make(chan struct{}),
				firstFrame: make(chan struct{}),
				done:       make(chan struct{}),
			}
			s.status = StatusStarting
			go s.runFFmpeg(s.run)
		}

		run := s.run
		newViewer := &viewer{frames: make(chan []byte, viewerQueueSize)}
		s.viewers[newViewer] = struct{}{}
		s.mu.Unlock()

		subscription := &Subscription{Frames: newViewer.frames, stream: s, viewer: newViewer}
		select {
		case <-run.started:
			if run.startErr != nil {
				subscription.Close()
				return nil, ErrFFmpegStart
			}
		case <-run.done:
			subscription.Close()
			if run.startErr != nil {
				return nil, ErrFFmpegStart
			}
			return nil, ErrStreamUnavailable
		case <-ctx.Done():
			subscription.Close()
			return nil, ctx.Err()
		}

		timer := time.NewTimer(s.manager.startupTimeout)
		select {
		case <-run.firstFrame:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return subscription, nil
		case <-run.done:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			subscription.Close()
			return nil, ErrStreamUnavailable
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			subscription.Close()
			return nil, ctx.Err()
		case <-timer.C:
			subscription.Close()
			return nil, ErrStartupTimeout
		}
	}
}

func (s *managedStream) remove() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deleted {
		if s.run != nil {
			return s.run.done
		}
		return nil
	}
	s.deleted = true
	s.status = StatusDeleted
	s.closeViewersLocked()
	if s.run == nil {
		return nil
	}
	s.run.cancel()
	return s.run.done
}

func (s *managedStream) removeViewer(target *viewer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.viewers[target]; !ok {
		return
	}
	delete(s.viewers, target)
	close(target.frames)
	if len(s.viewers) == 0 && s.run != nil && !s.run.stopping {
		s.status = StatusStopping
		s.run.stopping = true
		s.run.cancel()
	}
}

func (s *managedStream) broadcast(run *processRun, data []byte) {
	chunk := append([]byte(nil), data...)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run != run || s.deleted || run.stopping {
		return
	}
	run.firstOnce.Do(func() { close(run.firstFrame) })
	s.status = StatusLive
	for target := range s.viewers {
		select {
		case target.frames <- chunk:
		default:
			// A full bounded queue must not stall FFmpeg or grow memory without limit.
			delete(s.viewers, target)
			close(target.frames)
			s.manager.logger.Warn("dropping slow WebSocket viewer",
				"stream_id", s.id,
			)
		}
	}
	if len(s.viewers) == 0 {
		s.status = StatusStopping
		run.stopping = true
		run.cancel()
	}
}

func (s *managedStream) closeViewersLocked() {
	for target := range s.viewers {
		close(target.frames)
		delete(s.viewers, target)
	}
}

func (s *Subscription) Close() {
	if s == nil || s.stream == nil || s.viewer == nil {
		return
	}
	s.once.Do(func() {
		s.stream.removeViewer(s.viewer)
	})
}

func (s *managedStream) finishRun(run *processRun, runErr error) {
	run.startedOnce.Do(func() {
		run.startErr = runErr
		close(run.started)
	})

	s.mu.Lock()
	if s.run == run {
		run.stopping = true
		if runErr != nil && run.context.Err() == nil {
			s.status = StatusFailed
			s.manager.logger.Error("FFmpeg process failed",
				"stream_id", s.id,
				"error", runErr,
			)
			s.closeViewersLocked()
		} else if s.deleted {
			s.status = StatusDeleted
		} else if len(s.viewers) == 0 {
			s.status = StatusIdle
		}
	}
	s.mu.Unlock()

	s.manager.releaseProcess()

	s.mu.Lock()
	if s.run == run {
		s.run = nil
	}
	close(run.done)
	s.mu.Unlock()
}

func newID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(value[:]), nil
}
