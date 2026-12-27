# cchat

TUI untuk melihat semua sesi chat Claude Code dari semua folder dalam satu daftar. Dibuat dengan Go dan [Bubble Tea](https://github.com/charmbracelet/bubbletea).

Setiap baris menampilkan:
- nama direktori
- path relatif dari `~`
- waktu pesan user terakhir
- awal pesan user terakhir

Sesi dari Claude Code CLI, ekstensi VS Code, dan tab Code di aplikasi Desktop ikut terbaca, karena ketiganya menyimpan sesi di `~/.claude/projects/`.

## Pemasangan

Butuh Go 1.27+ (sesuai `go.mod`).

```
go build -o cchat .
```

## Pemakaian

```
./cchat          # buka TUI
./cchat -print   # cetak daftar sebagai teks
```

| Tombol | Aksi |
|---|---|
| `↑` `↓` / `j` `k` | pindah baris |
| `/` | filter (nama, path, isi pesan) |
| `enter` | `claude --resume <id>` di folder sesi tersebut |
| `o` | buka folder di Finder (macOS) |
| `q` / `ctrl+c` | keluar |

## Cara kerja

Program memindai `~/.claude/projects/*/*.jsonl`, mengambil `cwd` dan pesan user terakhir dari tiap file (mengabaikan `tool_result`, system reminder, dan subagent), lalu mengurutkan dari yang terbaru. Semuanya dibaca lokal; tidak ada data yang dikirim ke mana pun.

## Batasan

- Chat biasa di Claude Desktop dan sesi cloud tersimpan di server, jadi tidak muncul.
- Path dikunci ke `~/.claude`; `CLAUDE_CONFIG_DIR` belum didukung.
- Format `.jsonl` tidak didokumentasikan resmi dan bisa berubah antar versi Claude Code.
- `enter` gagal bila foldernya sudah tidak ada.
- Aksi `o` memakai perintah `open`, jadi hanya untuk macOS.
