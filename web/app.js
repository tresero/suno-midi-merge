// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Jon Griffin

// Suno MIDI Merge page. The merge itself is the Go engine compiled to
// WebAssembly (merge.wasm); this file only handles the file in and out.
(() => {
  'use strict';

  // Light/dark switch. The choice is remembered in this browser only.
  const themeSwitch = document.getElementById('theme-switch');
  const themeColor = document.querySelector('meta[name="theme-color"]');
  const applyTheme = (theme) => {
    document.documentElement.dataset.theme = theme;
    themeSwitch.setAttribute('aria-checked', String(theme === 'light'));
    themeColor.content = theme === 'light' ? '#fbfbfa' : '#0b0b0c';
  };
  applyTheme(document.documentElement.dataset.theme === 'light' ? 'light' : 'dark');
  themeSwitch.addEventListener('click', () => {
    const next = document.documentElement.dataset.theme === 'light' ? 'dark' : 'light';
    applyTheme(next);
    try { localStorage.setItem('theme', next); } catch (e) {}
  });
  matchMedia('(prefers-color-scheme: light)').addEventListener('change', (e) => {
    let saved = null;
    try { saved = localStorage.getItem('theme'); } catch (err) {}
    if (!saved) applyTheme(e.matches ? 'light' : 'dark');
  });

  const $ = (id) => document.getElementById(id);
  const drop = $('drop');
  const input = $('file');
  const chooseBtn = $('choose');
  const status = $('status');
  const result = $('result');
  const download = $('download');
  const MAX_BYTES = 128 * 1024 * 1024;

  let ready = false;
  let pending = null;
  let objectUrl = null;

  // Faint lanes in the empty drop zone: a fixed, made-up arrangement.
  (function drawGhostLanes() {
    const ghost = $('ghost');
    let seed = 7;
    const rand = () => ((seed = (seed * 16807) % 2147483647) / 2147483647);
    for (let row = 0; row < 7; row++) {
      const lane = document.createElement('div');
      lane.className = 'ghost-lane';
      let x = rand() * 12;
      while (x < 96) {
        const w = 3 + rand() * 16;
        const span = document.createElement('span');
        span.style.left = x + '%';
        span.style.width = Math.min(w, 98 - x) + '%';
        lane.appendChild(span);
        x += w + 2 + rand() * 14;
      }
      ghost.appendChild(lane);
    }
  })();

  function setStatus(text, kind) {
    status.textContent = text;
    status.dataset.kind = kind || '';
  }

  // Load the engine.
  const go = new Go();
  addEventListener('sunomidimerge:ready', () => {
    ready = true;
    drop.dataset.state = 'idle';
    setStatus('');
    if (pending) { const f = pending; pending = null; handle(f); }
  });
  setStatus('Loading the merge engine…');
  WebAssembly.instantiateStreaming(fetch('merge.wasm'), go.importObject)
    .then(({ instance }) => go.run(instance))
    .catch((err) => {
      setStatus('The merge engine did not load. Reload the page to try again. (' + err.message + ')', 'error');
    });

  // File input and drag and drop.
  chooseBtn.addEventListener('click', () => input.click());
  input.addEventListener('change', () => { if (input.files[0]) handle(input.files[0]); input.value = ''; });
  $('again').addEventListener('click', () => {
    result.hidden = true;
    setStatus('');
    drop.scrollIntoView({ behavior: 'smooth', block: 'center' });
    chooseBtn.focus({ preventScroll: true });
  });

  let depth = 0;
  addEventListener('dragenter', (e) => { if (hasFiles(e)) { depth++; drop.dataset.state = 'over'; } });
  addEventListener('dragleave', () => { if (--depth <= 0) { depth = 0; drop.dataset.state = ready ? 'idle' : 'loading'; } });
  addEventListener('dragover', (e) => { if (hasFiles(e)) e.preventDefault(); });
  addEventListener('drop', (e) => {
    if (!hasFiles(e)) return;
    e.preventDefault();
    depth = 0;
    drop.dataset.state = ready ? 'idle' : 'loading';
    const file = e.dataTransfer.files[0];
    if (file) handle(file);
  });
  function hasFiles(e) { return e.dataTransfer && Array.from(e.dataTransfer.types).includes('Files'); }

  // Output name: "Song MIDI.zip" becomes "Song.mid"; a single .mid gets " merged".
  function outputName(name) {
    const base = name.replace(/\.(zip|midi?)$/i, '');
    if (/\.zip$/i.test(name)) return (base.replace(/\s+MIDI$/i, '') || 'merged') + '.mid';
    return base + ' merged.mid';
  }

  async function handle(file) {
    if (!/\.(zip|midi?)$/i.test(file.name)) {
      setStatus(`“${file.name}” isn't a zip or MIDI file. Drop the MIDI zip you downloaded from Suno.`, 'error');
      return;
    }
    if (file.size > MAX_BYTES) {
      setStatus(`“${file.name}” is ${(file.size / 1048576).toFixed(0)} MB, too big for a MIDI download. You may have the stems (audio) zip; use the one named “… MIDI.zip”.`, 'error');
      return;
    }
    if (!ready) { pending = file; setStatus('Loading the merge engine…'); return; }

    drop.dataset.state = 'working';
    setStatus(`Merging “${file.name}”…`);
    const bytes = new Uint8Array(await file.arrayBuffer());
    // Let the status paint before the (synchronous) merge runs.
    await new Promise((r) => setTimeout(r, 20));
    const out = window.sunoMidiMerge(file.name, bytes);
    drop.dataset.state = 'idle';

    if (out.error) {
      setStatus(explain(out.error, file.name), 'error');
      result.hidden = true;
      return;
    }
    show(file.name, out.data, JSON.parse(out.report));
  }

  function explain(msg, name) {
    if (/no \.mid or \.midi files/i.test(msg)) return `“${name}” has no MIDI files in it. Suno's MIDI download is the zip named “… MIDI.zip”, not the stems zip.`;
    if (/not a Standard MIDI File|invalid MIDI header|zip: not a valid zip/i.test(msg)) return `“${name}” couldn't be read as MIDI. Download it from Suno again and retry. (${msg})`;
    if (/more than 15 different melodic instruments/i.test(msg)) return 'This song has more than 15 different instruments, and a MIDI file only has 15 channels for them (plus drums on 10). It can’t be merged into one file without losing sounds.';
    return `Couldn’t merge “${name}”: ${msg}`;
  }

  function show(name, data, report) {
    const fileName = outputName(name);
    if (objectUrl) URL.revokeObjectURL(objectUrl);
    objectUrl = URL.createObjectURL(new Blob([data], { type: 'audio/midi' }));
    download.href = objectUrl;
    download.download = fileName;
    download.textContent = 'Download ' + fileName;

    const tracks = report.Tracks || [];
    const notes = tracks.reduce((n, t) => n + t.Notes, 0);
    const stems = (report.Sources || []).length;
    $('song-title').textContent = fileName.replace(/\.mid$/, '');
    $('summary').textContent =
      `${report.InputTracks} tracks in ${stems} ${stems === 1 ? 'file' : 'files'} became ${tracks.length} instrument ${tracks.length === 1 ? 'track' : 'tracks'}, with all ${notes.toLocaleString()} notes.`;

    const body = $('lanes');
    body.replaceChildren();
    tracks.forEach((t, row) => {
      const tr = document.createElement('tr');
      if (t.Channel === 10) tr.className = 'drums';

      const nameCell = document.createElement('td');
      nameCell.className = 'name';
      nameCell.textContent = t.Name;
      if (t.SourceTracks > 1) {
        const small = document.createElement('small');
        small.textContent = `from ${t.SourceTracks} Suno tracks`;
        nameCell.appendChild(small);
      }
      const ch = document.createElement('td');
      ch.className = 'num';
      ch.dataset.label = 'Ch';
      ch.textContent = t.Channel || '–';
      const n = document.createElement('td');
      n.className = 'num';
      n.dataset.label = 'Notes';
      n.textContent = t.Notes.toLocaleString();

      const stripCell = document.createElement('td');
      stripCell.className = 'strip-cell';
      const strip = document.createElement('div');
      strip.className = 'strip';
      strip.setAttribute('aria-hidden', 'true');
      const max = Math.max(1, ...t.Activity);
      t.Activity.forEach((count, i) => {
        const s = document.createElement('span');
        s.style.height = count ? Math.max(12, Math.sqrt(count / max) * 100) + '%' : '0';
        s.style.setProperty('--i', i);
        s.style.setProperty('--row', row);
        strip.appendChild(s);
      });
      stripCell.appendChild(strip);

      tr.append(nameCell, ch, n, stripCell);
      body.appendChild(tr);
    });

    const warnings = report.Warnings || [];
    $('warnings').hidden = warnings.length === 0;
    $('warning-list').replaceChildren(...warnings.map((w) => {
      const li = document.createElement('li');
      li.textContent = w;
      return li;
    }));

    result.hidden = false;
    result.classList.remove('is-new');
    void result.offsetWidth;
    result.classList.add('is-new');
    setStatus(`Merged “${name}”.`);
    result.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth', block: 'start' });
  }
})();
