// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Jon Griffin

package midi

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func fixture(tracks ...[]byte) []byte {
	var b bytes.Buffer
	b.WriteString("MThd")
	binary.Write(&b, binary.BigEndian, uint32(6))
	binary.Write(&b, binary.BigEndian, uint16(1))
	binary.Write(&b, binary.BigEndian, uint16(len(tracks)))
	binary.Write(&b, binary.BigEndian, uint16(480))
	for _, tr := range tracks {
		b.WriteString("MTrk")
		binary.Write(&b, binary.BigEndian, uint32(len(tr)))
		b.Write(tr)
	}
	return b.Bytes()
}
func named(name string, data ...byte) []byte {
	b := []byte{0, 255, 3, byte(len(name))}
	b = append(b, []byte(name)...)
	b = append(b, data...)
	return append(b, 0, 255, 47, 0)
}
func TestConsolidation(t *testing.T) {
	raw := fixture(named("Tempo", 0, 255, 81, 3, 7, 161, 32, 0, 255, 88, 4, 4, 2, 24, 8), named("Trombone", 0, 0xc0, 57, 0, 0x90, 60, 90, 0x83, 0x60, 60, 0), named("trombone", 0, 0xc0, 57, 0x87, 0x40, 0x90, 64, 77, 0x81, 0x70, 0x80, 64, 0), named("Trumpet", 0, 0xc1, 56, 10, 0x91, 65, 80, 10, 0x81, 65, 0))
	s, err := parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	out, w := merge(s)
	if len(w) != 0 {
		t.Fatal(w)
	}
	if len(out.tracks) != 3 || out.tracks[1].count != 2 || out.tracks[2].name != "Trumpet" {
		t.Fatalf("unexpected tracks: %+v", out.tracks)
	}
	data, err := write(out)
	if err != nil {
		t.Fatal(err)
	}
	round, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if round.division != 480 || round.tracks[0].end != 1200 || len(round.tracks[0].events) != 2 {
		t.Fatal("conductor lost")
	}
	var ticks []uint64
	var vals []byte
	for _, e := range round.tracks[1].events {
		if e.data[0]&0xf0 == 0x90 || e.data[0]&0xf0 == 0x80 {
			ticks = append(ticks, e.tick)
			vals = append(vals, e.data[2])
		}
	}
	if !reflect.DeepEqual(ticks, []uint64{0, 480, 960, 1200}) || !reflect.DeepEqual(vals, []byte{90, 0, 77, 0}) {
		t.Fatal(ticks, vals)
	}
}
func TestCollisionAndUnnamed(t *testing.T) {
	raw := fixture(named("", 0, 0xc0, 57, 0, 0x90, 60, 80, 100, 0x80, 60, 0), named("", 0, 0xc0, 57, 20, 0x90, 60, 70, 100, 0x80, 60, 0), named("", 0, 0xc9, 57, 0, 0x99, 35, 70, 20, 0x89, 35, 0))
	s, err := parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	out, w := merge(s)
	if len(out.tracks) != 3 || out.tracks[1].count != 2 || len(w) != 1 {
		t.Fatalf("unexpected %v %v", out, w)
	}
}
func TestMalformed(t *testing.T) {
	if _, err := parse(fixture([]byte{0, 0x90, 60})); err == nil {
		t.Fatal("accepted malformed track")
	}
	if _, err := parse([]byte("not midi")); err == nil {
		t.Fatal("accepted malformed file")
	}
}

func zipFixture(t *testing.T, entries map[string][]byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "Song MIDI.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, data := range entries {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}
func TestZIPStems(t *testing.T) {
	a := named("Electric Piano 1", 0, 0xc0, 4, 0, 0x90, 60, 80, 10, 0x80, 60, 0)
	b := named("Electric Piano 1", 20, 0x92, 64, 70, 10, 0x82, 64, 0)
	tempo := named("Tempo", 0, 255, 81, 3, 7, 161, 32)
	p := zipFixture(t, map[string][]byte{"Song (Synth).mid": fixture(tempo, a, b), "Song (Keyboard).mid": fixture(tempo, a), "Song (Drums).mid": fixture(tempo, named("Drums", 0, 0x99, 35, 80, 10, 0x89, 35, 0)), "__MACOSX/._a.mid": []byte("ignore")})
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	data, report, err := Convert(p, raw)
	if err != nil {
		t.Fatal(err)
	}
	s, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.tracks) != 4 || len(s.tracks[0].events) != 1 || report.InputTracks != 7 {
		t.Fatal(report)
	}
	seen := map[byte]bool{}
	for _, tr := range s.tracks[1:] {
		if len(tr.channels) != 1 {
			t.Fatal(tr)
		}
		for ch := range tr.channels {
			if seen[ch] || (tr.name == "Drums") != (ch == 9) {
				t.Fatal(tr)
			}
			seen[ch] = true
		}
		if tr.name == "Synth" {
			var ticks []uint64
			var vals []byte
			for _, e := range tr.events {
				if e.data[0]&0xf0 == 0x90 || e.data[0]&0xf0 == 0x80 {
					ticks = append(ticks, e.tick)
					vals = append(vals, e.data[2])
				}
			}
			if !reflect.DeepEqual(ticks, []uint64{0, 10, 20, 30}) || !reflect.DeepEqual(vals, []byte{80, 0, 70, 0}) {
				t.Fatal(ticks, vals)
			}
		}
	}
}
func TestZIPBadInputs(t *testing.T) {
	a := fixture(named("A", 0, 0x90, 60, 80, 10, 0x80, 60, 0))
	b := append([]byte(nil), a...)
	binary.BigEndian.PutUint16(b[12:14], 960)
	for _, entries := range []map[string][]byte{{"readme.txt": []byte("nothing")}, {"bad.mid": []byte("invalid")}, {"a.mid": a, "b.mid": b}, {"a.mid": fixture(named("T", 0, 255, 81, 3, 7, 161, 32)), "b.mid": fixture(named("T", 0, 255, 81, 3, 7, 161, 33))}} {
		p := zipFixture(t, entries)
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := Convert(p, raw); err == nil {
			t.Fatal("accepted invalid archive")
		}
	}
}

