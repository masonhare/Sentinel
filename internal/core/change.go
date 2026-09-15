package core

import (
	"errors"
	"strings"
	"time"
)

type RiskLevel string

const (
	RiskLow      RiskLevel = "low"
	RiskMedium   RiskLevel = "medium"
	RiskHigh     RiskLevel = "high"
	RiskCritical RiskLevel = "critical"
)

type ChangeStatus string

const (
	StatusDetected  ChangeStatus = "detected"
	StatusReviewing ChangeStatus = "reviewing"
	StatusExplained ChangeStatus = "explained"
	StatusDismissed ChangeStatus = "dismissed"
)

type Observation struct {
	DeviceID    string
	Destination string
	Protocol    string
	Bytes       int64
	Connections int
	ObservedAt  time.Time
}

type BehavioralChange struct {
	ID        string
	DeviceID  string
	Summary   string
	Evidence  []Observation
	Risk      RiskLevel
	Status    ChangeStatus
	CreatedAt time.Time
	UpdatedAt time.Time
}

func NewBehavioralChange(id string, deviceID string, summary string, risk RiskLevel, evidence []Observation, now time.Time) (BehavioralChange, error) {
	change := BehavioralChange{
		ID:        strings.TrimSpace(id),
		DeviceID:  strings.TrimSpace(deviceID),
		Summary:   strings.TrimSpace(summary),
		Evidence:  evidence,
		Risk:      risk,
		Status:    StatusDetected,
		CreatedAt: now.UTC(),
		UpdatedAt: now.UTC(),
	}

	if err := change.Validate(); err != nil {
		return BehavioralChange{}, err
	}
	return change, nil
}

func (c BehavioralChange) Validate() error {
	switch {
	case c.ID == "":
		return errors.New("change id is required")
	case c.DeviceID == "":
		return errors.New("device id is required")
	case c.Summary == "":
		return errors.New("change summary is required")
	case !c.Risk.Valid():
		return errors.New("change risk is invalid")
	case !c.Status.Valid():
		return errors.New("change status is invalid")
	case len(c.Evidence) == 0:
		return errors.New("change evidence is required")
	case c.CreatedAt.IsZero():
		return errors.New("change created time is required")
	case c.UpdatedAt.IsZero():
		return errors.New("change updated time is required")
	}

	for _, observation := range c.Evidence {
		if err := observation.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (o Observation) Validate() error {
	switch {
	case strings.TrimSpace(o.DeviceID) == "":
		return errors.New("observation device id is required")
	case strings.TrimSpace(o.Destination) == "":
		return errors.New("observation destination is required")
	case strings.TrimSpace(o.Protocol) == "":
		return errors.New("observation protocol is required")
	case o.Bytes < 0:
		return errors.New("observation bytes cannot be negative")
	case o.Connections < 0:
		return errors.New("observation connections cannot be negative")
	case o.ObservedAt.IsZero():
		return errors.New("observation time is required")
	default:
		return nil
	}
}

func (r RiskLevel) Valid() bool {
	switch r {
	case RiskLow, RiskMedium, RiskHigh, RiskCritical:
		return true
	default:
		return false
	}
}

func (s ChangeStatus) Valid() bool {
	switch s {
	case StatusDetected, StatusReviewing, StatusExplained, StatusDismissed:
		return true
	default:
		return false
	}
}
