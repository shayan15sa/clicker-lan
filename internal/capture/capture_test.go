package capture

import "testing"

func TestMatchesDeviceFilter(t *testing.T) {
	dev := DeviceInfo{
		ID:        "/dev/input/event12",
		Name:      "USB Receiver",
		VendorID:  0x046d,
		ProductID: 0xc52e,
		Type:      "keyboard+mouse",
	}

	tests := []struct {
		filter string
		want   bool
	}{
		{"", true},
		{"usb receiver", true},
		{"Receiver", true},
		{"046d:c52e", true},
		{"046D:C52E", true},
		{"event12", true},
		{"Logitech", false},
		{"1234:5678", false},
	}

	for _, tc := range tests {
		if got := MatchesDeviceFilter(dev, tc.filter); got != tc.want {
			t.Fatalf("MatchesDeviceFilter(%q) = %v, want %v", tc.filter, got, tc.want)
		}
	}
}
