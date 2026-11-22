package httpapi

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sort"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/learning"
)

// DeviceResponse represents the JSON contract for a single network device in the inventory.
type DeviceResponse struct {
	ID                     string                    `json:"id"`
	DeviceID               string                    `json:"deviceId"`
	Name                   string                    `json:"name"`
	MAC                    string                    `json:"mac,omitempty"`
	MACAddresses           []string                  `json:"macAddresses,omitempty"`
	NameSource             string                    `json:"nameSource,omitempty"`
	Vendor                 string                    `json:"vendor,omitempty"`
	OpenPorts              []int                     `json:"openPorts,omitempty"`
	IdentificationChecked  string                    `json:"identificationChecked,omitempty"`
	IPAddress              string                    `json:"ipAddress"`
	Type                   string                    `json:"type"`
	StatusReason           string                    `json:"statusReason,omitempty"`
	LastTrafficAt          string                    `json:"lastTrafficAt,omitempty"`
	LastRespondedAt        string                    `json:"lastRespondedAt,omitempty"`
	PresenceCheckedAt      string                    `json:"presenceCheckedAt,omitempty"`
	Status                 string                    `json:"status"`
	LastSeen               time.Time                 `json:"lastSeen"`
	TotalBytes             int64                     `json:"totalBytes"`
	TotalConnections       int                       `json:"totalConnections"`
	OpenChangeCount        int                       `json:"openChangeCount"`
	Fingerprint            *discovery.Fingerprint    `json:"fingerprint,omitempty"`
	InventorySource        string                    `json:"inventorySource,omitempty"`
	Identification         *discovery.Classification `json:"identification,omitempty"`
	IdentityGroup          string                    `json:"identityGroup,omitempty"`
	RelatedAddresses       []string                  `json:"relatedAddresses,omitempty"`
	SharedMACAddresses     []string                  `json:"sharedMacAddresses,omitempty"`
	CurrentLocalHost       bool                      `json:"currentLocalHost,omitempty"`
	HistoricalMACAddresses []string                  `json:"historicalMacAddresses,omitempty"`
	IdentityWarnings       []string                  `json:"identityWarnings,omitempty"`
}

// DeviceIdentityReader provides observed identity context for inventory responses.
// DevicesHandler returns an http.HandlerFunc that lists known devices with
// traffic totals and open behavioral change counts.
type DeviceIdentityReader interface {
	DeviceIdentity(string) (string, []string, string)
}

