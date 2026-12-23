package stream

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"time"
)

var credentialsInURL = regexp.MustCompile(`(?i)(rtsps?://)[^\s/@]+@`)

func (s *managedStream) runFFmpeg(run *processRun) {
	command := exec.CommandContext(run.context, s.manager.ffmpegPath, ffmpegArgs(s.source)...)
	command.WaitDelay = 2 * time.Second
	command.Cancel = func() error {
		if command.Process == nil {
			return os.ErrProcessDone
		}
		return command.Process.Signal(os.Interrupt)
	}

	stdout, err := command.StdoutPipe()
	if err != nil {
		s.failToStart(run, err)
		return
	}
	stderr, err := command.StderrPipe()
	if err != nil {
		_ = stdout.Close()
		s.failToStart(run, err)
		return
	}
	if err := command.Start(); err != nil {
		_ = stdout.Close()
		_ = stderr.Close()
		s.failToStart(run, err)
		return
	}
	run.startedOnce.Do(func() { close(run.started) })

	stderrDone := make(chan struct{})
	go func() {
		defer close(stderrDone)
		drainFFmpegStderr(stderr, s.manager.logger, s.id)
	}()

	buffer := make([]byte, frameChunkSize)
	var readErr error
	for {
		n, err := stdout.Read(buffer)
		if n > 0 {
			s.broadcast(run, buffer[:n])
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				readErr = err
			}
			break
		}
	}

	waitErr := command.Wait()
	<-stderrDone

	var processErr error
	if run.context.Err() == nil {
		processErr = errors.Join(readErr, waitErr)
		if processErr == nil {
			processErr = errors.New("FFmpeg exited unexpectedly")
		}
	}
	s.finishRun(run, processErr)
}

func (s *managedStream) failToStart(run *processRun, err error) {
	run.startErr = err
	run.startedOnce.Do(func() { close(run.started) })
	s.finishRun(run, err)
}

func ffmpegArgs(source string) []string {
	return []string{
		"-hide_banner",
		"-nostdin",
		"-loglevel", "warning",
		"-rtsp_transport", "tcp",
		"-timeout", "5000000",
		"-i", source,
		"-an",
		"-vf", "scale=640:360:force_original_aspect_ratio=decrease,pad=640:360:(ow-iw)/2:(oh-ih)/2,fps=25",
		"-c:v", "mpeg1video",
		"-pix_fmt", "yuv420p",
		"-r", "25",
		"-b:v", "800k",
		"-bf", "0",
		"-g", "25",
		"-threads", "1",
		"-muxdelay", "0",
		"-muxpreload", "0",
		"-flush_packets", "1",
		"-f", "mpegts",
		"pipe:1",
	}
}

func redactCredentials(message string) string {
	return credentialsInURL.ReplaceAllString(message, "${1}<redacted>@")
}

type stderrLineWriter struct {
	logger    interface{ Warn(string, ...any) }
	streamID  string
	line      bytes.Buffer
	truncated bool
	mu        sync.Mutex
}

func (w *stderrLineWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	const maxLineLength = 4096
	for _, value := range data {
		if value == '\n' {
			w.flushLine()
			continue
		}
		if w.line.Len() < maxLineLength {
			_ = w.line.WriteByte(value)
		} else {
			w.truncated = true
		}
	}
	return len(data), nil
}

func (w *stderrLineWriter) flushLine() {
	message := redactCredentials(w.line.String())
	if w.truncated {
		message += " [truncated]"
	}
	if message != "" {
		w.logger.Warn("FFmpeg diagnostic", "stream_id", w.streamID, "message", message)
	}
	w.line.Reset()
	w.truncated = false
}

func drainFFmpegStderr(stderr io.Reader, logger interface{ Warn(string, ...any) }, streamID string) {
	writer := &stderrLineWriter{logger: logger, streamID: streamID}
	if _, err := io.Copy(writer, stderr); err != nil {
		logger.Warn("could not read FFmpeg diagnostics", "stream_id", streamID, "error", fmt.Sprint(err))
	}
	writer.mu.Lock()
	writer.flushLine()
	writer.mu.Unlock()
}
