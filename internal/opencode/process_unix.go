//go:build !windows

package opencode

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"time"

	"github.com/creack/pty"
)

// Start запускает новую сессию OpenCode через Unix PTY.
func (pm *ProcessManager) Start(opts StartOpts) (*Session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), pm.timeout)

	args := []string{"run"}
	if opts.Agent != "" {
		args = append(args, "--agent", opts.Agent)
	}
	if opts.Dir != "" {
		args = append(args, "--dir", opts.Dir)
	}
	args = append(args, opts.Prompt)

	cmd := exec.CommandContext(ctx, pm.binary, args...)

	workingDir := pm.workingDir
	if opts.Dir != "" {
		workingDir = opts.Dir
	}
	cmd.Dir = workingDir

	ptmx, err := pty.Start(cmd)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to start opencode with PTY: %w", err)
	}

	session := &Session{
		cmd:       cmd,
		ptmx:      ptmx,
		done:      make(chan struct{}),
		ctx:       ctx,
		cancel:    cancel,
		startedAt: time.Now(),
	}

	go readOutput(session, ptmx)

	log.Printf("[opencode] started: agent=%s dir=%s prompt=%s",
		opts.Agent, workingDir, truncate(opts.Prompt, 50))

	return session, nil
}

// Wait ждёт завершения процесса и возвращает весь вывод.
func (s *Session) Wait() (string, error) {
	err := s.cmd.Wait()
	s.cancel()
	s.ptmx.Close()

	<-s.done

	s.mu.Lock()
	output := s.output.String()
	s.mu.Unlock()

	if err != nil {
		if s.ctx.Err() == context.DeadlineExceeded {
			return output, fmt.Errorf("opencode timed out after %v", time.Since(s.startedAt).Round(time.Second))
		}
		return output, fmt.Errorf("opencode exited with error: %w", err)
	}

	return output, nil
}

// Kill принудительно завершает процесс OpenCode.
func (s *Session) Kill() {
	s.cancel()
	s.cmd.Process.Kill()
	s.ptmx.Close()
}
