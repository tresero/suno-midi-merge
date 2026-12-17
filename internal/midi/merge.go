// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Jon Griffin

package midi

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

type event struct {
	tick  uint64
	data  []byte
	track int
}
type track struct {
	name        string
	events      []event
	end         uint64
	channels    map[byte]bool
	programs    map[byte]bool
	count       int
	stem        int
	stemName    string
	stemChannel byte
}
type song struct {
	division uint16
	tracks   []track
	sources  []Source
	warnings []string
}

func vlq(b []byte, p *int) (uint32, error) {
	var n uint32
	for i := 0; i < 4; i++ {
		if *p >= len(b) {
			return 0, io.ErrUnexpectedEOF
		}
		v := b[*p]
		*p++
		n = (n << 7) | uint32(v&127)
		if v&128 == 0 {
			return n, nil
		}
	}
	return 0, errors.New("invalid MIDI variable-length quantity")
}
func putVLQ(b *bytes.Buffer, n uint64) error {
	if n > 0xfffffff {
		return errors.New("MIDI delta exceeds four-byte VLQ limit")
	}
	var a [4]byte
	i := 3
	a[i] = byte(n & 127)
	for n >>= 7; n > 0; n >>= 7 {
		i--
		a[i] = byte(n&127) | 128
	}
	b.Write(a[i:])
	return nil
}
func parseTrack(b []byte, index int) (track, error) {
	t := track{channels: map[byte]bool{}, programs: map[byte]bool{}, count: 1}
	var tick uint64
	var running byte
	var instrument string
	ended := false
	for p := 0; p < len(b); {
		d, err := vlq(b, &p)
		if err != nil {
			return t, err
		}
		tick += uint64(d)
		if p >= len(b) {
			return t, io.ErrUnexpectedEOF
		}
		s := b[p]
		if s < 128 {
			if running == 0 {
				return t, errors.New("running status without channel status")
			}
			s = running
		} else {
			p++
		}
		var raw []byte
		switch {
		case s >= 0x80 && s <= 0xef:
			running = s
			n := 2
			if s&0xf0 == 0xc0 || s&0xf0 == 0xd0 {
				n = 1
			}
			if len(b)-p < n {
				return t, io.ErrUnexpectedEOF
			}
			for _, v := range b[p : p+n] {
				if v >= 128 {
					return t, errors.New("invalid MIDI channel data")
				}
			}
			raw = append([]byte{s}, b[p:p+n]...)
			p += n
			t.channels[s&15] = true
			if s&0xf0 == 0xc0 {
				t.programs[raw[1]] = true
			}
		case s == 0xff || s == 0xf0 || s == 0xf7:
			running = 0
			raw = []byte{s}
			var typ byte
			if s == 0xff {
				if p >= len(b) {
					return t, io.ErrUnexpectedEOF
				}
				typ = b[p]
				p++
				raw = append(raw, typ)
			}
			n, err := vlq(b, &p)
			if err != nil {
				return t, err
			}
			if uint64(n) > uint64(len(b)-p) {
				return t, io.ErrUnexpectedEOF
			}
			payload := b[p : p+int(n)]
			p += int(n)
			var v bytes.Buffer
			putVLQ(&v, uint64(n))
			raw = append(raw, v.Bytes()...)
			raw = append(raw, payload...)
			if s == 0xff {
				switch typ {
				case 0x03:
					if t.name == "" {
						t.name = strings.TrimSpace(string(payload))
					}
					continue
				case 0x04:
					if instrument == "" {
						instrument = strings.TrimSpace(string(payload))
					}
				case 0x2f:
					if n != 0 || p != len(b) {
						return t, errors.New("invalid end-of-track or data after it")
					}
					ended = true
					continue
				}
			}
		default:
			return t, fmt.Errorf("unsupported status 0x%02x", s)
		}
		t.events = append(t.events, event{tick, raw, index})
	}
	if !ended {
		return t, errors.New("missing end-of-track")
	}
	t.end = tick
	if t.name == "" {
		t.name = instrument
	}
	return t, nil
}
func parse(b []byte) (song, error) {
	var s song
	if len(b) < 14 || string(b[:4]) != "MThd" {
		return s, errors.New("not a Standard MIDI File")
	}
	n := uint64(binary.BigEndian.Uint32(b[4:8]))
	if n < 6 || n > uint64(len(b)-8) {
		return s, errors.New("invalid header length")
	}
	format := binary.BigEndian.Uint16(b[8:10])
	count := int(binary.BigEndian.Uint16(b[10:12]))
	s.division = binary.BigEndian.Uint16(b[12:14])
	if format > 1 {
		return s, errors.New("only synchronous MIDI formats 0 and 1 are supported")
	}
	if count == 0 || (format == 0 && count != 1) || s.division == 0 {
		return s, errors.New("invalid MIDI header")
	}
	for p := 8 + int(n); p < len(b); {
		if len(b)-p < 8 {
			return s, io.ErrUnexpectedEOF
		}
		kind := string(b[p : p+4])
		size := uint64(binary.BigEndian.Uint32(b[p+4 : p+8]))
		p += 8
		if size > uint64(len(b)-p) {
			return s, io.ErrUnexpectedEOF
		}
		if kind == "MTrk" {
			t, err := parseTrack(b[p:p+int(size)], len(s.tracks))
			if err != nil {
				return s, fmt.Errorf("track %d: %w", len(s.tracks)+1, err)
			}
			s.tracks = append(s.tracks, t)
		}
		p += int(size)
	}
	if len(s.tracks) != count {
		return s, errors.New("track count does not match header")
	}
	return s, nil
}
func meta(e event, typ byte) bool { return len(e.data) >= 2 && e.data[0] == 0xff && e.data[1] == typ }
func global(e event) bool         { return meta(e, 0x51) || meta(e, 0x58) || meta(e, 0x59) || meta(e, 0x54) }
func merge(s song) (song, []string) {
	out := song{division: s.division, tracks: []track{{name: "Conductor"}}}
	keys := map[string]int{}
	seen := map[string]bool{}
	var warnings []string
	for i, t := range s.tracks {
		c := &out.tracks[0]
		if t.end > c.end {
			c.end = t.end
		}
		var ev []event
		for _, e := range t.events {
			if global(e) || len(t.channels) == 0 {
				if global(e) {
					k := fmt.Sprintf("%d:%x", e.tick, e.data)
					if seen[k] {
						continue
					}
					seen[k] = true
				}
				c.events = append(c.events, e)
			} else {
				ev = append(ev, e)
			}
		}
		if len(ev) == 0 {
			continue
		}
		name := t.name
		key := fmt.Sprintf("track:%d", i)
		if t.stem > 0 {
			key = fmt.Sprintf("stem:%d", t.stem)
			name = t.stemName
			for j := range ev {
				data := append([]byte(nil), ev[j].data...)
				if data[0] >= 0x80 && data[0] <= 0xef {
					data[0] = data[0]&0xf0 | t.stemChannel
				} else if meta(ev[j], 0x20) && len(data) == 4 {
					data[3] = t.stemChannel
				}
				ev[j].data = data
			}
		} else if name != "" {
			key = "name:" + strings.ToLower(name)
		} else if len(t.programs) == 1 && len(t.channels) == 1 && !t.channels[9] {
			for p := range t.programs {
				key = fmt.Sprintf("program:%d", p)
				name = fmt.Sprintf("GM Program %d", int(p)+1)
			}
		} else {
			name = fmt.Sprintf("Track %d", i+1)
		}
		j, ok := keys[key]
		if !ok {
			j = len(out.tracks)
			keys[key] = j
			out.tracks = append(out.tracks, track{name: name, channels: map[byte]bool{}, programs: map[byte]bool{}})
		}
		dst := &out.tracks[j]
		dst.events = append(dst.events, ev...)
		if t.end > dst.end {
			dst.end = t.end
		}
		dst.count++
		if t.stem > 0 {
			dst.channels[t.stemChannel] = true
		} else {
			for ch := range t.channels {
				dst.channels[ch] = true
			}
		}
		for p := range t.programs {
			dst.programs[p] = true
		}
	}
	for i := range out.tracks {
		t := &out.tracks[i]
		sort.SliceStable(t.events, func(i, j int) bool { return t.events[i].tick < t.events[j].tick })
		if i == 0 {
			continue
		}
		if len(t.programs) > 1 {
			warnings = append(warnings, fmt.Sprintf("%s: multiple MIDI programs; original program changes preserved", t.name))
		}
		if len(t.channels) > 1 {
			warnings = append(warnings, fmt.Sprintf("%s: multiple MIDI channels preserved; check DAW routing", t.name))
		}
		type note struct{ ch, pitch byte }
		active := map[note]map[int]int{}
		collision := false
		for _, e := range t.events {
			if len(e.data) != 3 {
				continue
			}
			st := e.data[0]
			kind := st & 0xf0
			if kind != 0x80 && kind != 0x90 {
				continue
			}
			n := note{st & 15, e.data[1]}
			a := active[n]
			if a == nil {
				a = map[int]int{}
				active[n] = a
			}
			if kind == 0x90 && e.data[2] > 0 {
				for src, count := range a {
					if src != e.track && count > 0 {
						collision = true
					}
				}
				a[e.track]++
			} else if a[e.track] > 0 {
				a[e.track]--
			}
		}
		if collision {
			warnings = append(warnings, fmt.Sprintf("%s: overlapping same-pitch notes across source tracks on the same channel; note events retained, check playback", t.name))
		}
	}
	return out, warnings
}
func write(s song) ([]byte, error) {
	if len(s.tracks) > 65535 {
		return nil, errors.New("too many output tracks")
	}
	var b bytes.Buffer
	b.WriteString("MThd")
	binary.Write(&b, binary.BigEndian, uint32(6))
	binary.Write(&b, binary.BigEndian, uint16(1))
	binary.Write(&b, binary.BigEndian, uint16(len(s.tracks)))
	binary.Write(&b, binary.BigEndian, s.division)
	for _, t := range s.tracks {
		var tr bytes.Buffer
		tr.Write([]byte{0, 0xff, 3})
		if err := putVLQ(&tr, uint64(len(t.name))); err != nil {
			return nil, err
		}
		tr.WriteString(t.name)
		var prev uint64
		for _, e := range t.events {
			if e.tick < prev {
				return nil, errors.New("unsorted MIDI events")
			}
			if err := putVLQ(&tr, e.tick-prev); err != nil {
				return nil, err
			}
			tr.Write(e.data)
			prev = e.tick
		}
		if t.end < prev {
			return nil, errors.New("invalid track duration")
		}
		if err := putVLQ(&tr, t.end-prev); err != nil {
			return nil, err
		}
		tr.Write([]byte{0xff, 0x2f, 0})
		if uint64(tr.Len()) > 0xffffffff {
			return nil, errors.New("output track too large")
		}
		b.WriteString("MTrk")
		binary.Write(&b, binary.BigEndian, uint32(tr.Len()))
		b.Write(tr.Bytes())
	}
	return b.Bytes(), nil
}

