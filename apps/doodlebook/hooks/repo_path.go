package hooks

import (
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// findRepoByPath resolves a clone path. Two shapes are accepted:
//
//	/{workspace}/{repo}          legacy, kept so existing remotes keep working
//	/{org}/{workspace}/{repo}    organization-aware
//
// The segment count is what tells them apart, so no redirect table is needed.
// An organization segment narrows the lookup, which matters now that two
// organizations may both own a workspace with the same name.
func findRepoByPath(app core.App, rawPath string) (*core.Record, error) {
	parts := strings.Split(strings.Trim(rawPath, "/"), "/")
	var org, workspace, repo string
	switch len(parts) {
	case 2:
		workspace, repo = parts[0], strings.TrimSuffix(parts[1], ".git")
	case 3:
		org, workspace, repo = parts[0], parts[1], strings.TrimSuffix(parts[2], ".git")
	default:
		return nil, errors.New("invalid repo path format")
	}

	filter := "project.name={:project} && name={:name}"
	params := dbx.Params{"project": workspace, "name": repo}
	if org != "" {
		filter = "project.organization.name={:org} && " + filter
		params["org"] = org
	}

	record, err := app.FindFirstRecordByFilter("repositories", filter, params)
	if err != nil {
		return nil, fmt.Errorf("unable to find repository %s/%s: %w", workspace, repo, err)
	}
	return record, nil
}
