// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"lanpaper/storage"
)

func TestBackupCommandSnapshotsTheDatabase(t *testing.T) {
	dir := t.TempDir()
	src := storage.DatabasePath(dir)
	store, err := storage.OpenSQLiteWallpaperStore(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetMetaValue(context.Background(), "backup_probe", "value-1"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(dir, "snapshot.db")
	var stdout, stderr bytes.Buffer
	if code := runBackup([]string{"-root", dir, dest}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	if _, err := os.Stat(dest); err != nil {
		t.Fatalf("snapshot missing: %v", err)
	}
	if info, err := os.Stat(dest); err == nil && info.Mode().Perm() != 0o600 {
		t.Fatalf("snapshot mode = %o, want 600", info.Mode().Perm())
	}

	// The snapshot must be a readable database with the same content.
	db, err := storage.OpenSQLiteConnection(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var value string
	if err := db.QueryRow(`SELECT value FROM meta WHERE key='backup_probe'`).Scan(&value); err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	if value != "value-1" {
		t.Fatalf("snapshot value = %q, want value-1", value)
	}
	var tables int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table'`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables < 5 { // wallpapers, history, playlist_items, rotations, sessions, meta
		t.Fatalf("snapshot has %d tables, want the full schema", tables)
	}
}

func TestBackupCommandRefusesBadUsage(t *testing.T) {
	dir := t.TempDir()

	var stdout, stderr bytes.Buffer
	if code := runBackup(nil, &stdout, &stderr); code != 2 {
		t.Fatalf("missing destination: exit %d, want 2", code)
	}

	stdout.Reset()
	stderr.Reset()
	if code := runBackup([]string{"-root", dir, filepath.Join(dir, "x.db")}, &stdout, &stderr); code != 1 {
		t.Fatalf("missing source: exit %d, want 1", code)
	}

	// An existing destination is refused without touching it.
	src := storage.DatabasePath(dir)
	store, err := storage.OpenSQLiteWallpaperStore(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "exists.db")
	if err := os.WriteFile(dest, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runBackup([]string{"-root", dir, dest}, &stdout, &stderr); code != 1 {
		t.Fatalf("existing destination: exit %d, want 1", code)
	}
	if raw, err := os.ReadFile(dest); err != nil || string(raw) != "keep" {
		t.Fatalf("existing destination was modified: %q %v", raw, err)
	}
}
