// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Jon Griffin

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"suno-midi-merge/internal/midi"
)

func run(args []string) error {
	if len(args) == 1 && (args[0] == "--version") {
		fmt.Println("suno-midi-merge 3.2.0")
		return nil
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Println("Usage: suno-midi-merge input.zip|input.mid [output.mid]\nZIP: one track per instrument in each MIDI member; standalone MIDI: group by instrument name.\nNever overwrites files.")
		return nil
	}
	if len(args) < 1 || len(args) > 2 {
		return errors.New("usage: suno-midi-merge input.zip|input.mid [output.mid]")
	}
	input := args[0]
	output := strings.TrimSuffix(input, filepath.Ext(input)) + "_merged.mid"
	if len(args) == 2 {
		output = args[1]
	}
	f, err := os.Open(input)
	if err != nil {
		return err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, (128<<20)+1))
	if err != nil {
		return err
	}
	data, report, err := midi.Convert(input, raw)
	if err != nil {
		return err
	}
	dst, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, err = dst.Write(data)
	closeErr := dst.Close()
	if err != nil || closeErr != nil {
		os.Remove(output)
		if err != nil {
			return err
		}
		return closeErr
	}
	for _, s := range report.Sources {
		fmt.Printf("Reading: %s (%d tracks)\n", s.Name, s.Tracks)
	}
	for _, t := range report.Tracks {
		fmt.Printf("%s: %d -> 1\n", t.Name, t.SourceTracks)
	}
	for _, w := range report.Warnings {
		fmt.Fprintln(os.Stderr, "Warning:", w)
	}
	fmt.Printf("\nTotal MIDI tracks (including conductor): %d -> %d\nSaved: %s\n", report.InputTracks, report.OutputTracks, output)
	return nil
}
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
