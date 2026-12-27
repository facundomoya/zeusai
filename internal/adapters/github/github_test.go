package github

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("zeusai 0.2.0")
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func releases(t *testing.T, handle http.HandlerFunc) Releases {
	server := httptest.NewServer(handle)
	t.Cleanup(server.Close)
	exe := filepath.Join(t.TempDir(), "zeusai.exe")
	if err := os.WriteFile(exe, []byte("installed"), 0o755); err != nil {
		t.Fatal(err)
	}
	return Releases{URL: server.URL, Exe: exe}
}

func TestLatestReadsTheReleaseTag(t *testing.T) {
	page := "/releases/tag/v0.2.0"
	r := releases(t, func(w http.ResponseWriter, req *http.Request) { http.Redirect(w, req, page, http.StatusFound) })

	if version, err := r.Latest(context.Background()); err != nil || version != "0.2.0" {
		t.Errorf("latest = %q, %v; want 0.2.0", version, err)
	}
	page = "/releases"
	if version, err := r.Latest(context.Background()); err == nil {
		t.Errorf("latest = %q, want an error when there are no releases", version)
	}
}

func TestInstallReplacesTheProgram(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	asked := ""
	r := releases(t, func(w http.ResponseWriter, req *http.Request) {
		asked = req.URL.Path
		http.ServeFile(w, req, self)
	})

	if err := r.Install(context.Background(), "0.2.0"); err != nil {
		t.Fatal(err)
	}

	if data, _ := os.ReadFile(r.Exe); len(data) < 1000 || !strings.HasPrefix(asked, "/releases/download/v0.2.0/zeusai-") {
		t.Errorf("asked %s and installed %d bytes", asked, len(data))
	}
	onlyTheProgram(t, r)
}

func TestInstallKeepsTheProgramWhenTheDownloadIsBad(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNotFound} {
		r := releases(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			fmt.Fprint(w, "not a program")
		})
		if err := r.Install(context.Background(), "0.2.0"); err == nil {
			t.Error("a bad download must fail")
		}
		if data, _ := os.ReadFile(r.Exe); string(data) != "installed" {
			t.Errorf("program = %q, want it untouched", data)
		}
		onlyTheProgram(t, r)
	}
}

func onlyTheProgram(t *testing.T, r Releases) {
	t.Helper()
	if files, _ := os.ReadDir(filepath.Dir(r.Exe)); len(files) != 1 {
		t.Errorf("files left = %v, want only the program", files)
	}
}
