# cchat

TUI untuk melihat semua sesi chat Claude Code dari semua folder dalam satu daftar. Dibuat dengan Go dan [Bubble Tea](https://github.com/charmbracelet/bubbletea).

Setiap baris menampilkan:
- nama direktori
- path relatif dari `~`
- waktu pesan user terakhir
- awal pesan user terakhir

Sesi dari Claude Code CLI, ekstensi VS Code, dan tab Code di aplikasi Desktop ikut terbaca, karena ketiganya menyimpan sesi di `~/.claude/projects/`.

## Pemasangan

### Dari binary (tanpa Go)

**Cara cepat (macOS / Linux)**, otomatis memilih OS dan arsitektur, memverifikasi checksum, lalu memasang ke `/usr/local/bin`:

```
curl -fsSL https://raw.githubusercontent.com/ryanda/housekeeping-agentic/main/install.sh | sh
```

Versi tertentu: `... | VERSION=v0.1.0 sh`. Lokasi lain: `... | INSTALL_DIR=$HOME/.local/bin sh`. Karena diunduh lewat `curl`, macOS tidak memberi peringatan Gatekeeper.

**Manual**: unduh arsip untuk OS Anda dari halaman [Releases](https://github.com/ryanda/housekeeping-agentic/releases), lalu:

```
# contoh macOS Apple Silicon (ganti versi dan platform sesuai kebutuhan)
tar -xzf cchat_v0.1.0_darwin_arm64.tar.gz
xattr -d com.apple.quarantine cchat 2>/dev/null   # hanya perlu jika diunduh lewat browser
sudo mv cchat /usr/local/bin/
cchat -version
```

Platform yang tersedia: `darwin_arm64` (Mac M1+), `darwin_amd64` (Mac Intel), `linux_amd64`, `linux_arm64`, `windows_amd64` (`.zip`). Checksum ada di `checksums.txt`.

### Dari source

Butuh Go 1.27+ (sesuai `go.mod`).

```
go build -o cchat .
```

## Rilis (untuk maintainer)

```
go test ./... && git tag v0.1.0 && git push origin v0.1.0
```

Push tag `v*` memicu GitHub Actions: menjalankan test, membangun binary lima platform, lalu membuat release beserta `checksums.txt`.

## Pemakaian

```
./cchat          # buka TUI
./cchat -print   # cetak daftar sebagai teks
./cchat -version # tampilkan versi
```

| Tombol | Aksi |
|---|---|
| `↑` `↓` / `j` `k` | pindah baris |
| `/` | filter (nama, path, isi pesan) |
| `enter` | `claude --resume <id>` di folder sesi tersebut |
| `o` | buka folder di file manager (Finder / explorer / xdg-open) |
| `q` / `ctrl+c` | keluar |

## Cara kerja

Program memindai `~/.claude/projects/*/*.jsonl`, mengambil `cwd` dan pesan user terakhir dari tiap file (mengabaikan `tool_result`, system reminder, dan subagent), lalu mengurutkan dari yang terbaru. Semuanya dibaca lokal; tidak ada data yang dikirim ke mana pun.

## Batasan

- Chat biasa di Claude Desktop dan sesi cloud tersimpan di server, jadi tidak muncul.
- Path dikunci ke `~/.claude`; `CLAUDE_CONFIG_DIR` belum didukung.
- Format `.jsonl` tidak didokumentasikan resmi dan bisa berubah antar versi Claude Code.
- `enter` gagal bila foldernya sudah tidak ada.
- Aksi `o` di Linux butuh `xdg-open`.
- Binary belum ditandatangani/notarize Apple, jadi macOS memunculkan peringatan Gatekeeper (lihat langkah `xattr` di atas).
