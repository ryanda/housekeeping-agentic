# Desain: cchat multi-sumber

Status: sudah diimplementasi.

## Tujuan

Satu TUI untuk melihat, mencari, dan loncat ke folder sesi dari Claude Code, pi, commandcode, opencode, Codex, dan Cursor.

Di luar cakupan: resume sesi (yang sekarang ada di `enter` dihapus), statistik token/biaya, menyimpan arsip permanen.

## Keputusan

- Index SQLite lewat `modernc.org/sqlite` (Go murni, `CGO_ENABLED=0` tetap bisa). DuckDB ditolak: driver Go-nya butuh CGO.
- Index hanya cache. Boleh dihapus kapan saja; sesi yang hilang dari sumber ikut hilang dari index.
- Yang dicari: teks user dan jawaban asisten. Output tool, thinking, subagent, dan teks sistem tidak di-ingest.
- Sesi yang diarsipkan user di aplikasinya tidak ditampilkan.
- `go.mod` diturunkan dari `go 1.27.5` ke `go 1.26.4` (sudah diuji dengan `modernc.org/sqlite` v1.64.0).

## Sumber (semua dibuka read-only)

| Sumber | Daftar sesi dan cwd | Pesan | Dilewati |
|---|---|---|---|
| Claude Code | `~/.claude/projects/*/*.jsonl` | sama | `isMeta`, `isSidechain`, noise (lihat `main.go`) |
| pi | `~/.pi/agent/sessions/*/*.jsonl`, ID dan cwd dari baris `type:"session"` | `type:"message"`, role `user`/`assistant` | blok `<skill` |
| commandcode | `~/.commandcode/projects/*/*.jsonl`, format sama dengan pi | sama | `*.checkpoints.jsonl`, `tool_result`, `meta.source` berawalan `background-agent:` |
| opencode | `~/.local/share/opencode/opencode.db`: `session` | `message` + `part` (`type=text`) | `parent_id` terisi, `synthetic`. Jangan pakai `session_v2` (sudah tidak diisi) |
| Codex | `~/.codex/state_5.sqlite`: `threads` | `thread_history_1.sqlite`: `thread_items` | `source` berawalan `{` (subagent). Rollout `.zst` tidak dibuka |
| Cursor CLI | `~/.cursor/chats/*/*/meta.json` | `~/.cursor/projects/*/agent-transcripts/*/*.jsonl` | `isSubagent`, tanpa `hasConversation` |
| Cursor IDE | `state.vscdb`: `composerHeaders` | transcript yang sama, teks user di dalam `<user_query>` | `isSubagent`, draft, tanpa folder atau transcript |

Satu parser dipakai bersama untuk pi dan commandcode.

Catatan:
- Waktu sesi Cursor adalah aktivitas terakhir, bukan waktu pesan user terakhir.
- Codex: pesan asisten adalah `item_type = 'agentMessage'` (field `text`).
- Path di atas baru diverifikasi di macOS. Path Linux/Windows untuk Cursor dan Claude Desktop belum dicek.

### Sesi dengan isi tidak lengkap

Untuk sesi Claude yang transcript-nya sudah terhapus, ditandai "isi tidak lengkap":

- Metadata Claude Desktop (`~/Library/Application Support/Claude/claude-code-sessions/**/*.json`): `cliSessionId`, `cwd`, `title`, `lastActivityAt`.
- `~/.claude/history.jsonl`: prompt user saja, dikelompokkan per `sessionId`.

Prioritas jika ID sama: transcript, lalu gabungan metadata Desktop dan history.

### Penanda arsip

| Sumber | Penanda |
|---|---|
| Claude | `isArchived` di metadata Desktop, dicocokkan lewat `cliSessionId` (berlaku juga untuk transcript dan history) |
| Cursor IDE | `composerHeaders.isArchived` |
| Codex | `threads.archived` |
| opencode | `session.time_archived` |
| pi, commandcode, Cursor CLI | tidak ditemukan penanda arsip |

Penanda diperiksa ulang di setiap ingest, karena mengarsipkan sesi tidak mengubah file transcript.

## Index

Lokasi: `os.UserCacheDir()/cchat/index.db`, permission `0600` (berisi salinan percakapan).

```sql
CREATE TABLE session (
  tool TEXT, id TEXT, cwd TEXT, title TEXT,
  last_at INTEGER, last_message TEXT,
  partial INTEGER,   -- 1 = isi tidak lengkap
  stamp TEXT,        -- penanda perubahan: mtime+size file, atau updated_at baris DB
  PRIMARY KEY (tool, id)
);
CREATE TABLE message (n INTEGER PRIMARY KEY, tool TEXT, id TEXT, role TEXT, ts INTEGER, text TEXT);
CREATE INDEX message_session ON message (tool, id);
-- FTS5 di atas tabel message (diisi trigger); hapus per sesi jadi tidak perlu memindai FTS
CREATE VIRTUAL TABLE message_fts USING fts5(text, content='message', content_rowid='n', tokenize='trigram');
```

- Skema berubah: naikkan `PRAGMA user_version`, hapus index, bangun ulang.
- WAL dan `busy_timeout`, supaya dua `cchat` yang jalan bersamaan tidak saling gagal.
- Trigram butuh minimal 3 karakter; kata yang lebih pendek pakai `LIKE`.

## Ingest

1. TUI langsung tampil dari index.
2. Di belakang layar, tiap sumber jalan paralel: bandingkan `stamp`, baca ulang hanya sesi yang berubah, hapus yang sudah tidak ada atau diarsipkan.
3. Sumber yang gagal dibaca memunculkan peringatan dan datanya di index dibiarkan; sumber lain tetap jalan.
4. Sumber yang tidak terpasang dilewati tanpa peringatan.

Run pertama lambat karena membaca semuanya; tampilkan progres.

## TUI

- Daftar: label tool, nama folder, path relatif, waktu, pesan user terakhir.
- `/`: filter daftar (tool, folder, pesan terakhir).
- `s`: cari teks di semua percakapan.
- `v`: lihat percakapan (`bubbles/viewport`), dibaca dari index.
- `enter`: loncat ke folder. `o`: buka di file manager.

`-print` tetap ada: ingest dulu, lalu cetak.

### Loncat ke folder

Program tidak bisa mengubah direktori shell. TUI digambar ke stderr, dan `enter` mencetak path ke stdout lalu keluar. Di `.zshrc`:

```sh
cj() { local d; d="$(command cchat)" && [ -n "$d" ] && cd "$d"; }
```

Renderer `lipgloss` perlu diarahkan ke stderr supaya warna tidak hilang. Folder yang sudah tidak ada: tampilkan pesan, jangan keluar.

## Struktur kode

Tetap satu paket: `main.go` (TUI), `index.go` (skema, ingest, cari), `source.go` (bersama), `source_*.go` (satu per sumber, pi dan commandcode satu file).

## Urutan pengerjaan

1. `go.mod`, index, sumber Claude, hapus resume, loncat folder.
2. Lihat percakapan dan cari.
3. pi dan commandcode.
4. opencode, Codex, Cursor.
5. Sesi tidak lengkap, README, AGENTS.md.

Tiap sumber punya test dengan data buatan. Jangan commit data sesi asli.
