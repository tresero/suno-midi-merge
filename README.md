# Suno MIDI Merge 3.2.0

Clients give me songs made in Suno to recreate. Suno's MIDI export comes in as a zip with one `.mid` file per stem, named like `Song Title (Guitar).mid`, `Song Title (Drums).mid`, and so on. Each of those files is itself split into lots of small tracks: one song had 84 tracks across 9 files. Some stems also mix instruments, such as a Strings stem holding both Violin and Pizzicato Strings, or a Percussion stem holding piano parts alongside drums.

This tool turns that zip into one MIDI file I can drop into a DAW, with one track per instrument, each on its own channel and drums on channel 10.

It may also work on MIDI from other sources, AI or not, such as stems exported from a DAW or another music generator. Zip the `.mid` files together (or use a single `.mid` file) and each file becomes a part named after the file. It has only been tested on Suno exports, so check the result. It stops with an error if the files use different timing resolutions or need more than 15 instrument channels plus drums, and conflicting tempo maps across files are kept as they are rather than reconciled.

## Web page

**https://tresero.github.io/suno-midi-merge/**: drag and drop the MIDI zip and download the merged file. The merge engine is compiled to WebAssembly and runs in the browser, so files are never uploaded and there is no server.

The page lives in `web/`, the WebAssembly entry point in `cmd/wasm/`. `./scripts/build-web.sh` builds both into `dist/`; to preview it, serve that folder (for example `python3 -m http.server -d dist`) and open it in a browser. Every push to `main` runs the tests and publishes `dist/` to GitHub Pages (`.github/workflows/pages.yml`).

## Command line

Standalone Go 1.23+ utility; no third-party dependencies. Prebuilt programs for macOS, Windows and Linux are on the [releases page](https://github.com/tresero/suno-midi-merge/releases); see [INSTALL.md](INSTALL.md), including how to run the unsigned Mac program.

```
suno-midi-merge input.zip [output.mid]
suno-midi-merge input.mid [output.mid]
suno-midi-merge --version
```

ZIP input: each MIDI archive member is a separate stem. The last parenthesized portion of the filename supplies the track name. A stem that mixes instruments (different GM programs, e.g. Violin + Pizzicato Strings) is split into one track per instrument, named "Stem - Instrument". Each melodic track receives its own channel, excluding channel 10; drum tracks (a stem named Drums, or any track that only uses channel 10, even inside a Percussion stem) go to channel 10. With more than 15 melodic tracks, tracks using the same GM program share a channel. Events retain absolute ticks, pitch and velocity; controller and program messages are retained. Overlapping same-pitch notes across source tracks are warned about, not modified. Channel normalization can change playback of overlapping notes or channel-specific control messages. All stems must share a time division and not have conflicting global events at the same tick. Input and existing output files are never overwritten. Standalone MIDI input uses the original name/program grouping strategy and preserves source channels.

## Build and test

```
go test ./...
go vet ./...
go build -o suno-midi-merge .
./scripts/build-web.sh   # web page into dist/
```

The engine is `internal/midi.Convert(name string, raw []byte) ([]byte, Report, error)`, used by both the command line and the web page. It performs no filesystem writes or UI operations. Input and expanded MIDI data are limited to 128 MiB. The report lists each output track's channel, note count and where in the song its notes fall.

Tested with synthetic MIDI files, including a nine-stem, 84-track regression archive, and on macOS against real Suno exports (every note in the input comes out in the merged file).

## License

Licensed under the Apache License 2.0. See LICENSE.
