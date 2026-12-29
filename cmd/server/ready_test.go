package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStorage(t *testing.T) {
	dir := t.TempDir()
	if err := checkStorage(dir); err != nil {
		t.Fatal(err)
	}
	if err := checkStorage(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing volume reported ready")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("probe left files: %v, %v", files, err)
	}
}

func TestMissingConfig(t *testing.T) {
	t.Setenv("PGDATABASE", "")
	if checkReady(t.Context()) == nil {
		t.Fatal("missing database reported ready")
	}
}
