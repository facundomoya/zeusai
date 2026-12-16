// Command zeusai routes each task to the best AI the user already has.
// main is the only place that knows every piece and wires them together.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"

	"zeusai/internal/adapters/antigravity"
	"zeusai/internal/adapters/apiagent"
	"zeusai/internal/adapters/claude"
	"zeusai/internal/adapters/codex"
	"zeusai/internal/adapters/copilot"
	"zeusai/internal/adapters/gemini"
	"zeusai/internal/adapters/opencode"
	"zeusai/internal/adapters/storage/config"
	"zeusai/internal/adapters/storage/keyring"
	"zeusai/internal/adapters/storage/sqlite"
	"zeusai/internal/core"
	"zeusai/internal/detector"
	"zeusai/internal/engine"
	"zeusai/internal/ports"
	"zeusai/internal/registry"
	"zeusai/internal/ui"
)

const version = "0.1.0-dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	showVersion := flag.Bool("version", false, "Show version")
	flag.Parse()
	if *showVersion {
		fmt.Println("zeusai", version)
		return nil
	}

	dir, err := dataDir()
	if err != nil {
		return err
	}
	store, err := sqlite.Open(filepath.Join(dir, "zeusai.db"))
	if err != nil {
		return err
	}
	defer store.Close()

	configs := config.New(filepath.Join(dir, "config.yaml"))
	cfg, err := loadConfig(configs)
	if err != nil {
		return err
	}

	var providers registry.Registry
	providers.Register(claude.Provider{})
	providers.Register(copilot.Provider{})
	providers.Register(antigravity.Provider{})
	providers.Register(gemini.Provider{})
	providers.Register(codex.Provider{})
	providers.Register(opencode.Provider{})
	for _, p := range apiagent.All(keyring.Store{}) {
		providers.Register(p)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	fmt.Print(ui.Logo)
	fmt.Printf(" AI task router  %s\n\n", version)
	fmt.Println(" Scanning providers...")
	fmt.Println()

	results, err := detector.New(providers.All(), store).Scan(ctx)
	if err != nil {
		return err
	}
	if needsSetup(cfg, providers.All()) && isTerminal() {
		if cfg, err = runSetup(ctx, cfg, providers.All(), results, configs, store); err != nil {
			return err
		}
	}
	for i, r := range results {
		if pc, known := cfg.Providers[providers.All()[i].ID()]; known && !pc.Enabled {
			r.State.Status = core.StatusDisabled
		}
		fmt.Println(ui.ProviderLine(r.Name, r.State))
	}

	fmt.Printf("\n Mode: %s    Priority: %s\n", cfg.Mode, cfg.Priority)

	p, runner, ok := pickRunner(cfg, providers.All(), results)
	if !ok {
		fmt.Println(ui.Error("No provider is ready to run tasks. Install or sign in to one above."))
		return nil
	}
	workDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("find current folder: %w", err)
	}
	tasks := engine.New(store)
	run := func(ctx context.Context, prompt string, out io.Writer) error {
		return tasks.Run(ctx, workDir, prompt, p, runner, out)
	}
	fmt.Println(" Type a task and press Enter. Type exit to quit.")
	promptLoop(ctx, os.Stdin, os.Stdout, p, run)
	return nil
}

// dataDir returns the folder for zeusai.db and config.yaml, creating it if needed.
func dataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find data folder: %w", err)
	}
	dir := filepath.Join(base, "zeusai")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create data folder: %w", err)
	}
	return dir, nil
}

// loadConfig returns the saved config, or creates the default one on first run.
func loadConfig(store ports.ConfigStore) (core.Config, error) {
	cfg, err := store.Load()
	if !errors.Is(err, core.ErrNotFound) {
		return cfg, err
	}
	cfg = core.DefaultConfig()
	return cfg, store.Save(cfg)
}
