package workspacestatus

import (
	"net/url"
	"strings"
)

func normalizeRemote(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "-" {
		return ""
	}

	u, err := url.Parse(raw)
	if err != nil {
		if strings.Contains(raw, "@") && strings.Contains(raw, ":") && !strings.Contains(raw, "://") {
			parts := strings.SplitN(raw[strings.Index(raw, "@")+1:], ":", 2)
			if len(parts) == 2 {
				host := strings.ToLower(strings.TrimSpace(parts[0]))
				path := strings.Trim(strings.TrimSuffix(parts[1], ".git"), "/")
				return "https://" + host + "/" + strings.ToLower(path)
			}
		}
		return strings.ToLower(strings.TrimSuffix(raw, ".git"))
	}

	if u.Host != "" {
		host := strings.ToLower(u.Hostname())
		path := strings.ToLower(strings.TrimSuffix(u.Path, ".git"))
		path = strings.Trim(path, "/")
		if host != "" {
			return "https://" + host + "/" + path
		}
	}

	if strings.Contains(raw, "@") && strings.Contains(raw, ":") && !strings.Contains(raw, "://") {
		parts := strings.SplitN(raw[strings.Index(raw, "@")+1:], ":", 2)
		if len(parts) == 2 {
			host := strings.ToLower(parts[0])
			path := strings.ToLower(strings.TrimSuffix(parts[1], ".git"))
			return "https://" + host + "/" + strings.Trim(path, "/")
		}
	}
	return strings.ToLower(strings.TrimSuffix(raw, ".git"))
}

func redactRemoteURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "-" {
		return "-"
	}

	// SCP-style remotes (git@host:path or user:password@host:path).
	if !strings.Contains(raw, "://") {
		if at := strings.Index(raw, "@"); at >= 0 {
			remainder := raw[at+1:]
			colon := strings.Index(remainder, ":")
			if colon >= 0 {
				host := remainder[:colon]
				path := remainder[colon+1:]
				path = strings.SplitN(path, "?", 2)[0]
				path = strings.SplitN(path, "#", 2)[0]
				left := strings.ToLower(raw[:at])
				if left == "git" {
					return "git@" + host + ":" + path
				}
				return host + ":" + path
			}
		}
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "-"
	}

	cleanURL := *u
	cleanURL.RawQuery = ""
	cleanURL.ForceQuery = false
	cleanURL.Fragment = ""
	if u.User != nil {
		if u.Scheme == "http" || u.Scheme == "https" {
			cleanURL.User = nil
		} else {
			// Preserve SSH usernames such as "git", but remove passwords and tokens.
			cleanURL.User = url.User(u.User.Username())
		}
	}
	return cleanURL.String()
}

func expectedRemote(github string) string {
	github = strings.TrimSpace(github)
	if github == "" {
		return "-"
	}
	github = strings.SplitN(github, "?", 2)[0]
	github = strings.SplitN(github, "#", 2)[0]
	if strings.Contains(github, "://") || strings.Contains(github, "@") {
		return "-"
	}
	github = strings.TrimSuffix(github, ".git")
	if github == "" {
		return "-"
	}
	return "https://github.com/" + github + ".git"
}