// Source describes one input MIDI member.
type Source struct {
	Name   string
	Tracks int
}

// TrackReport describes one output instrument track.
type TrackReport struct {
	Name         string
	SourceTracks int
	// Channel is the 1-based MIDI channel, or 0 if the track has none.
	Channel int
	Notes   int
	// Activity counts note-ons in ActivityBins equal slices of the song,
	// for drawing an overview of where each track plays.
	Activity []int
}

// ActivityBins is the length of TrackReport.Activity.
const ActivityBins = 96

// Report is independent of any CLI or web interface.
type Report struct {
	Sources                   []Source
	Tracks                    []TrackReport
	Warnings                  []string
	InputTracks, OutputTracks int
}

// Convert reads a ZIP of synchronized stems or a standalone MIDI file.
// No filesystem writes or UI side effects occur here.
func Convert(name string, raw []byte) ([]byte, Report, error) {
	var report Report
	if len(raw) > 128<<20 {
		return nil, report, errors.New("input exceeds 128 MiB limit")
	}
	s, err := readInput(name, raw)
	if err != nil {
		return nil, report, err
	}
	out, warnings := merge(s)
	warnings = append(s.warnings, warnings...)
	data, err := write(out)
	if err != nil {
		return nil, report, err
	}
	report = Report{Sources: s.sources, Warnings: warnings, InputTracks: len(s.tracks), OutputTracks: len(out.tracks)}
	var songEnd uint64
	for _, t := range out.tracks {
		if t.end > songEnd {
			songEnd = t.end
		}
	}
	for _, t := range out.tracks[1:] {
		tr := TrackReport{Name: t.name, SourceTracks: t.count, Activity: make([]int, ActivityBins)}
		if len(t.channels) == 1 {
			for ch := range t.channels {
				tr.Channel = int(ch) + 1
			}
		}
		for _, e := range t.events {
			if len(e.data) == 3 && e.data[0]&0xf0 == 0x90 && e.data[2] > 0 {
				tr.Notes++
				bin := 0
				if songEnd > 0 {
					bin = int(e.tick * ActivityBins / (songEnd + 1))
				}
				tr.Activity[bin]++
			}
		}
		report.Tracks = append(report.Tracks, tr)
	}
	return data, report, nil
}

