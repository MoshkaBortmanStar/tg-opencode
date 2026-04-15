// Package telegram реализует бота для Telegram.
//
// Использует long polling — бот сам подключается к Telegram API,
// никакого входящего HTTP-сервера. Это значит:
// - Не нужно открывать порты на файрволе
// - Не нужен публичный IP или домен
// - Работает за NAT, за VPN — откуда угодно
package telegram

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dev.moshkabortman/tg-opencode/internal/config"
	"github.com/dev.moshkabortman/tg-opencode/internal/opencode"

	tele "gopkg.in/telebot.v3"
)

// userContext хранит настройки пользователя между командами.
type userContext struct {
	WorkingDir string
	Agent      string
}

// Bot — Telegram-бот со ссылкой на конфигурацию и менеджер процессов OpenCode.
type Bot struct {
	bot     *tele.Bot
	cfg     *config.Config
	pm      *opencode.ProcessManager
	active  map[int64]*opencode.Session // chatID → активная сессия
	context map[int64]*userContext      // chatID → настройки пользователя
	mu      sync.Mutex
}

// NewBot создаёт нового бота.
func NewBot(cfg *config.Config, pm *opencode.ProcessManager) (*Bot, error) {
	pref := tele.Settings{
		Token:  cfg.Telegram.BotToken,
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
	}

	b, err := tele.NewBot(pref)
	if err != nil {
		return nil, fmt.Errorf("failed to create telegram bot: %w", err)
	}

	return &Bot{
		bot:     b,
		cfg:     cfg,
		pm:      pm,
		active:  make(map[int64]*opencode.Session),
		context: make(map[int64]*userContext),
	}, nil
}

// getUserContext возвращает настройки пользователя (или создаёт дефолтные).
func (b *Bot) getUserContext(chatID int64) *userContext {
	b.mu.Lock()
	defer b.mu.Unlock()

	ctx, ok := b.context[chatID]
	if !ok {
		ctx = &userContext{
			WorkingDir: b.cfg.OpenCode.WorkingDir,
		}
		b.context[chatID] = ctx
	}
	return ctx
}

// Start запускает бота — регистрирует обработчики команд и начинает polling.
func (b *Bot) Start() {
	b.registerHandlers()
	log.Println("[telegram] bot started, polling for messages...")
	b.bot.Start()
}

// Stop останавливает бота и убивает все активные сессии OpenCode.
func (b *Bot) Stop() {
	for chatID, session := range b.active {
		session.Kill()
		delete(b.active, chatID)
		log.Printf("[telegram] killed session for chat %d", chatID)
	}
	b.bot.Stop()
}

// registerHandlers привязывает функции к командам Telegram.
func (b *Bot) registerHandlers() {
	// Middleware: проверка chat_id по белому списку
	authMiddleware := func(next tele.HandlerFunc) tele.HandlerFunc {
		return func(c tele.Context) error {
			if !b.cfg.IsChatAllowed(c.Chat().ID) {
				log.Printf("[telegram] unauthorized access from chat_id=%d, ignored", c.Chat().ID)
				return nil
			}
			return next(c)
		}
	}

	b.bot.Use(authMiddleware)

	b.bot.Handle("/start", b.handleHelp)
	b.bot.Handle("/help", b.handleHelp)
	b.bot.Handle("/status", b.handleStatus)
	b.bot.Handle("/task", b.handleTask)
	b.bot.Handle("/cancel", b.handleCancel)
	b.bot.Handle("/dir", b.handleDir)
	b.bot.Handle("/agent", b.handleAgent)
	b.bot.Handle("/agents", b.handleAgent) // alias — то же самое что /agent без аргументов
	b.bot.Handle(tele.OnText, b.handleFollowUp)
}

// handleHelp показывает список доступных команд.
func (b *Bot) handleHelp(c tele.Context) error {
	uctx := b.getUserContext(c.Chat().ID)

	help := fmt.Sprintf(`/task <text> — run task in OpenCode
/dir <path> — set working directory
/dir — show current directory
/agents — list available agents
/agent <name> — select agent
/cancel — cancel current task
/status — show status
/help — this help

Current settings:
  Dir: %s
  Agent: %s`, uctx.WorkingDir, agentDisplay(uctx.Agent))
	return c.Send(help)
}

// handleDir устанавливает или показывает рабочую директорию.
func (b *Bot) handleDir(c tele.Context) error {
	path := strings.TrimSpace(c.Message().Payload)
	uctx := b.getUserContext(c.Chat().ID)

	if path == "" {
		return c.Send(fmt.Sprintf("Current dir: %s", uctx.WorkingDir))
	}

	// Expand ~ to home directory
	path = expandHome(path)

	// Проверяем что папка существует
	info, err := os.Stat(path)
	if err != nil {
		return c.Send(fmt.Sprintf("Error: %v", err))
	}
	if !info.IsDir() {
		return c.Send("Error: not a directory")
	}

	uctx.WorkingDir = path
	return c.Send(fmt.Sprintf("Working directory set to: %s", path))
}

