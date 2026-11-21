package core

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// RiskLevel identifies a finding's severity classification.
type RiskLevel string

const (
	// RiskLow represents a routine behavioral change with minimal expected impact.
	RiskLow RiskLevel = "low"
	// RiskMedium represents a change that should be reviewed but is not urgent.
	RiskMedium RiskLevel = "medium"
	// RiskHigh represents suspicious behavior that needs prompt investigation.
	RiskHigh RiskLevel = "high"
	// RiskCritical represents behavior that may require immediate response.
	RiskCritical RiskLevel = "critical"
)

// ChangeStatus captures the workflow state for a behavioral change.
type ChangeStatus string

const (
	// StatusDetected is the initial state for newly discovered changes.
	StatusDetected ChangeStatus = "detected"
	// StatusReviewing means the change is under active investigation.
	StatusReviewing ChangeStatus = "reviewing"
	// StatusExplained means the behavior has been accounted for.
	StatusExplained ChangeStatus = "explained"
	// StatusDismissed means the change was reviewed and ignored.
	StatusDismissed ChangeStatus = "dismissed"
)

// NotificationStatus captures the lifecycle state of operational alert notifications.
type NotificationStatus string

const (
	// NotificationNone indicates no notification was attempted for this finding.
	NotificationNone NotificationStatus = "none"
	// NotificationExcludedPolicy marks a finding excluded by notification policy.
	NotificationExcludedPolicy NotificationStatus = "excluded_policy"
	// NotificationQueued indicates the notification is queued for dispatch.
	NotificationQueued NotificationStatus = "queued"
	// NotificationDelivered indicates the notification was successfully sent to configured sinks.
	NotificationDelivered NotificationStatus = "delivered"
	// NotificationSuppressedCooldown indicates the notification was suppressed by alert cooldown deduplication.
	NotificationSuppressedCooldown NotificationStatus = "suppressed_cooldown"
	// NotificationFailed indicates notification dispatch encountered an error.
	NotificationFailed NotificationStatus = "failed"
)

// Observation is a single network behavior sample that supports a change.
type Observation struct {
	DeviceID    string
	Destination string
	Protocol    string
	Bytes       int64
	Connections int
	ObservedAt  time.Time
}

// RiskAssessment preserves behavioral risk rationale and its scoring policy at detection time.
type RiskAssessment struct {
	Policy  string
	Reason  string
	Factors []string
}

// BehavioralChange records a detected deviation and its review evidence.
type BehavioralChange struct {
	RiskAssessment *RiskAssessment

	DetectedBaseline   *BaselineSnapshot
	Notes              string
	ReviewedBy         string
	NotesUpdatedAt     time.Time
	ID                 string
	DeviceID           string
	Summary            string
	Evidence           []Observation
	Risk               RiskLevel
	Status             ChangeStatus
	CreatedAt          time.Time
	UpdatedAt          time.Time
	NotificationStatus NotificationStatus
	NotifiedAt         time.Time
	NotificationError  string
}

// NewBehavioralChange normalizes caller input and returns only valid changes.
func NewBehavioralChange(id string, deviceID string, summary string, risk RiskLevel, evidence []Observation, now time.Time) (BehavioralChange, error) {
	change := BehavioralChange{
		ID:                 strings.TrimSpace(id),
		DeviceID:           strings.TrimSpace(deviceID),
		Summary:            strings.TrimSpace(summary),
		Evidence:           evidence,
		Risk:               risk,
		Status:             StatusDetected,
		CreatedAt:          now.UTC(),
		UpdatedAt:          now.UTC(),
		NotificationStatus: NotificationNone,
	}

	if err := change.Validate(); err != nil {
		return BehavioralChange{}, err
	}
	return change, nil
}

// Validate enforces the minimum data required to store or process a change.
func (c BehavioralChange) Validate() error {
	if c.RiskAssessment != nil && (strings.TrimSpace(c.RiskAssessment.Policy) == "" || strings.TrimSpace(c.RiskAssessment.Reason) == "" || len(c.RiskAssessment.Factors) == 0) {
		return errors.New("risk assessment requires a policy, reason and factors")
	}
	if c.DetectedBaseline != nil && (c.DetectedBaseline.DeviceID != c.DeviceID || c.DetectedBaseline.Validate() != nil) {
		return errors.New("invalid detection baseline context")
	}
	if err := ValidateAnnotations(c.Notes, c.ReviewedBy); err != nil {
		return err
	}
	switch {
	case strings.TrimSpace(c.ID) == "":
		return errors.New("change id is required")
	case strings.TrimSpace(c.DeviceID) == "":
		return errors.New("device id is required")
	case strings.TrimSpace(c.Summary) == "":
		return errors.New("change summary is required")
	case !c.Risk.Valid():
		return errors.New("change risk is invalid")
	case !c.Status.Valid():
		return errors.New("change status is invalid")
	case !c.NotificationStatus.Valid():
		return errors.New("change notification status is invalid")
	case len(c.Evidence) == 0:
		return errors.New("change evidence is required")
	case c.CreatedAt.IsZero():
		return errors.New("change created time is required")
	case c.UpdatedAt.IsZero():
		return errors.New("change updated time is required")
	}

	// Evidence is validated after the change-level fields so callers get the
	// most direct error for malformed top-level changes first.
	for _, observation := range c.Evidence {
		if err := observation.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Validate checks that an observation contains usable identifying and metric data.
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

// Valid reports whether the risk level is part of the supported risk taxonomy.
func (r RiskLevel) Valid() bool {
	switch r {
	case RiskLow, RiskMedium, RiskHigh, RiskCritical:
		return true
	default:
		return false
	}
}

// Valid reports whether the status is part of the supported review workflow.
func (s ChangeStatus) Valid() bool {
	switch s {
	case StatusDetected, StatusReviewing, StatusExplained, StatusDismissed:
		return true
	default:
		return false
	}
}

// Valid reports whether the notification status is recognized.
func (s NotificationStatus) Valid() bool {
	switch s {
	case "", NotificationNone, NotificationExcludedPolicy, NotificationQueued, NotificationDelivered, NotificationSuppressedCooldown, NotificationFailed:
		return true
	default:
		return false
	}
}

// MaxNotesLength limits investigation-note length in Unicode characters.
// Annotation limits count Unicode characters, not bytes.
const MaxNotesLength = 4000

// MaxReviewedByLength limits reviewer-name length in Unicode characters.
const MaxReviewedByLength = 200

// ValidateAnnotations checks note and reviewer limits in Unicode characters.
func ValidateAnnotations(notes, reviewedBy string) error {
	if !utf8.ValidString(notes) || !utf8.ValidString(reviewedBy) {
		return errors.New("annotations must be valid UTF-8")
	}
	if utf8.RuneCountInString(notes) > MaxNotesLength {
		return errors.New("notes must not exceed 4000 characters")
	}
	if utf8.RuneCountInString(reviewedBy) > MaxReviewedByLength {
		return errors.New("reviewedBy must not exceed 200 characters")
	}
	return nil
}
