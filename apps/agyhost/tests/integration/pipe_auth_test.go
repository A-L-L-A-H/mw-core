//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/A-L-L-A-H/mw-agyhost/internal/ipc"
)

func TestPipeAuthRejectsUnknownPeer(t *testing.T) {
	if _, err := ipc.PeerSID(nil); err == nil {
		t.Fatal("expected Phase 0 peer SID stub to reject unknown peer")
	}
	_ = context.Background()
	_ = time.Second
}
