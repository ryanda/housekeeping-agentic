# AGENTS.md

`cchat`: TUI (Go + Bubble Tea) untuk menampilkan semua sesi chat Claude Code lintas folder.
Satu sesi = satu baris: nama direktori, path relatif dari `~`, waktu pesan user terakhir, awal pesan user terakhir.

## Perintah

```
go build -o cchat .      # build
go vet ./...             # cek statis
./cchat                  # jalankan TUI
./cchat -print           # cetak teks tanpa TUI (berguna untuk tes/debug, tidak butuh terminal interaktif)
```

Tidak ada test otomatis. Verifikasi parsing lewat `./cchat -print`.

## Struktur

Seluruh kode ada di `main.go` (satu paket, sengaja sederhana):
- `parse` membaca satu file `.jsonl`, mengambil `cwd` dan pesan user terakhir.
- `load` memindai `~/.claude/projects/*/*.jsonl` secara paralel (8 worker), diurutkan terbaru dulu.
- `session` mengimplementasikan `list.Item` (Title/Description/FilterValue).
- `model` membungkus `bubbles/list`; tombol `enter` dan `o` ada di `Update`.

## Format data sumber (penting, tidak terdokumentasi resmi)

- Lokasi: `~/.claude/projects/<path-ter-encode>/<session-id>.jsonl`. Desktop (Code), VS Code, dan CLI memakai folder yang sama (dibedakan field `entrypoint`).
- Satu JSON per baris. Field yang dipakai: `type`, `cwd`, `timestamp`, `isMeta`, `isSidechain`, `message.content`.
- Ambil `cwd` dari field, **jangan** decode nama folder `projects/` (encoding-nya lossy: `/` dan `.` sama-sama jadi `-`).
- `message.content` bisa string atau array block. Entri `user` juga berisi `tool_result`, `<system-reminder>`, `<command-*>`, `<local-command*>`, `Caveat:` dan `[Request interrupted`; semua itu bukan pesan user dan harus dilewati (lihat `noise` di `main.go`).
- Entri `isMeta` dan `isSidechain` (subagent) dilewati.
- File bisa besar: scanner memakai buffer sampai 256 MB.

## Perilaku aksi

- `enter`: `claude --resume <id>` dengan `cmd.Dir = cwd` sesi lewat `tea.ExecProcess`. Folder yang sudah hilang (mis. scratch workspace desktop) akan gagal.
- `o`: `open <cwd>` (macOS Finder).
- Program tidak bisa mengubah direktori shell pemanggil; `cd` butuh fungsi shell yang membungkus output program.

## Catatan

- Data sesi pribadi. Jangan kirim isi `.jsonl` atau pesan user ke layanan luar, dan jangan commit contoh data asli.
- Tidak membaca `CLAUDE_CONFIG_DIR`; path dikunci ke `~/.claude`.
- Chat biasa di Claude Desktop dan sesi cloud tidak tersimpan di disk, jadi tidak terbaca.
