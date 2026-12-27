package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"zeusai/internal/adapters/cli"
	"zeusai/internal/ports"
)

var _ ports.Updater = Releases{}

type Releases struct {
	URL string
	Exe string
}

func (r Releases) Latest(ctx context.Context) (string, error) {
	os.Remove(r.old())
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, r.URL+"/releases/latest", nil)
	if err != nil {
		return "", err
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	page := resp.Header.Get("Location")
	if !strings.Contains(page, "/releases/tag/") {
		return "", errors.New("there are no releases")
	}
	return strings.TrimPrefix(path.Base(page), "v"), nil
}

func (r Releases) Install(ctx context.Context, version string) error {
	file, err := r.download(ctx, version)
	if err != nil {
		return err
	}
	defer os.Remove(file)
	if out, err := cli.Output(ctx, nil, file, "--version"); err != nil || strings.TrimSpace(out) != "zeusai "+version {
		return errors.New("the downloaded version does not run on this computer")
	}
	if err := os.Rename(r.Exe, r.old()); err != nil {
		return err
	}
	if err := os.Rename(file, r.Exe); err != nil {
		return errors.Join(err, os.Rename(r.old(), r.Exe))
	}
	os.Remove(r.old())
	return nil
}

func (r Releases) old() string { return r.Exe + ".old" }

func (r Releases) download(ctx context.Context, version string) (string, error) {
	extension := ""
	if runtime.GOOS == "windows" {
		extension = ".exe"
	}
	url := fmt.Sprintf("%s/releases/download/v%s/zeusai-%s-%s%s", r.URL, version, runtime.GOOS, runtime.GOARCH, extension)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the download failed: %s", resp.Status)
	}
	file, err := os.CreateTemp(filepath.Dir(r.Exe), "zeusai-*"+extension)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(file, resp.Body)
	if err = errors.Join(err, file.Close(), os.Chmod(file.Name(), 0o755)); err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}
