// Command zeusai routes each task to the best AI the user already has.
// main is the only place that knows every piece and wires them together.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/charmbracelet/x/term"

	"zeusai/internal/adapters/antigravity"
	"zeusai/internal/adapters/claude"
	"zeusai/internal/adapters/codex"
	"zeusai/internal/adapters/copilot"
	"zeusai/internal/adapters/gemini"
	"zeusai/internal/adapters/opencode"
	"zeusai/internal/adapters/storage/config"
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
	if flag.NArg() > 0 {
		return fmt.Errorf("zeusai takes no commands: type zeusai and choose init or config")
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
	// API keys join once Zeus runs tasks through its own agent (phase 8).

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	detect := detector.New(providers.All(), store)
	if !isTerminal() {
		return printProviders(cfg, providers.All(), scanInBackground(ctx, detect))
	}
	for {
		// The AIs are checked again every time, while the start screen is open,
		// so an AI installed or signed in meanwhile is found and choosing feels instant.
		scan := scanInBackground(ctx, detect)
		choice, err := ui.RunStart(configured(cfg))
		if err != nil || choice == ui.StartQuit {
			return err
		}
		results, err := scan()
		if err != nil {
			return err
		}
		if choice == ui.StartInit {
			quit, err := runMain(ctx, cfg, providers.All(), results, store)
			if err != nil || quit {
				return err
			}
			continue
		}
		for {
			var searchAgain bool
			if cfg, searchAgain, err = runSetup(ctx, cfg, providers.All(), results, configs, store); err != nil || !searchAgain {
				break
			}
			fmt.Println(" Searching for AIs...")
			if results, err = detect.Scan(ctx); err != nil {
				break
			}
		}
		if err != nil {
			return err
		}
	}
}

// scanInBackground starts checking the AIs and returns a function that waits for the result.
func scanInBackground(ctx context.Context, d *detector.Detector) func() ([]detector.Result, error) {
	done := make(chan struct{})
	var results []detector.Result
	var err error
	go func() {
		results, err = d.Scan(ctx)
		close(done)
	}()
	return func() ([]detector.Result, error) {
		<-done
		return results, err
	}
}

// isTerminal reports whether Zeus runs in an interactive console.
// A plain file-mode check is not enough: on Windows the null device looks like a console.
func isTerminal() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

// configured reports whether config was saved with at least one AI turned on.
func configured(cfg core.Config) bool {
	for _, pc := range cfg.Providers {
		if pc.Enabled {
			return true
		}
	}
	return false
}

// printProviders is all Zeus does without a console (a script or a pipe).
func printProviders(cfg core.Config, providers []ports.Provider, scan func() ([]detector.Result, error)) error {
	results, err := scan()
	if err != nil {
		return err
	}
	for _, r := range providerRows(cfg, providers, results) {
		fmt.Println(ui.ProviderLine(r.Name, r.State))
	}
	return nil
}

// providerRows are the AIs as the screens show them; AIs the user turned off show as disabled.
// results and providers are in the same order, as the detector returns them.
func providerRows(cfg core.Config, providers []ports.Provider, results []detector.Result) []ui.ProviderRow {
	rows := make([]ui.ProviderRow, len(results))
	for i, r := range results {
		if pc, known := cfg.Providers[providers[i].ID()]; known && !pc.Enabled {
			r.State.Status = core.StatusDisabled
		}
		rows[i] = ui.ProviderRow{Name: r.Name, Website: providers[i].Website(), State: r.State}
	}
	return rows
}

// runMain opens the main screen, where the user works on tasks.
// It reports whether the user quit Zeus rather than going back to the start screen.
func runMain(ctx context.Context, cfg core.Config, providers []ports.Provider, results []detector.Result, store *sqlite.Store) (bool, error) {
	models, err := allModels(providers, results)
	if err != nil {
		return true, err
	}
	workDir, err := os.Getwd()
	if err != nil {
		return true, fmt.Errorf("find current folder: %w", err)
	}
	info := ui.AppInfo{Version: version, Folder: workDir, Providers: providerRows(cfg, providers, results)}
	on := func(id string) bool { return cfg.Providers[id].Enabled }
	if list := candidates(providers, results, models, on); len(list) > 0 {
		info.Tasks = engine.New(store, workDir, list, cfg.Tasks)
	}
	return ui.RunApp(ctx, info)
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
