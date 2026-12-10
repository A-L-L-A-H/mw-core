---
name: doodlebook-maintainer
description: Panduan universal untuk memelihara repositori DoodleBook (Go + PocketBase + go-git + Shablon + Vite) serta mengeksekusi roadmap di ./plan/ sesuai skema ./task/. Gunakan saat menambah fitur, memperbaiki bug, membuat migrasi, atau menjalankan rencana kerja di ./plan/.
---

# DoodleBook Maintainer Skill

Skill ini bersifat universal dan dapat dipakai oleh berbagai AI coding agent (Claude Code, Codex, OpenCode, Cursor, xKCode, dll.).

## Referensi Proyek
- Instruksi utama: `./AGENTS.md`
- Spesifikasi peran spesialis:
  - Backend (Go / PocketBase / go-git / Goja): `./.agents/agents/doodlebook-backend.md`
  - Frontend (Shablon / Vite / CSS / RemixIcon): `./.agents/agents/doodlebook-frontend.md`
  - QA & Audit: `./.agents/agents/doodlebook-qa.md`
- Standar Skema Plan: `./task/README.md` dan `./task/*.schema.json`
- Daftar Roadmap: `./plan/index.json`

## Alur Eksekusi Task Plan
1. Baca `./plan/index.json` untuk memilih kelompok berstatus `"pending"` berdasarkan `order`.
2. Baca `task.json`, `schema.json`, dan `checklist.json` pada folder `./plan/<YYYYMMDD-HHmmss>-<group>/`.
3. Kerjakan perubahan backend (`migrations/`, `hooks/`, `doodlebook.go`) dan frontend (`ui/src/`) sesuai pola pada `AGENTS.md`.
4. Jalankan verifikasi:
   - `cd ui && bun run build`
   - `go run ./apps/server/cmd/doodlebook --dir /tmp/doodlebook-check migrate up` (lalu hapus folder temp)
   - `go vet ./... && go test ./...`
5. Setelah seluruh `acceptanceCriteria` terpenuhi, ubah `"status"` menjadi `"completed"` pada `checklist.json`, `task.json`, dan `./plan/index.json`.
