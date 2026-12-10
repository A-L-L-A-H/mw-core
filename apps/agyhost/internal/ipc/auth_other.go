//go:build !windows

package ipc

import "errors"

func PeerSID(conn any) (string, error) { return "", errors.New("unsupported") }

func PipeDACL(sid string) (string, error) { return "", errors.New("unsupported") }
