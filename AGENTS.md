# AGENTS.md

`cchat`: TUI (Go + Bubble Tea) untuk melihat, mencari, dan loncat ke folder sesi Claude Code, pi, commandcode, opencode, Codex, dan Cursor.
Desain: `docs/design.md`. Tidak ada fitur resume (disengaja).

## Perintah

```
go build -o cchat .      # build
go vet ./...             # cek statis
./cchat                  # jalankan TUI
./cchat -print           # cetak teks tanpa TUI (berguna untuk tes/debug, tidak butuh terminal interaktif)
```

```
go test -race ./...      # unit test (tiap sumber dengan data buatan, index inkremental, cari, TUI)
```

Jika parsing atau skema berubah, naikkan `schemaVersion` di `index.go`. Lalu jalankan juga `./cchat -print` terhadap data asli dan pastikan tidak ada `<system-reminder>`/`<command-` yang bocor.

## Rilis

Push tag `v*` memicu `.github/workflows/release.yml`: test, build 5 platform (`CGO_ENABLED=0`, versi lewat `-X main.version`), lalu `gh release create`. Jangan buat tag tanpa izin user; tag dan release bersifat publik.

## Struktur

Satu paket:
- `main.go` TUI; `enter` mencetak folder ke stdout (TUI digambar ke stderr), `v` lihat, `s` cari, `o` file manager.
- `index.go` cache SQLite (`modernc.org/sqlite`, FTS5 trigram), sinkronisasi inkremental lewat `stamp`, pencarian.
- `source.go` tipe bersama, daftar `sources`, filter `noise`, `openRO`.
- `source_*.go` satu per tool (pi dan commandcode satu file). Sumber baru: fungsi `list(home) ([]ref, error)` lalu daftarkan di `sources`.

## Format data sumber (penting, tidak terdokumentasi resmi)

Tabel lengkap per tool ada di `docs/design.md`. Yang mudah terlewat:
- Semua sumber dibuka read-only. Jangan pernah menulis ke data aplikasi lain.
- Ambil `cwd` dari field, **jangan** decode nama folder (encoding-nya lossy).
- Entri `user` juga berisi teks sistem (`<system-reminder>`, `<command-*>`, `<ide_*>`, dll.); lihat `noise`.
- opencode: pakai `session`/`message`/`part`, bukan `session_v2`.
- File bisa besar: scanner memakai buffer sampai 256 MB.

## Catatan

- Data sesi pribadi. Jangan kirim isi `.jsonl` atau pesan user ke layanan luar, dan jangan commit contoh data asli.
- Tidak membaca `CLAUDE_CONFIG_DIR` dan sejenisnya; path dikunci.
- Chat biasa di Claude Desktop/ChatGPT dan sesi cloud tidak tersimpan di disk, jadi tidak terbaca.
