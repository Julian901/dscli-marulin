package lp

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUserInstalledStableChromePreferred(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("DSCLI_CHROME_PATH", "")
	path := filepath.Join(home, ".local/share/dscli-marulin/chrome/opt/google/chrome/chrome")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	got, err := findChrome()
	if err != nil || got != path {
		t.Fatal(got, err)
	}
}
func TestExplicitBrowserPathRespected(t *testing.T) {
	t.Setenv("DSCLI_CHROME_PATH", "/my/browser")
	got, err := findChrome()
	if err != nil || got != "/my/browser" {
		t.Fatal(got, err)
	}
}
