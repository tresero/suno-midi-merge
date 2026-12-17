// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Jon Griffin

//go:build js && wasm

// Command wasm exposes the merge engine to the web page. It registers one
// global JavaScript function:
//
//	sunoMidiMerge(fileName: string, bytes: Uint8Array)
//	  -> { data: Uint8Array, report: string (JSON) } or { error: string }
//
// Everything runs in the visitor's browser; nothing is uploaded.
package main

import (
	"encoding/json"
	"syscall/js"

	"suno-midi-merge/internal/midi"
)

func merge(_ js.Value, args []js.Value) any {
	if len(args) != 2 || args[0].Type() != js.TypeString {
		return map[string]any{"error": "expected a file name and its bytes"}
	}
	src := args[1]
	if n := src.Get("length").Int(); n > 128<<20 {
		return map[string]any{"error": "That file is over 128 MB, too large to be a MIDI export."}
	}
	raw := make([]byte, src.Get("length").Int())
	js.CopyBytesToGo(raw, src)

	data, report, err := midi.Convert(args[0].String(), raw)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	rep, err := json.Marshal(report)
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	out := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(out, data)
	return map[string]any{"data": out, "report": string(rep)}
}

func main() {
	js.Global().Set("sunoMidiMerge", js.FuncOf(merge))
	js.Global().Call("dispatchEvent", js.Global().Get("Event").New("sunomidimerge:ready"))
	select {}
}