func TestNineSunoStems(t *testing.T) {
	specs := []struct {
		name    string
		count   int
		program byte
	}{
		{"Synth", 6, 4}, {"Guitar", 13, 25}, {"Strings", 12, 48}, {"Backing Vocals", 8, 54}, {"Bass", 3, 32}, {"Vocals", 3, 54}, {"Drums", 5, 0}, {"Keyboard", 7, 4}, {"Brass", 18, 57},
	}
	entries := map[string][]byte{}
	for _, sp := range specs {
		tracks := [][]byte{named("Tempo", 0, 255, 81, 3, 7, 161, 32, 0, 255, 88, 4, 4, 2, 24, 8)}
		for i := 0; i < sp.count; i++ {
			ch := byte(i % 9)
			if sp.name == "Drums" {
				ch = 9
			}
			tracks = append(tracks, named("GM Instrument", 0, 0xc0|ch, sp.program, byte(i*5), 0x90|ch, byte(40+i), 80, 4, 0x80|ch, byte(40+i), 0))
		}
		entries["Song ("+sp.name+").mid"] = fixture(tracks...)
	}
	p := zipFixture(t, entries)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	data, report, err := Convert(p, raw)
	if err != nil {
		t.Fatal(err)
	}
	if report.InputTracks != 84 || report.OutputTracks != 10 || len(report.Warnings) != 0 {
		t.Fatal(report)
	}
	s, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	used := map[byte]bool{}
	for _, tr := range s.tracks[1:] {
		if len(tr.channels) != 1 {
			t.Fatal(tr.name, tr.channels)
		}
		for ch := range tr.channels {
			if used[ch] || (tr.name == "Drums") != (ch == 9) {
				t.Fatal(tr.name, ch)
			}
			used[ch] = true
		}
		for _, e := range tr.events {
			if e.data[0]&0xf0 == 0x90 && e.data[2] > 0 {
				got[tr.name]++
			}
		}
	}
	for _, sp := range specs {
		if got[sp.name] != sp.count {
			t.Fatal(sp, got)
		}
	}
}

// A stem that mixes instruments is split into one track and channel per
// instrument, and drum tracks inside a non-drum stem go to channel 10.
func TestSplitStemByInstrument(t *testing.T) {
	tempo := named("Tempo", 0, 255, 81, 3, 7, 161, 32)
	violin := named("Violin", 0, 0xc0, 40, 0, 0x90, 60, 80, 10, 0x80, 60, 0)
	pizz := named("Pizzicato Strings", 0, 0xc1, 45, 0, 0x91, 60, 70, 10, 0x81, 60, 0)
	ens1 := named("String Ensemble 1", 0, 0xc0, 48, 0, 0x90, 50, 70, 10, 0x80, 50, 0)
	ens2 := named("String Ensemble 1", 0, 0xc1, 48, 5, 0x91, 52, 70, 10, 0x81, 52, 0)
	flute := named("Flute", 0, 0xc2, 73, 0, 0x92, 72, 70, 10, 0x82, 72, 0)
	piano := named("Bright Acoustic Piano", 0, 0xc0, 1, 0, 0x90, 64, 70, 10, 0x80, 64, 0)
	kit := named("drums", 0, 0xc9, 0, 0, 0x99, 38, 90, 10, 0x89, 38, 0)
	kit2 := named("drums", 0, 0xc9, 0, 0, 0x99, 42, 90, 10, 0x89, 42, 0)
	p := zipFixture(t, map[string][]byte{
		"Song (Strings).mid":    fixture(tempo, violin, pizz),
		"Song (Woodwinds).mid":  fixture(tempo, flute, ens1, ens2),
		"Song (Percussion).mid": fixture(tempo, piano, kit, kit2),
		"Song (Bass).mid":       fixture(tempo, named("Acoustic Bass", 0, 0xc0, 32, 0, 0x90, 40, 70, 10, 0x80, 40, 0)),
	})
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	data, report, err := Convert(p, raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Warnings) != 0 {
		t.Fatal(report.Warnings)
	}
	s, err := parse(data)
	if err != nil {
		t.Fatal(err)
	}
	type info struct {
		ch    byte
		notes int
		progs int
	}
	got := map[string]info{}
	used := map[byte]bool{}
	for _, tr := range s.tracks[1:] {
		if len(tr.channels) != 1 {
			t.Fatal(tr.name, tr.channels)
		}
		var in info
		for ch := range tr.channels {
			in.ch = ch
		}
		in.progs = len(tr.programs)
		for _, e := range tr.events {
			if e.data[0]&0xf0 == 0x90 && e.data[2] > 0 {
				in.notes++
			}
		}
		if in.ch != 9 && used[in.ch] {
			t.Fatal("channel reused", tr.name)
		}
		used[in.ch] = true
		got[tr.name] = in
	}
	want := map[string]int{"Strings - Violin": 1, "Strings - Pizzicato Strings": 1, "Woodwinds - Flute": 1, "Woodwinds - String Ensemble 1": 2, "Percussion - Bright Acoustic Piano": 1, "Percussion - Drums": 2, "Bass": 1}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for name, n := range want {
		in, ok := got[name]
		if !ok || in.notes != n || in.progs != 1 {
			t.Fatal(name, in, got)
		}
		if (name == "Percussion - Drums") != (in.ch == 9) {
			t.Fatal(name, in.ch)
		}
	}
}
