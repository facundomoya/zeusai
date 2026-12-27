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
	"zeusai/internal/adapters/clipboard"
	"zeusai/internal/adapters/codex"
	"zeusai/internal/adapters/copilot"
	"zeusai/internal/adapters/filepicker"
	"zeusai/internal/adapters/git"
	"zeusai/internal/adapters/github"
	"zeusai/internal/adapters/opencode"
	"zeusai/internal/adapters/sound"
	"zeusai/internal/adapters/storage/config"
	"zeusai/internal/adapters/storage/sqlite"
	"zeusai/internal/catalog"
	"zeusai/internal/core"
	"zeusai/internal/detector"
	"zeusai/internal/engine"
	"zeusai/internal/ports"
	"zeusai/internal/registry"
	"zeusai/internal/ui"
)

var (
	version     = "0.1.0-dev"
	releasesURL = "https://github.com/facundomoya/zeusai"
)

func main() {
	if err := run(); err != nil && !errors.Is(err, context.Canceled) {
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if isTerminal() {
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("find the program: %w", err)
		}
		updated, err := update(ctx, github.Releases{URL: releasesURL, Exe: exe})
		if err != nil {
			return err
		}
		if updated {
			return restart(exe)
		}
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
	providers.Register(codex.Provider{})
	providers.Register(opencode.Provider{})

	detect := detector.New(providers.All(), store)
	if !isTerminal() {
		return printProviders(cfg, providers.All(), scanInBackground(ctx, detect))
	}
	for {

		scan := scanInBackground(ctx, detect)
		choice, err := ui.RunStart(configured(cfg), player(cfg))
		if err != nil || choice == ui.StartQuit {
			return err
		}
		results, models, err := load(scan, providers.All())
		if err != nil {
			return err
		}
		if choice == ui.StartInit {
			quit, err := runMain(ctx, cfg, providers.All(), results, models, store)
			if err != nil || quit {
				return err
			}
			continue
		}
		for {
			var searchAgain bool
			if cfg, searchAgain, err = runSetup(ctx, cfg, providers.All(), results, models, configs, store); err != nil || !searchAgain {
				break
			}
			if results, models, err = load(func() ([]detector.Result, error) { return detect.Scan(ctx) }, providers.All()); err != nil {
				break
			}
		}
		if err != nil {
			return err
		}
	}
}

func load(scan func() ([]detector.Result, error), providers []ports.Provider) ([]detector.Result, []catalog.Model, error) {
	var results []detector.Result
	var models []catalog.Model
	err := ui.Wait("Getting your AIs ready", func() error {
		var err error
		if results, err = scan(); err != nil {
			return err
		}
		models, err = allModels(providers, results)
		return err
	})
	return results, models, err
}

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

func isTerminal() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

func player(cfg core.Config) ports.SoundPlayer {
	if cfg.SoundOff {
		return nil
	}
	return sound.Player{}
}

func configured(cfg core.Config) bool {
	for _, pc := range cfg.Providers {
		if pc.Enabled {
			return true
		}
	}
	return false
}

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

func providerRows(cfg core.Config, providers []ports.Provider, results []detector.Result) []ui.ProviderRow {
	rows := make([]ui.ProviderRow, len(results))
	for i, r := range results {
		if pc, known := cfg.Providers[providers[i].ID()]; known && !pc.Enabled {
			r.State.Status = core.StatusDisabled
		}
		rows[i] = ui.ProviderRow{ID: providers[i].ID(), Name: r.Name, Website: providers[i].Website(), State: r.State}
	}
	return rows
}

func runMain(ctx context.Context, cfg core.Config, providers []ports.Provider, results []detector.Result, models []catalog.Model, store *sqlite.Store) (bool, error) {
	workDir, err := os.Getwd()
	if err != nil {
		return true, fmt.Errorf("find current folder: %w", err)
	}
	info := ui.AppInfo{Version: version, Folder: workDir, Providers: providerRows(cfg, providers, results), Clipboard: clipboard.Clipboard{}, Files: filepicker.Picker{}}
	on := func(id string) bool { return cfg.Providers[id].Enabled }
	if list := candidates(providers, results, models, on); len(list) > 0 {
		info.Tasks = engine.New(store, store, git.Git{}, workDir, list, cfg.Tasks)
	}
	return ui.RunApp(ctx, info)
}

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

func loadConfig(store ports.ConfigStore) (core.Config, error) {
	cfg, err := store.Load()
	if !errors.Is(err, core.ErrNotFound) {
		return cfg, err
	}
	cfg = core.DefaultConfig()
	return cfg, store.Save(cfg)
}