// DevicesHandler serves inventory identities and their finding summaries.
func DevicesHandler(deviceReader core.DeviceReader, changeReader ChangeReader, identities ...DeviceIdentityReader) http.HandlerFunc {
	return devicesHandler(deviceReader, changeReader, nil, identities...)
}
func devicesHandler(deviceReader core.DeviceReader, changeReader ChangeReader, scope func(string) bool, identities ...DeviceIdentityReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !readMethod(w, r) {
			return
		}

		if r.Context().Err() != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "request canceled"})
			return
		}

		if deviceReader == nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "device reader not configured"})
			return
		}

		devices, err := deviceReader.ListDevices(r.Context())
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || r.Context().Err() != nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "request canceled"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unable to retrieve devices"})
			return
		}

		openChanges := make(map[string]int)
		if len(identities) > 0 {
			if reader, ok := identities[0].(interface {
				DeviceProfiles() map[string]learning.Identity
			}); ok {
				known := map[string]bool{}
				for _, d := range devices {
					known[d.DeviceID] = true
				}
				for ip, id := range reader.DeviceProfiles() {
					if !known[ip] && !id.DiscoveredAt.IsZero() {
						devices = append(devices, core.DeviceTraffic{DeviceID: ip, LastSeen: id.DiscoveredAt})
					}
				}
				sort.Slice(devices, func(i, j int) bool { return devices[i].DeviceID < devices[j].DeviceID })
			}
		}
		if changeReader != nil {
			changes, err := core.ListChangeSummaries(r.Context(), changeReader)
			if err != nil {
				if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || r.Context().Err() != nil {
					writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "request canceled"})
					return
				}
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unable to retrieve devices"})
				return
			}
			for _, change := range changes {
				if change.Status == core.StatusDetected || change.Status == core.StatusReviewing {
					openChanges[change.DeviceID]++
				}
			}
		}

		result := make([]DeviceResponse, 0, len(devices))
		for _, d := range devices {
			if ip := net.ParseIP(d.DeviceID); ip != nil && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() {
				continue
			}
			if scope != nil && !scope(d.DeviceID) {
				continue
			}
			name, source, mac := d.DeviceID, "", ""
			vendor, deviceType := "", "Device"
			var profile learning.Identity
			var macs []string
			if len(identities) > 0 && identities[0] != nil {
				observed, addresses, origin := identities[0].DeviceIdentity(d.DeviceID)
				if observed != "" {
					name, source = observed, origin
				}
				macs = addresses
				if len(macs) == 1 {
					mac = macs[0]
					vendor = discovery.Vendor(mac)
				}
				if reader, ok := identities[0].(interface {
					DeviceProfile(string) learning.Identity
				}); ok {
					profile = reader.DeviceProfile(d.DeviceID)
					if profile.DeviceType != "" {
						deviceType = profile.DeviceType
					}
				}
			}
			checked := ""
			inventorySource := ""
			deviceStatus, statusReason := devicePresence(profile, time.Now())
			if d.TotalConnections == 0 && d.TotalBytes == 0 && !profile.DiscoveredAt.IsZero() {
				inventorySource = "active discovery"
			}
			var fingerprint *discovery.Fingerprint
			if profile.Fingerprint.Engine != "" {
				copy := profile.Fingerprint
				fingerprint = &copy
			}
			if !profile.Checked.IsZero() {
				checked = profile.Checked.UTC().Format(time.RFC3339Nano)
			}
			classificationName := name
			if profile.Name != "" {
				classificationName = profile.Name
			}
			classification := discovery.Classify(classificationName, profile.Fingerprint, profile.Ports, vendor)
			if classification.Category == "Unknown device" && profile.Checked.IsZero() && profile.Fingerprint.Engine == "" {
				classification.Reason = "Identification pending: no active identification probe has completed for this address."
			}
			var identification *discovery.Classification
			if profile.IP != "" || source != "" || len(macs) > 0 {
				identification = &classification
				deviceType = classification.Category
			}
			displayIP := d.DeviceID
			result = append(result, DeviceResponse{
				ID:                    d.DeviceID,
				DeviceID:              d.DeviceID,
				Name:                  name,
				MAC:                   mac,
				MACAddresses:          macs,
				NameSource:            source,
				Vendor:                vendor,
				OpenPorts:             profile.Ports,
				IdentificationChecked: checked,
				IPAddress:             displayIP,
				Type:                  deviceType,
				Status:                deviceStatus,
				StatusReason:          statusReason,
				LastTrafficAt:         presenceTime(profile.LastTrafficAt),
				LastRespondedAt:       presenceTime(profile.DiscoveredAt),
				PresenceCheckedAt:     presenceTime(profile.PresenceCheckedAt),
				LastSeen:              d.LastSeen.UTC(),
				TotalBytes:            d.TotalBytes,
				TotalConnections:      d.TotalConnections,
				OpenChangeCount:       openChanges[d.DeviceID],
				Fingerprint:           fingerprint,
				InventorySource:       inventorySource,
				Identification:        identification,
			})
		}

		annotateDeviceAddresses(result, discovery.LocalInterfaces())
		writeJSON(w, http.StatusOK, result)
	}
}

// RegisterDevices registers the device inventory endpoint on Server's router.
func (s *Server) RegisterDevices(deviceReader core.DeviceReader, changeReader ChangeReader, identities ...DeviceIdentityReader) {
	s.Router.HandleFunc("/api/devices", devicesHandler(deviceReader, changeReader, s.localAddress, identities...))
}
