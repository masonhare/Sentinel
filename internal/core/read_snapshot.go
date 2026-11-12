package core

import "context"

// AuditReader exposes one immutable read view, including persisted device labels.
type AuditReader interface {
	ObservationReader
	DeviceReader
	BaselineReader
	ChangeReader
	DeviceIdentity(string) (string, []string, string)
}
type AuditSnapshotProvider interface {
	SnapshotSource() string
	WithReadSnapshot(context.Context, func(AuditReader) error) error
}
