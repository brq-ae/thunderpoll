package store

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestOldBackupsAreDeleted(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.DropBackups(time.Now()); err != nil {
		t.Fatalf("with no backups yet: %v", err)
	}
	if err := s.backup(context.Background(), dir, 6); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "backups")
	made, _ := filepath.Glob(filepath.Join(folder, "*.db"))
	if len(made) != 1 {
		t.Fatalf("backups = %v", made)
	}
	keep := []string{"before-update-v5-20261120-120000.000.db", "before-update-v5-mine.db", "my-own-20200101-000000.000.db", filepath.Base(made[0])}
	old := []string{"before-update-v2-20261120-115959.999.db", "before-update-v12-20200101-000000.000.db"}
	for _, n := range append(keep[:3:3], old...) {
		if err := os.WriteFile(filepath.Join(folder, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DropBackups(time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range left {
		names = append(names, f.Name())
	}
	slices.Sort(keep)
	if !slices.Equal(names, keep) {
		t.Errorf("left = %v, want %v", names, keep)
	}
}
