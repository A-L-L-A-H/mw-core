//go:build !windows

package telemetry

func EventLog(source, message string) error { return nil }
