package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"doodlebook/hooks"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"
)

func registerAgentCommands(app *pocketbase.PocketBase) {
	app.RootCmd.AddCommand(&cobra.Command{
		Use:   "mcp-stdio",
		Short: "Serve DoodleBook MCP tools over stdin/stdout JSON-RPC 2.0",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.Bootstrap(); err != nil {
				return err
			}
			_ = app.RunAppMigrations()
			scanner := bufio.NewScanner(os.Stdin)
			scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
			for scanner.Scan() {
				line := strings.TrimSpace(scanner.Text())
				if line == "" {
					continue
				}
				var req hooks.MCPRequest
				if json.Unmarshal([]byte(line), &req) != nil {
					continue
				}
				resp := hooks.HandleMCPRequest(app, req)
				out, _ := json.Marshal(resp)
				fmt.Println(string(out))
			}
			return scanner.Err()
		},
	})

	app.RootCmd.AddCommand(&cobra.Command{
		Use:   "import-plan [plan-dir] [project-id]",
		Short: "Import .plan/*.json wave tasks into DoodleBook tasks collection",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.Bootstrap(); err != nil {
				return err
			}
			_ = app.RunAppMigrations()
			planDir := args[0]
			projectId := ""
			if len(args) > 1 {
				projectId = args[1]
			}
			col, err := app.FindCollectionByNameOrId("tasks")
			if err != nil {
				return err
			}
			if projectId == "" {
				if projects, err := app.FindAllRecords("projects"); err == nil && len(projects) > 0 {
					projectId = projects[0].Id
				}
			}
			files, _ := filepath.Glob(filepath.Join(planDir, "waves", "*.json"))
			imported := 0
			for _, f := range files {
				raw, err := os.ReadFile(f)
				if err != nil {
					continue
				}
				var wave struct {
					Wave  string `json:"wave"`
					Tasks []struct {
						ID    string   `json:"id"`
						Title string   `json:"title"`
						Globs []string `json:"owner_globs"`
					} `json:"tasks"`
				}
				if json.Unmarshal(raw, &wave) != nil {
					continue
				}
				for _, t := range wave.Tasks {
					rec := core.NewRecord(col)
					rec.Set("project", projectId)
					rec.Set("type", "task")
					rec.Set("status", "todo")
					rec.Set("priority", "medium")
					rec.Set("title", fmt.Sprintf("[%s] %s", t.ID, t.Title))
					rec.Set("wave", wave.Wave)
					if len(t.Globs) > 0 {
						g, _ := json.Marshal(t.Globs)
						rec.Set("ownerGlobs", string(g))
					}
					if app.Save(rec) == nil {
						imported++
					}
				}
			}
			fmt.Printf("Imported %d tasks from %s\n", imported, planDir)
			return nil
		},
	})
}
