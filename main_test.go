// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Jon Griffin

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCLINoOverwrite(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "song.mid")
	raw := []byte{'M', 'T', 'h', 'd', 0, 0, 0, 6, 0, 0, 0, 1, 1, 224, 'M', 'T', 'r', 'k', 0, 0, 0, 12, 0, 0x90, 60, 80, 10, 0x80, 60, 0, 0, 255, 47, 0}
	if err := os.WriteFile(p, raw, 0644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{p}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{p}); err == nil {
		t.Fatal("overwrote output")
	}
	if err := run([]string{p, p}); err == nil {
		t.Fatal("overwrote input")
	}
	got, _ := os.ReadFile(p)
	if !bytes.Equal(raw, got) {
		t.Fatal("input changed")
	}
}
