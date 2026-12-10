package telemetry

import "sync/atomic"

var events atomic.Uint64

func Inc(name string) { events.Add(1) }

func Count() uint64 { return events.Load() }
