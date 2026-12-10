# DoodleBook

DoodleBook is a self-hosted Git web server, discussions board, unified project management, and visual workflow automation server in a single executable. It is a fork of [BugStage](https://bugstage.dev) and is built with [PocketBase](https://pocketbase.io), [go-git](https://github.com/go-git/go-git), [Shablon](https://ganigeorgiev.com/shablon), and Vite.

> DoodleBook adds Task/Ticket/Milestone project management and an n8n-like visual workflow automation engine on top of the original BugStage feature set.

## Features

- Git hosting over HTTP (read-only clone/fetch) and SSH (read/write for maintainers)
- Projects, repositories, releases, channels, discussions, comments, labels, and categories
- Unified Tasks & Tickets with Kanban board, list view, sprints/milestones, priorities, assignees, due dates, labels, and Git/discussion references
- Visual Workflow Automation with a node canvas editor, triggers (webhook, cron, Git push, task/discussion events), actions (HTTP request, JavaScript via Goja, task actions, email), and execution logs
- Authentication, maintainers, bans, SSH keys, notifications, and realtime updates powered by PocketBase
- Extensible with PocketBase Go hooks and JS `pb_hooks`

## Local setup

1. Install Go 1.27+ and Node.js/npm (for UI development).
2. Build the UI and run the server:
   ```sh
   cd ui && npm install && npm run build && cd ..
   go run ./apps/server/cmd/doodlebook serve
   ```
3. Open `http://127.0.0.1:8090` and create the first superuser from the installer page. A maintainer account is created automatically with the same credentials.

For a production build you can also use `CGO_ENABLED=0 go build ./apps/server/cmd/doodlebook` and deploy the resulting single binary together with its `pb_data` directory.

## Configuration

- Application name, URL, mailer, backups, OAuth2, and other system settings are managed from the PocketBase Dashboard (`/_/#/settings`).
- Git SSH listens by default on port `8022`; use `--ssh` to override it.
- Git smart HTTP worker/timeouts can be configured with `DOODLEBOOK_SMART_HTTP_MAX_WORKERS` and `DOODLEBOOK_SMART_HTTP_MAX_EXEC_TIME` (the legacy `BUGSTAGE_*` names are still accepted).
- UI build environment variables use the `DOODLEBOOK_` prefix (see `ui/.env`).

## Extending

DoodleBook is a regular Go package and can be extended with PocketBase Go hooks:

```go
package main

import (
    "log"

    "ganigeorgiev.com/pocketbase/pocketbase/core"
    "doodlebook"
)

func main() {
    app := doodlebook.New()

    app.OnRecordCreateRequest("comments").BindFunc(func(e *core.RecordRequestEvent) error {
        log.Println(e.Record.GetString("content"))
        return e.Next()
    })

    if err := app.Start(); err != nil {
        log.Fatal(err)
    }
}
```

JavaScript `pb_hooks/*.pb.js` files next to the executable are supported as in stock PocketBase.

## Docker

Build and run with Docker Compose:

```sh
docker compose up --build
```

This exposes HTTP on port `8090` and Git SSH on port `8022`. PocketBase data is stored in the named volume `pb_data`.

## License

MIT. See [LICENSE.md](LICENSE.md).
