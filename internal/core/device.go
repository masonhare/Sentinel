package core

import (
	"context"
	"time"
)

// DeviceTraffic represents aggregate traffic totals and activity for a known device.
type DeviceTraffic struct {
	DeviceID         string    `json:"deviceId"`
	LastSeen         time.Time `json:"lastSeen"`
	TotalBytes       int64     `json:"totalBytes"`
	TotalConnections int       `json:"totalConnections"`
}

// DeviceReader queries known devices and their aggregate traffic metrics.
type DeviceReader interface {
	// ListDevices returns all known devices ordered by DeviceID ascending.
	// An empty store returns an empty slice, not an error. Returned timestamps
	// must be in UTC.
	ListDevices(ctx context.Context) ([]DeviceTraffic, error)
}
