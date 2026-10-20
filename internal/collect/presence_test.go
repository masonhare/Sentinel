package collect

import (
	"testing"
	"time"
)

func TestPresenceUsesSenderNotDestinationOrDHCPLease(t *testing.T) {
	c := NewPacketCollector(nil)
	p := c.packetContext(linkTypeEthernet, nil, "192.168.1.20", "192.168.1.55", "", "", time.Now())
	if p.SourceIP != "192.168.1.20" {
		t.Fatalf("wrong presence: %+v", p)
	}
	p = c.packetContext(linkTypeEthernet, nil, "8.8.8.8", "192.168.1.55", "", "", time.Now())
	if p.SourceIP != "" {
		t.Fatal("incoming traffic marked destination present")
	}
}