// handleAgent показывает список агентов или устанавливает агента.
func (b *Bot) handleAgent(c tele.Context) error {
	agent := strings.TrimSpace(c.Message().Payload)
	uctx := b.getUserContext(c.Chat().ID)

	if agent == "" {
		agents := []string{
			"build — main coding agent (default)",
			"plan — planning agent",
			"explore — code exploration (read-only)",
			"general — general purpose",
			"karpathy-coder — full access agent",
		}
		current := uctx.Agent
		if current == "" {
			current = "build (default)"
		}
		list := strings.Join(agents, "\n")
		return c.Send(fmt.Sprintf("Current agent: %s\n\nAvailable agents:\n%s\n\nUse: /agent <name>", current, list))
	}

	uctx.Agent = agent
	return c.Send(fmt.Sprintf("Agent set to: %s", agent))
}

// handleStatus показывает текущее состояние.
func (b *Bot) handleStatus(c tele.Context) error {
	session, ok := b.active[c.Chat().ID]
	if !ok {
		return c.Send("No active session. Use /task to start one.")
	}

	output := session.GetOutput()
	status := fmt.Sprintf("Session active: %s\nOutput: %d chars",
		session.Duration(),
		len(output),
	)

	if len(output) > 0 {
		tail := output
		if len(tail) > 200 {
			tail = "..." + tail[len(tail)-200:]
		}
		status += "\n\nLast output:\n" + tail
	}

	return c.Send(status)
}

// handleTask запускает OpenCode с промптом.
func (b *Bot) handleTask(c tele.Context) error {
	prompt := c.Message().Payload
	if prompt == "" {
		return c.Send("Usage: /task <description>")
	}

	if _, ok := b.active[c.Chat().ID]; ok {
		return c.Send("Session already active. Use /cancel first.")
	}

	uctx := b.getUserContext(c.Chat().ID)

	session, err := b.pm.Start(opencode.StartOpts{
		Prompt: prompt,
		Dir:    uctx.WorkingDir,
		Agent:  uctx.Agent,
	})
	if err != nil {
		return c.Send(fmt.Sprintf("Failed to start: %v", err))
	}

	b.active[c.Chat().ID] = session

	agentInfo := ""
	if uctx.Agent != "" {
		agentInfo = fmt.Sprintf(" [%s]", uctx.Agent)
	}
	_ = c.Send(fmt.Sprintf("Task started%s: %s", agentInfo, truncate(prompt, 80)))

	go b.waitForCompletion(c.Chat().ID, session)

	return nil
}

// handleCancel убивает активную сессию OpenCode.
func (b *Bot) handleCancel(c tele.Context) error {
	session, ok := b.active[c.Chat().ID]
	if !ok {
		return c.Send("No active session.")
	}

	session.Kill()
	delete(b.active, c.Chat().ID)
	return c.Send("Task cancelled.")
}

// handleFollowUp обрабатывает обычные текстовые сообщения.
func (b *Bot) handleFollowUp(c tele.Context) error {
	if _, ok := b.active[c.Chat().ID]; ok {
		return c.Send("Session in progress. Use /cancel to stop or /status to check.")
	}
	return c.Send("No active session. Use /task <text> to start one.")
}

// waitForCompletion ждёт завершения OpenCode и отправляет результат.
func (b *Bot) waitForCompletion(chatID int64, session *opencode.Session) {
	defer delete(b.active, chatID)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ticker := time.NewTicker(time.Duration(b.cfg.Service.FlushInterval) * time.Second)
	defer ticker.Stop()

	done := make(chan struct{})
	var output string
	var err error

	go func() {
		output, err = session.Wait()
		close(done)
	}()

	for {
		select {
		case <-done:
			result := formatResult(output, err, session.Duration())
			_, sendErr := b.bot.Send(tele.ChatID(chatID), result)
			if sendErr != nil {
				log.Printf("[telegram] failed to send result to chat %d: %v", chatID, sendErr)
			}
			return

		case <-ticker.C:
			currentOutput := session.GetOutput()
			log.Printf("[telegram] chat %d: still working... %s (%d chars)",
				chatID, session.Duration(), len(currentOutput))
		case <-ctx.Done():
			return
		}
	}
}

// formatResult форматирует финальный результат для отправки в Telegram.
func formatResult(output string, err error, duration time.Duration) string {
	if err != nil {
		if output != "" {
			return fmt.Sprintf("Error after %s:\n\n%s\n\nError: %v", duration, truncate(output, 1500), err)
		}
		return fmt.Sprintf("Error: %v", err)
	}

	if output == "" {
		return fmt.Sprintf("Done in %s (no output)", duration)
	}

	maxLen := 4000
	if len(output) > maxLen {
		head := output[:2000]
		tail := output[len(output)-1500:]
		return fmt.Sprintf("Done in %s\n\n%s\n\n... (truncated) ...\n\n%s", duration, head, tail)
	}

	return fmt.Sprintf("Done in %s\n\n%s", duration, output)
}

// agentDisplay возвращает отображаемое имя агента.
func agentDisplay(agent string) string {
	if agent == "" {
		return "build (default)"
	}
	return agent
}

// expandHome заменяет ~ на домашнюю директорию.
func expandHome(path string) string {
	if strings.HasPrefix(path, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return strings.Replace(path, "~", home, 1)
	}
	return path
}

// truncate обрезает строку.
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// ParseChatIDs преобразует список строк в int64.
func ParseChatIDs(strs []string) ([]int64, error) {
	var ids []int64
	for _, s := range strs {
		id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid chat ID %q: %w", s, err)
		}
		ids = append(ids, id)
	}
	return ids, nil
}