// A Suno filename is typically "Song Title (Stem).mid".
// Other archives use the entire MIDI basename as the stem name.
func stemName(base string) string {
	name := strings.TrimSuffix(base, filepath.Ext(base))
	if i := strings.LastIndex(name, " ("); i >= 0 && strings.HasSuffix(name, ")") {
		if part := strings.TrimSpace(name[i+2 : len(name)-1]); part != "" {
			return part
		}
	}
	return name
}
func readInput(input string, raw []byte) (song, error) {
	if !strings.EqualFold(filepath.Ext(input), ".zip") && !bytes.HasPrefix(raw, []byte("PK\x03\x04")) {
		return parse(raw)
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return song{}, err
	}
	var combined song
	var total uint64
	const limit = 128 << 20
	globals := map[string]string{}
	names := map[string]bool{}
	// Each stem is split into one group per instrument, so a stem that mixes
	// sounds (e.g. Violin + Pizzicato Strings) keeps one channel per sound.
	var groups []*group
	var trackGroup []int
	for _, f := range z.File {
		name := f.Name
		base := path.Base(name)
		if f.FileInfo().IsDir() || strings.HasPrefix(name, "__MACOSX/") || strings.HasPrefix(base, ".") {
			continue
		}
		ext := strings.ToLower(path.Ext(base))
		if ext != ".mid" && ext != ".midi" {
			continue
		}
		if f.UncompressedSize64 > limit-total {
			return song{}, errors.New("ZIP MIDI data exceeds 128 MiB limit")
		}
		r, err := f.Open()
		if err != nil {
			return song{}, err
		}
		member, err := io.ReadAll(io.LimitReader(r, int64(limit-total)+1))
		closeErr := r.Close()
		if err != nil {
			return song{}, fmt.Errorf("%s: %w", name, err)
		}
		if closeErr != nil {
			return song{}, closeErr
		}
		total += uint64(len(member))
		if total > limit {
			return song{}, errors.New("ZIP MIDI data exceeds 128 MiB limit")
		}
		s, err := parse(member)
		if err != nil {
			return song{}, fmt.Errorf("%s: %w", name, err)
		}
		if len(combined.sources) == 0 {
			combined.division = s.division
		}
		if combined.division != s.division {
			return song{}, fmt.Errorf("%s: MIDI time division differs from other archive members; cannot safely merge", name)
		}
		label := stemName(base)
		original := label
		for n := 2; names[strings.ToLower(label)]; n++ {
			label = fmt.Sprintf("%s (%d)", original, n)
		}
		names[strings.ToLower(label)] = true
		hasChannel, onlyDrums := false, true
		for _, t := range s.tracks {
			for ch := range t.channels {
				hasChannel = true
				if ch != 9 {
					onlyDrums = false
				}
			}
		}
		stemDrums := strings.EqualFold(original, "drums") || (original == strings.TrimSuffix(base, filepath.Ext(base)) && hasChannel && onlyDrums)
		var stemGroups []*group
		byKey := map[string]*group{}
		// A track without its own program change joins the instrument of a
		// same-named track in this stem that has one.
		named := map[string]string{}
		for _, t := range s.tracks {
			if g := instrumentGroup(t, stemDrums, nil); g.program >= 0 && t.name != "" {
				if _, ok := named[strings.ToLower(t.name)]; !ok {
					named[strings.ToLower(t.name)] = g.key
				}
			}
		}
		for _, t := range s.tracks {
			gi := -1
			if len(t.channels) > 0 {
				g := instrumentGroup(t, stemDrums, named)
				if existing, ok := byKey[g.key]; ok {
					g = existing
				} else {
					g.index = len(groups)
					byKey[g.key] = g
					groups = append(groups, g)
					stemGroups = append(stemGroups, g)
				}
				gi = g.index
			}
			for j := range t.events {
				e := &t.events[j]
				e.track = len(combined.tracks)
				if global(*e) {
					k := fmt.Sprintf("%d:%02x", e.tick, e.data[1])
					if v, ok := globals[k]; ok && v != string(e.data) {
						return song{}, fmt.Errorf("%s: conflicting global MIDI event at tick %d", name, e.tick)
					}
					globals[k] = string(e.data)
				}
			}
			combined.tracks = append(combined.tracks, t)
			trackGroup = append(trackGroup, gi)
		}
		labels := map[string]int{}
		for _, g := range stemGroups {
			g.label = label
			if len(stemGroups) > 1 {
				g.label = label + " - " + g.instrument
			}
			labels[strings.ToLower(g.label)]++
			if n := labels[strings.ToLower(g.label)]; n > 1 {
				g.label = fmt.Sprintf("%s (%d)", g.label, n)
			}
		}
		combined.sources = append(combined.sources, Source{name, len(s.tracks)})
	}
	if len(combined.sources) == 0 {
		return song{}, errors.New("ZIP contains no .mid or .midi files")
	}
	warnings, err := assignChannels(groups)
	if err != nil {
		return song{}, err
	}
	combined.warnings = warnings
	for i, gi := range trackGroup {
		if gi < 0 {
			continue
		}
		g := groups[gi]
		t := &combined.tracks[i]
		t.stem, t.stemName, t.stemChannel = g.index+1, g.label, g.channel
	}
	return combined, nil
}

