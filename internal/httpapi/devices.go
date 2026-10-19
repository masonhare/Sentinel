package httpapi

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"time"

	"project-sentinel/internal/core"
	"project-sentinel/internal/discovery"
	"project-sentinel/internal/learning"
)

// DeviceResponse represents the JSON contract for a single network device in the inventory.
type DeviceResponse struct {
	ID                    string                    `json:"id"`
	DeviceID              string                    `json:"deviceId"`
	Name                  string                    `json:"name"`
	MAC                   string                    `json:"mac,omitempty"`
	MACAddresses          []string                  `json:"macAddresses,omitempty"`
	NameSource            string                    `json:"nameSource,omitempty"`
	Vendor                string                    `json:"vendor,omitempty"`
	OpenPorts             []int                     `json:"openPorts,omitempty"`
	IdentificationChecked string                    `json:"identificationChecked,omitempty"`
	IPAddress             string                    `json:"ipAddress"`
	Type                  string                    `json:"type"`
	Status                string                    `json:"status"`
	LastSeen              time.Time                 `json:"lastSeen"`
	TotalBytes            int64                     `json:"totalBytes"`
	TotalConnections      int                       `json:"totalConnections"`
	OpenChangeCount       int                       `json:"openChangeCount"`
	Fingerprint           *discovery.Fingerprint    `json:"fingerprint,omitempty"`
	InventorySource       string                    `json:"inventorySource,omitempty"`
	Identification        *discovery.Classification `json:"identification,omitempty"`
	IdentityGroup         string                    `json:"identityGroup,omitempty"`
	RelatedAddresses      []string                  `json:"relatedAddresses,omitempty"`
	SharedMACAddresses    []string                  `json:"sharedMacAddresses,omitempty"`
}

// DevicesHandler returns an http.HandlerFunc that lists known devices with
// traffic totals and open behavioral change counts.
type DeviceIdentityReader interface {
	DeviceIdentity(string) (string, []string, string)
}

func DevicesHandler(deviceReader core.DeviceReader, changeReader ChangeReader, identities ...DeviceIdentityReader) http.HandlerFunc {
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
			changes, err := changeReader.List(r.Context())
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
			deviceStatus := "online"
			if d.TotalConnections == 0 && d.TotalBytes == 0 && !profile.DiscoveredAt.IsZero() {
				inventorySource = "active discovery"
				if time.Since(profile.DiscoveredAt) > 15*time.Minute {
					deviceStatus = "unknown"
				}
			}
			var fingerprint *discovery.Fingerprint
			if profile.Fingerprint.Engine == "native" {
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
			var identification *discovery.Classification
			if profile.IP != "" || source != "" || len(macs) > 0 {
				identification = &classification
				deviceType = classification.Category
			}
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
				IPAddress:             d.DeviceID,
				Type:                  deviceType,
				Status:                deviceStatus,
				LastSeen:              d.LastSeen.UTC(),
				TotalBytes:            d.TotalBytes,
				TotalConnections:      d.TotalConnections,
				OpenChangeCount:       openChanges[d.DeviceID],
				Fingerprint:           fingerprint,
				InventorySource:       inventorySource,
				Identification:        identification,
			})
		}

		annotateDeviceAddresses(result)
		writeJSON(w, http.StatusOK, result)
	}
}

// RegisterDevices registers the device inventory endpoint on Server's router.
func (s *Server) RegisterDevices(deviceReader core.DeviceReader, changeReader ChangeReader, identities ...DeviceIdentityReader) {
	s.Router.HandleFunc("/api/devices", DevicesHandler(deviceReader, changeReader, identities...))
}
