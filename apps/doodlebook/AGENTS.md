# AGENTS.md — DoodleBook Workspace Guide

## 1. Gambaran Proyek
**DoodleBook** adalah aplikasi self-hosted Git web server, forum diskusi, manajemen proyek terpadu (Tasks, Tickets, Milestones), dan mesin otomasi visual ala n8n dalam satu executable.
- **Backend**: Go 1.27, PocketBase v0.43.1, `go-git/v6` (HTTP read-only + SSH read/write), Goja JS VM (`github.com/dop251/goja`), module `doodlebook`.
- **Frontend**: Vanilla ES Modules + **Shablon** (`t.*`, `store()`, `watch()`, `router()`), **Vite 8**, **RemixIcon**, **PrismJS**, **markdown-it**, **DOMPurify**, **PocketBase JS SDK**.

## 2. Peta Direktori Kritis
- `doodlebook.go` — Entry point registrasi app, static SPA handler, CSP, dan seluruh hooks.
- `apps/server/cmd/doodlebook/main.go` — Binary CLI (`serve`, `migrate`, `update`, flag `--ssh`).
- `hooks/` — Logika backend:
  - `tasks.go`: auto-increment ID `{projectId}-{number}`, validasi same-project, event trigger `task_created` / `task_status_changed`, `ProcessCommitTaskReferences` (`fixes #N`).
  - `workflows.go`: engine DAG, node (`node_condition`, `node_http_request`, `node_js_code` Goja, `node_task_action`, `node_send_email`), cron sync, endpoint `POST /api/workflows/run/{workflowId}` & webhook `/api/workflows/webhook/{workflowId}`.
  - `gitOverHTTP.go` & `gitOverSSH.go`: Git server + hook `git-receive-pack` untuk `git_push` & auto-close task.
  - `quickMaintainerCheck.go`, `reservedNames.go`, `notificationsCreate.go`, `updateMentionsOnUsernameChange.go`.
- `migrations/` — Migrasi schema PocketBase (`1792683482` s/d `1794000003_tasks_comments_and_fixes.go`).
- `ui/src/` — Sumber frontend:
  - `store.js`, `router.js`, `pb.js`, `main.js`, `utils.js`
  - `tasks/` (`pageTasks.js`, `taskCard.js`, `taskUpsertModal.js`, `milestoneUpsertModal.js`)
  - `workflows/` (`pageWorkflows.js`, `pageWorkflowEditor.js`, `workflowNodeModal.js`)
  - `css/` (`_main.css`, `form.css`, `base.css`, `remixicon.css`, `tasks.css`, `workflows.css`)
- `task/` & `plan/` — Standar skema JSON (`./task/*.schema.json`) dan roadmap berurutan (`./plan/index.json`).
- `.agents/` — Konfigurasi universal lintas AI coding agent:
  - `.agents/agents/doodlebook-backend.md` — Spesialis Go, PocketBase, migrasi, `go-git`, & workflow engine.
  - `.agents/agents/doodlebook-frontend.md` — Spesialis UI Shablon, Vite, CSS, Kanban Tasks, & Node Canvas.
  - `.agents/agents/doodlebook-qa.md` — Spesialis verifikasi JSON schema, build, migrasi DB, & `go test`.
  - `.agents/commands/run-plan.md` — Command `/run-plan` untuk mengeksekusi roadmap di `./plan/`.
  - `.agents/skills/doodlebook-maintainer/SKILL.md` — Skill universal pemeliharaan DoodleBook.
- `api_*_test.go` — API & integration tests Go.

## 3. Aturan Build, Migrasi & Pengujian
- **Build Frontend** (di mesin ini `npm` shim bermasalah; selalu gunakan `bun`):
  ```sh
  cd ui && bun run build
  ```
- **Uji Migrasi Database Bersih**:
  ```sh
  go run ./apps/server/cmd/doodlebook --dir /tmp/doodlebook-check migrate up
  ```
- **Jalankan Test Suite Go**:
  ```sh
  go test ./...
  ```
- **Compile Binary Tunggal**:
  ```sh
  CGO_ENABLED=0 go build -o doodlebook.exe ./apps/server/cmd/doodlebook
  ```

## 4. Invarian Arsitektur & Konvensi Wajib
1. **Collection IDs PocketBase** (jangan salah relasi!):
   - `projects`: `pbc_484305853`
   - `repositories`: `pbc_1354398535` (JANGAN tertukar dengan `channels`: `pbc_866841005`)
   - `discussions`: `pbc_1125843985`
   - `labels`: `pbc_2193784671`
   - `milestones`: `pbc_dlbk_milestones`
   - `tasks`: `pbc_dlbk_tasks`
   - `taskComments`: `pbc_dlbk_task_comments`
   - `workflows`: `pbc_dlbk_workflows`
   - `workflowExecutions`: `pbc_dlbk_workflow_executions`
2. **Keamanan & Isolasi**:
   - Jaga aturan ban (`bans_via_user`), batasan field non-maintainer di `tasks`, dan `hooks/quickMaintainerCheck.go`.
   - `EmitWorkflowEvent` wajib terisolasi per `project` bila `payload["project"]` ada.
   - Jangan daftarkan route wildcard method (`Any`) jika bentrok dengan `GET /{path...}` di Go `ServeMux`; gunakan registrasi method eksplisit.
3. **Frontend Shablon & CSS**:
   - Jangan perkenalkan React/Vue/framework lain; tetap gunakan `t.*`, `store()`, dan `watch()`.
   - Input/textarea/select wajib dibungkus `<div className="field">` (`ui/src/css/form.css`); grup vertikal di modal gunakan `.grid.sm` + `.col-sm-12` (bukan `.fields`).
   - Pastikan setiap class `ri-*` yang dipakai benar-benar ada di `ui/src/css/remixicon.css`.
4. **Branding**:
   - Gunakan **DoodleBook**, prefix env `DOODLEBOOK_*`, auth store `__doodlebook_user__`, dan `doodlebook*` untuk key lokal.
5. **Eksekusi Plan & Subagent Universal (`./plan/`, `./task/`, & `./.agents/`)**:
   - Setiap fitur baru mengacu pada `./task/*.schema.json` dan memperbarui status pada `checklist.json`, `task.json`, dan `./plan/index.json` setelah seluruh `verification.commands` lulus.
   - Rujuk peran spesialis di `.agents/agents/` (`doodlebook-backend.md`, `doodlebook-frontend.md`, `doodlebook-qa.md`), skill `.agents/skills/doodlebook-maintainer/SKILL.md`, serta command `.agents/commands/run-plan.md` agar alur kerja konsisten di berbagai AI agent (Claude Code, Codex, OpenCode, Cursor, xKCode, dll.).
