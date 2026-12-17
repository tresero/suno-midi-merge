# Installing the command-line tool

You don't need to install anything to use the web page:
https://tresero.github.io/suno-midi-merge/. This page is for the
command-line tool.

## Download

Get the file for your computer from the
[latest release](https://github.com/tresero/suno-midi-merge/releases/latest):

| Computer | File |
|---|---|
| Mac with Apple silicon (M1 or later) | `suno-midi-merge-<version>-macos-arm64.zip` |
| Mac with an Intel processor | `suno-midi-merge-<version>-macos-amd64.zip` |
| Windows (64-bit) | `suno-midi-merge-<version>-windows-amd64.zip` |
| Linux (64-bit Intel or AMD) | `suno-midi-merge-<version>-linux-amd64.tar.gz` |
| Linux (64-bit ARM) | `suno-midi-merge-<version>-linux-arm64.tar.gz` |

Not sure which Mac you have? Choose Apple menu > About This Mac: the
Chip line says "Apple M..." for Apple silicon, the Processor line says
"Intel" otherwise. In Terminal, `uname -m` prints `arm64` or `x86_64`.

Each download holds the program, `LICENSE`, `NOTICE`, Go's
`LICENSE-go.txt` and this file. `SHA256SUMS.txt` in the release lists
a checksum for each download; to check yours, run
`shasum -a 256 <file>` (macOS, Linux) or `Get-FileHash <file>`
(Windows PowerShell) and compare.

## macOS

The Mac programs are not signed with an Apple Developer ID or notarized
by Apple, so the first time you run one, macOS stops it with a message
such as "Apple could not verify 'suno-midi-merge' is free of malware".
This happens to any unsigned program downloaded in a web browser.

1. Double-click the zip to unpack it, and move `suno-midi-merge`
   somewhere permanent, for example a `bin` folder in your home folder.
2. Clear the download flag macOS put on it, in Terminal:

   ```
   xattr -d com.apple.quarantine ~/bin/suno-midi-merge
   ```

   (Use the path where you put the file. If it says "No such xattr",
   the flag is already gone.)
3. Check that it runs:

   ```
   ~/bin/suno-midi-merge --version
   ```

If you would rather not use `xattr`: run the program once, choose Done
when macOS stops it, then open System Settings > Privacy & Security,
scroll down to the message about `suno-midi-merge` and click Open
Anyway. Run it again and confirm Open Anyway. On macOS 15 (Sequoia)
and later, Control-clicking the file and choosing Open no longer does
this.

To run it by name from any folder, put the folder on your PATH: add
`export PATH="$HOME/bin:$PATH"` to `~/.zshrc` and open a new Terminal
window.

## Windows

1. Right-click the zip and choose Extract All.
2. Windows may have marked the program as downloaded from the internet.
   In PowerShell, in the folder you extracted to, run:

   ```
   Unblock-File .\suno-midi-merge.exe
   .\suno-midi-merge.exe --version
   ```

   If you start it from File Explorer instead and see "Windows protected
   your PC", click More info, then Run anyway. The program is not signed,
   so Windows doesn't know its publisher.

## Linux

```
tar -xzf suno-midi-merge-<version>-linux-amd64.tar.gz
cd suno-midi-merge-<version>-linux-amd64
./suno-midi-merge --version
```

Copy `suno-midi-merge` to a folder on your PATH, such as `~/.local/bin`,
to run it from anywhere.

## Using it

```
suno-midi-merge "Song MIDI.zip" "Song.mid"
```

See the [README](README.md#command-line) for what it does. It never
overwrites the input or an existing output file.

## Building from source

With Go 1.23 or later:

```
git clone https://github.com/tresero/suno-midi-merge.git
cd suno-midi-merge
go build -o suno-midi-merge .
```

A program you build yourself is not flagged by macOS or Windows.
