package webhost

import (
	"net/http"

	"github.com/A-L-L-A-H/mw-agyhost/internal/sweeper"
)

func (s *Server) handleSweeperAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, sweeper.BuildAuditReport())
}

func (s *Server) handleSweeperEmpire(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, sweeper.BuildEmpireSweepSummary(""))
}

func (s *Server) handleSweeperWatchdog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	alerts := sweeper.EvaluateTrayWatchdog(sweeper.ListDrives(), sweeper.DefaultTrayWatchdogConfig())
	writeJSON(w, map[string]any{"alerts": alerts})
}
