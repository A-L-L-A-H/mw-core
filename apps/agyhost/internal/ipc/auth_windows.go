//go:build windows

package ipc

import (
	"errors"
	"fmt"
)

func PeerSID(conn any) (string, error) {
	return "", errors.New("peer SID check unavailable in phase 0 scaffold")
}

func PipeDACL(sid string) (string, error) {
	if sid == "" {
		return "", errors.New("empty SID")
	}
	return fmt.Sprintf("D:P(A;;GA;;;%s)(A;;GA;;;BA)", sid), nil
}
