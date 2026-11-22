package netutil

import "testing"

func TestMACFormatsAndDeviceValidation(t *testing.T) {
	for raw, want := range map[string]string{"02-AA-BB-CC-DD-EE": "02:aa:bb:cc:dd:ee", " 02:aa:bb:cc:dd:ee ": "02:aa:bb:cc:dd:ee", "0000.0000.0000": "", "00-00-00-00-00-00": "", "ff:ff:ff:ff:ff:ff": "", "01:00:5e:00:00:01": "", "not-a-mac": ""} {
		if got := UnicastMAC(raw); got != want {
			t.Fatalf("MAC(%q)=%q, want %q", raw, got, want)
		}
	}
	if MAC([]byte{1, 0, 94, 0, 0, 1}) != "01:00:5e:00:00:01" {
		t.Fatal("multicast frame formatting changed")
	}
	if MAC([]byte{1}) != "" {
		t.Fatal("invalid hardware length accepted")
	}
}
