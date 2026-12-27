package main

import (
	"context"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"zeusai/internal/ports"
	"zeusai/internal/ui"
)

const (
	checkTime   = 3 * time.Second
	installTime = 10 * time.Minute
)

func update(ctx context.Context, updater ports.Updater) (bool, error) {
	if _, released := numbers(version); !released {
		return false, nil
	}
	latest := ""
	err := ui.Wait("Looking for updates", func() error {
		ctx, cancel := context.WithTimeout(ctx, checkTime)
		defer cancel()
		latest, _ = updater.Latest(ctx)
		return nil
	})
	if err != nil || !newer(latest, version) {
		return false, err
	}
	var problem error
	for {
		accepted, err := ui.AskUpdate(version, latest, problem)
		if err != nil || !accepted {
			return false, err
		}
		if err := ui.Wait("Updating Zeus", func() error {
			ctx, cancel := context.WithTimeout(ctx, installTime)
			defer cancel()
			problem = updater.Install(ctx, latest)
			return nil
		}); err != nil {
			return false, err
		}
		if problem == nil {
			return true, nil
		}
	}
}

func restart(exe string) error {
	cmd := exec.Command(exe)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func newer(latest, current string) bool {
	a, okA := numbers(latest)
	b, okB := numbers(current)
	return okA && okB && slices.Compare(a, b) > 0
}

func numbers(version string) ([]int, bool) {
	var list []int
	for _, part := range strings.Split(version, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, false
		}
		list = append(list, n)
	}
	return list, len(list) == 3
}
