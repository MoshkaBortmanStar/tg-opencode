//go:build windows

package opencode

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/UserExistsError/conpty"
)

// Start запускает новую сессию OpenCode через Windows ConPty.
func (pm *ProcessManager) Start(opts StartOpts) (*Session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), pm.timeout)

	// Собираем командную строку
	cmdLine := pm.binary + " run"
	if opts.Agent != "" {
		cmdLine += " --agent " + opts.Agent
	}
	if opts.Dir != "" {
		cmdLine += " --dir " + opts.Dir
	}
	cmdLine += " " + opts.Prompt

	// Windows ConPty — виртуальный терминал
	cpty, err := conpty.Start(cmdLine)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to start opencode: %w", err)
	}

	session := &Session{
		cmd:       nil, // ConPty manages the process
		ptmx:      cpty,
		done:      make(chan struct{}),
		ctx:       ctx,
		cancel:    cancel,
		startedAt: time.Now(),
	}

	go readOutput(session, cpty)

	workingDir := pm.workingDir
	if opts.Dir != "" {
		workingDir = opts.Dir
	}

	log.Printf("[opencode] started: agent=%s dir=%s prompt=%s",
		opts.Agent, workingDir, truncate(opts.Prompt, 50))

	return session, nil
}

// Wait ждёт завершения и возвращает вывод.
func (s *Session) Wait() (string, error) {
	<-s.done

	s.cancel()
	s.ptmx.Close()

	s.mu.Lock()
	output := s.output.String()
	s.mu.Unlock()

	if s.ctx.Err() == context.DeadlineExceeded {
		return output, fmt.Errorf("opencode timed out after %v", time.Since(s.startedAt).Round(time.Second))
	}

	return output, nil
}

// Kill принудительно завершает процесс.
func (s *Session) Kill() {
	s.cancel()
	s.ptmx.Close()
}
