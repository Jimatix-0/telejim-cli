package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/jamesbrown/telejim-cli/internal/config"
	"github.com/jamesbrown/telejim-cli/internal/telegram"
	"github.com/jamesbrown/telejim-cli/internal/tui"
)

func main() {
	mockFlag := flag.Bool("mock", false, "force mock mode (no Telegram connection)")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	if *mockFlag {
		cfg.Mock = true
	}
	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "hint: copy config.example.yaml → config.yaml, or set TELEJIM_MOCK=true\n\n")
		log.Fatalf("config: %v", err)
	}

	if err := os.MkdirAll(cfg.SessionDir, 0o700); err != nil {
		log.Fatalf("session dir: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	tgClient, tgEvents := telegram.NewClient(cfg)
	go tgClient.Run(ctx)

	program := tea.NewProgram(
		tui.NewModel(tgEvents, tgClient, cfg.Mock),
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)

	if _, err := program.Run(); err != nil {
		log.Fatalf("tui: %v", err)
	}

	stop()
}
