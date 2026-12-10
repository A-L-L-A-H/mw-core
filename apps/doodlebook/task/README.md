# DoodleBook Task & Plan Schema Standard (`./task`)

Direktori `./task/` berisi skema standar (JSON Schema Draft 2020-12) untuk seluruh perencanaan kerja di `./plan/`.

## Struktur Folder Standar

```text
./task/
  ├── README.md
  ├── plan-index.schema.json    # Skema untuk ./plan/index.json
  ├── task.schema.json          # Skema untuk ./plan/<YYYYMMDD-HHmmss>-<nama-kelompok>/task.json
  ├── schema-spec.schema.json   # Skema untuk ./plan/<YYYYMMDD-HHmmss>-<nama-kelompok>/schema.json
  └── checklist.schema.json     # Skema untuk ./plan/<YYYYMMDD-HHmmss>-<nama-kelompok>/checklist.json

./plan/
  ├── index.json
  └── <YYYYMMDD-HHmmss>-<nama-kelompok-task>/
      ├── task.json             # Spesifikasi detail task, file target, reusable code, & verifikasi
      ├── schema.json           # Spesifikasi koleksi PocketBase, endpoint API, & trigger/node workflow
      └── checklist.json        # Daftar cek langkah eksekusi atomik & command verifikasi
```

## Konvensi Penamaan Folder
- Format: `YYYYMMDD-HHmmss-<slug-kelompok-task>` (contoh: `20261209-171500-live-verification-build`).
- Angka timestamp berurutan memudahkan sorting otomatis sesuai urutan prioritas eksekusi dari paling mudah ke kompleks.
- Setiap `task.json` mereferensikan `../../task/task.schema.json` di field `$schema`.