// group is one instrument within one ZIP stem; it becomes one output track.
type group struct {
	key, label, instrument string
	program                int
	drums                  bool
	channel                byte
	index                  int
}

// instrumentGroup decides which instrument a source track plays: drums when
// the stem is a drum stem or the track uses only channel 10, otherwise its
// GM program (or its name when the program is missing or ambiguous).
func instrumentGroup(t track, stemDrums bool, named map[string]string) *group {
	onlyDrums := len(t.channels) > 0
	for ch := range t.channels {
		if ch != 9 {
			onlyDrums = false
		}
	}
	if stemDrums || onlyDrums {
		return &group{key: "drums", instrument: "Drums", program: -1, drums: true}
	}
	g := &group{program: -1, instrument: t.name}
	if len(t.programs) == 1 {
		for p := range t.programs {
			g.program = int(p)
		}
		g.key = fmt.Sprintf("program:%d", g.program)
		if g.instrument == "" {
			g.instrument = fmt.Sprintf("GM Program %d", g.program+1)
		}
	} else if key, ok := named[strings.ToLower(t.name)]; ok && t.name != "" && len(t.programs) == 0 {
		g.key = key
	} else if t.name != "" {
		g.key = "name:" + strings.ToLower(t.name)
	} else {
		g.key = "other"
		g.instrument = "Other"
	}
	return g
}

// assignChannels gives every drum group channel 10 and every other group its
// own channel. With more than 15 melodic groups, groups that use the same GM
// program share a channel, since they sound the same.
func assignChannels(groups []*group) ([]string, error) {
	var melodic []*group
	for _, g := range groups {
		if g.drums {
			g.channel = 9
		} else {
			melodic = append(melodic, g)
		}
	}
	next := byte(0)
	alloc := func() byte {
		if next == 9 {
			next++
		}
		ch := next
		next++
		return ch
	}
	if len(melodic) <= 15 {
		for _, g := range melodic {
			g.channel = alloc()
		}
		return nil, nil
	}
	shared := map[string]byte{}
	var warnings []string
	for _, g := range melodic {
		ch, ok := shared[g.key]
		if !ok {
			if len(shared) == 15 {
				return nil, errors.New("more than 15 different melodic instruments; cannot assign unique MIDI channels")
			}
			ch = alloc()
			shared[g.key] = ch
		} else {
			warnings = append(warnings, fmt.Sprintf("%s: shares MIDI channel %d with another track using the same instrument (more than 15 instrument tracks)", g.label, ch+1))
		}
		g.channel = ch
	}
	return warnings, nil
}
