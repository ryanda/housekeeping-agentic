# cchat

TUI untuk melihat, mencari, dan loncat ke folder sesi agent coding dari semua folder dalam satu daftar. Dibuat dengan Go dan [Bubble Tea](https://github.com/charmbracelet/bubbletea).

Sumber: Claude Code (CLI, VS Code, Desktop), pi, commandcode, opencode, Codex, dan Cursor (CLI dan IDE).

Setiap baris menampilkan nama direktori, tool, path relatif dari `~`, waktu, dan awal pesan user terakhir. Sesi yang diarsipkan di aplikasinya tidak ditampilkan.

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

Butuh Go 1.26.4+ (sesuai `go.mod`).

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
cchat            # buka TUI
cchat -print     # cetak daftar sebagai teks
cchat -version   # tampilkan versi
```

| Tombol | Aksi |
|---|---|
| `↑` `↓` / `j` `k` | pindah baris |
| `/` | filter daftar (tool, folder, judul, pesan terakhir) |
| `s` | cari teks di semua percakapan (`esc` untuk kembali) |
| `v` | lihat percakapan |
| `enter` | keluar dan cetak folder sesi (lihat di bawah) |
| `o` | buka folder di file manager (Finder / explorer / xdg-open) |
| `q` / `ctrl+c` | keluar |

### Loncat ke folder

Program tidak bisa mengubah direktori shell, jadi tambahkan fungsi ini ke `~/.zshrc` atau `~/.bashrc`, lalu jalankan `cj`:

```sh
cj() { local d; d="$(command cchat)" && [ -n "$d" ] && cd "$d"; }
```

## Cara kerja

Data tiap tool dibaca (read-only) lalu disalin ke index SQLite di folder cache user (`~/Library/Caches/cchat/index.db` di macOS, `~/.cache/cchat/` di Linux). TUI tampil dari index, lalu memperbaruinya di belakang layar; hanya sesi yang berubah yang dibaca ulang. Semuanya lokal, tidak ada data yang dikirim ke mana pun.

Index hanya cache dan boleh dihapus kapan saja. Isinya salinan percakapan (permission `0600`). Run pertama bisa memakan puluhan detik.

## Batasan

- Baru diuji di macOS. Lokasi data Cursor dan Claude Desktop di Linux/Windows belum diverifikasi.
- Format data semua tool tidak didokumentasikan resmi dan bisa berubah antar versi.
- Sesi Claude yang transcript-nya sudah terhapus tampil sebagai "isi tidak lengkap" (hanya judul dan/atau prompt). Claude Code menghapus transcript setelah 30 hari kecuali `cleanupPeriodDays` diubah.
- Waktu sesi Cursor adalah aktivitas terakhir, bukan waktu pesan user terakhir.
- Chat biasa di Claude Desktop atau ChatGPT dan sesi cloud tidak tersimpan di disk, jadi tidak muncul.
- Path seperti `~/.claude` dikunci; `CLAUDE_CONFIG_DIR` dan sejenisnya belum didukung.
- Aksi `o` di Linux butuh `xdg-open`.
- Binary belum ditandatangani/notarize Apple, jadi macOS memunculkan peringatan Gatekeeper (lihat langkah `xattr` di atas).
