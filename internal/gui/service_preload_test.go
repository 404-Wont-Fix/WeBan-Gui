//go:build gui

package gui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hangone/WeBan/internal/config"
	"github.com/hangone/WeBan/internal/paths"
)

func TestPreloadRemovesDeletedAccounts(t *testing.T) {
	dir := t.TempDir()
	old := paths.ConfigPath
	paths.ConfigPath = filepath.Join(dir, "config.toml")
	t.Cleanup(func() { paths.ConfigPath = old })

	two := `[[account]]
tenant_name = "A大学"
username = "u1"
password = "p1"

[[account]]
tenant_name = "B大学"
username = "u2"
password = "p2"
`
	if err := os.WriteFile(paths.ConfigPath, []byte(two), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewService(config.CLI{}, false)
	s.preloadAccounts()
	if len(s.order) != 2 {
		t.Fatalf("初始账号数 = %d, want 2", len(s.order))
	}

	one := `[[account]]
tenant_name = "A大学"
username = "u1"
password = "p1"
`
	if err := os.WriteFile(paths.ConfigPath, []byte(one), 0o644); err != nil {
		t.Fatal(err)
	}
	s.preloadAccounts()
	if len(s.order) != 1 || s.order[0] != "u1" {
		t.Fatalf("删除后列表 = %v, want [u1]", s.order)
	}
}
