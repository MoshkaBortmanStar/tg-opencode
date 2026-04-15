package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/dev.moshkabortman/tg-opencode/internal/config"
	"github.com/dev.moshkabortman/tg-opencode/internal/opencode"
	"github.com/dev.moshkabortman/tg-opencode/internal/telegram"
)

func main() {
	// CLI флаги
	configPath := flag.String("config", "config.yaml", "path to config file")
	version := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *version {
		fmt.Println("tg-opencode v0.1.0")
		os.Exit(0)
	}

	// Загружаем конфиг
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}
	log.Println("[main] config loaded from", *configPath)

	// Создаём менеджер процессов OpenCode
	pm := opencode.NewProcessManager(
		cfg.OpenCode.Binary,
		cfg.OpenCode.WorkingDir,
		cfg.OpenCode.Timeout,
	)

	// Создаём Telegram-бота
	bot, err := telegram.NewBot(cfg, pm)
	if err != nil {
		log.Fatalf("Failed to create bot: %v", err)
	}

	// Graceful shutdown: ловим SIGINT (Ctrl+C) и SIGTERM (kill)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-stop
		log.Printf("[main] received signal: %v, shutting down...", sig)
		bot.Stop()
		os.Exit(0)
	}()

	// Запускаем бота (блокирующий вызов)
	bot.Start()
}
