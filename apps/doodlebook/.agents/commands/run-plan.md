---
description: Eksekusi kelompok task dari ./plan/ secara otonom sesuai standar ./task/
argument-hint: <all | nama-folder-plan>
---

Baca `./AGENTS.md`, `./task/README.md`, dan `./plan/index.json`.

Target eksekusi: `$ARGUMENTS` (jika kosong atau `all`, eksekusi seluruh kelompok berstatus `"pending"` secara berurutan dari `order` terkecil; jika berisi nama/ID folder, fokus pada folder tersebut).

Aturan eksekusi otonom:
1. Baca `task.json`, `schema.json`, dan `checklist.json` di folder target.
2. Ikuti `AGENTS.md`, peran spesialis di `.agents/agents/`, serta `targetFiles`, `reusableSymbols`, dan `schema.json`.
3. Jalankan setiap `verifyCommand` pada `checklist.json` dan `verification.commands` pada `task.json` (`cd ui && bun run build`, `migrate up` di folder temp, dan `go test ./...`).
4. Jangan berhenti sebelum seluruh `acceptanceCriteria` terverifikasi; perbaiki jika ada kegagalan test atau build.
5. Setelah lolos semua verifikasi, update `status` menjadi `"completed"` di `checklist.json`, `task.json`, dan `./plan/index.json`, lalu laporkan hasilnya dengan ringkas dan akurat.
