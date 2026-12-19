// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"lanpaper/storage"
)

// runBackup writes a point-inconsistent-free snapshot of the metadata
// database with SQLite's VACUUM INTO. Unlike copying a live file, the result
// is a single self-contained database at one commit, so it is safe to run
// while the server keeps writing; media files are write-once and renamed into
// place, so a tree copy of data/ alongside the snapshot stays consistent
// enough for the disaster-recovery runbook (links created during the copy may
// lack their row, deleted ones may leave orphan bytes — both are harmless).
func runBackup(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "Lanpaper working directory")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: lanpaper backup [-root dir] <destination>")
		return 2
	}
	dest := flags.Arg(0)
	src := storage.DatabasePath(*root)
	if _, err := os.Stat(src); err != nil {
		fmt.Fprintf(stderr, "backup: no database at %s (%v); run from the working directory or pass -root\n", src, err)
		return 1
	}
	// VACUUM INTO refuses to overwrite; say so before doing any work.
	if _, err := os.Stat(dest); err == nil {
		fmt.Fprintf(stderr, "backup: destination %s already exists\n", dest)
		return 1
	} else if !os.IsNotExist(err) {
		fmt.Fprintf(stderr, "backup: %v\n", err)
		return 1
	}
	db, err := storage.OpenSQLiteConnection(src)
	if err != nil {
		fmt.Fprintf(stderr, "backup: open database: %v\n", err)
		return 1
	}
	defer db.Close()
	// Generous: a busy library can take minutes, and a stuck VACUUM must not
	// hang the operator forever.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := storage.VacuumInto(ctx, db, dest); err != nil {
		_ = os.Remove(dest) // a partial snapshot is worse than none
		fmt.Fprintf(stderr, "backup: %v\n", err)
		return 1
	}
	// The snapshot carries access tokens and session digests like the live
	// database: owner-only, matching the 0600 of the source.
	if err := os.Chmod(dest, 0o600); err != nil {
		fmt.Fprintf(stderr, "backup: %v\n", err)
		return 1
	}
	info, err := os.Stat(dest)
	if err != nil {
		fmt.Fprintf(stderr, "backup: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Wrote %s (%d bytes)\n", dest, info.Size())
	return 0
}
