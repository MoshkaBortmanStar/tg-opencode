// Package opencode управляет процессом OpenCode через PTY (псевдотерминал).
//
// OpenCode — это TUI-приложение, но "opencode run" работает в неинтерактивном режиме.
// Через PTY получаем полный вывод с ANSI-кодами, которые затем очищаем.
package opencode

import (
	"context"
	"io"
	"log"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Session — одна активная сессия OpenCode.
type Session struct {
	cmd       *exec.Cmd
	ptmx      io.ReadCloser
	output    strings.Builder
	mu        sync.Mutex
	done      chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc
	startedAt time.Time
}

// ProcessManager создаёт и управляет сессиями OpenCode.
type ProcessManager struct {
	binary     string
	workingDir string
	timeout    time.Duration
}

// NewProcessManager создаёт менеджер с путём к бинарнику и рабочей папкой.
func NewProcessManager(binary, workingDir string, timeoutSec int) *ProcessManager {
	return &ProcessManager{
		binary:     binary,
		workingDir: workingDir,
		timeout:    time.Duration(timeoutSec) * time.Second,
	}
}

// StartOpts — параметры запуска сессии OpenCode.
type StartOpts struct {
	Prompt string
	Dir    string
	Agent  string
}

// readOutput читает сырой поток в буфер сессии.
func readOutput(session *Session, reader io.Reader) {
	defer close(session.done)
	buf := make([]byte, 4096)
	for {
		n, readErr := reader.Read(buf)
		if n > 0 {
			cleaned := cleanANSI(string(buf[:n]))
			cleaned = strings.TrimSpace(cleaned)
			if cleaned != "" {
				session.mu.Lock()
				session.output.WriteString(cleaned)
				session.output.WriteString("\n")
				session.mu.Unlock()
			}
		}
		if readErr != nil {
			if readErr != io.EOF {
				log.Printf("[opencode] read error: %v", readErr)
			}
			return
		}
	}
}

// GetOutput возвращает текущий буфер вывода.
func (s *Session) GetOutput() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.output.String()
}

// Duration возвращает время, прошедшее с момента запуска.
func (s *Session) Duration() time.Duration {
	return time.Since(s.startedAt).Round(time.Second)
}

var ansiRegex = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]|\x1b\][^\x07]*\x07|\x1b\][^\x1b]*\x1b\\|\x1b[\(\)][B0UK]|\x1b[>=]|\r|\x0e|\x0f`)

func cleanANSI(s string) string {
	return ansiRegex.ReplaceAllString(s, "")
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
