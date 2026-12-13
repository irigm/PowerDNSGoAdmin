package dnsutil

import (
	"net"
	"testing"
)

func TestReverseName(t *testing.T) {
	cases := []struct {
		ip   string
		want string
	}{
		{"192.168.200.5", "5.200.168.192.in-addr.arpa."},
		{"10.0.0.1", "1.0.0.10.in-addr.arpa."},
		{"2001:db8::1", "1.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.8.b.d.0.1.0.0.2.ip6.arpa."},
		{"::1", "1.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.0.ip6.arpa."},
	}
	for _, c := range cases {
		got, err := ReverseName(net.ParseIP(c.ip))
		if err != nil {
			t.Fatalf("%s: %v", c.ip, err)
		}
		if got != c.want {
			t.Fatalf("%s:\n got %q\nwant %q", c.ip, got, c.want)
		}
	}

	if _, err := ReverseName(nil); err == nil {
		t.Fatal("nil IP must be rejected")
	}
}

func TestParseReverseNameRoundTrip(t *testing.T) {
	for _, ipStr := range []string{"192.168.200.5", "10.0.0.1", "2001:db8::1", "2001:db8:1234::abcd"} {
		ip := net.ParseIP(ipStr)
		ptr, err := ReverseName(ip)
		if err != nil {
			t.Fatalf("%s: %v", ipStr, err)
		}
		back, err := ParseReverseName(ptr)
		if err != nil {
			t.Fatalf("%s (%s): %v", ipStr, ptr, err)
		}
		if !back.Equal(ip) {
			t.Fatalf("%s round-trip gave %s", ipStr, back)
		}
	}

	for _, bad := range []string{"example.org.", "1.2.3.in-addr.arpa.", "z.z.ip6.arpa."} {
		if _, err := ParseReverseName(bad); err == nil {
			t.Fatalf("%q must be rejected", bad)
		}
	}
}

func TestReverseZoneFromPrefix(t *testing.T) {
	ok := []struct{ cidr, want string }{
		{"192.168.200.0/24", "200.168.192.in-addr.arpa."},
		{"10.0.0.0/16", "0.10.in-addr.arpa."},
		{"10.0.0.0/8", "10.in-addr.arpa."},
		{"192.168.200.5/32", "5.200.168.192.in-addr.arpa."},
		{"2001:db8::/32", "8.b.d.0.1.0.0.2.ip6.arpa."},
		{"2001:db8::/64", "0.0.0.0.0.0.0.0.8.b.d.0.1.0.0.2.ip6.arpa."},
	}
	for _, c := range ok {
		got, err := ReverseZoneFromPrefix(c.cidr)
		if err != nil {
			t.Fatalf("%s: %v", c.cidr, err)
		}
		if got != c.want {
			t.Fatalf("%s: got %q want %q", c.cidr, got, c.want)
		}
	}

	bad := []string{"192.168.200.0/25", "192.168.200.0/23", "2001:db8::/30", "0.0.0.0/0", "not-a-cidr"}
	for _, c := range bad {
		if _, err := ReverseZoneFromPrefix(c); err == nil {
			t.Fatalf("%s must be rejected", c)
		}
	}
}

func TestSuggestedPrefix(t *testing.T) {
	if got := SuggestedPrefix(net.ParseIP("192.168.200.5")); got != "192.168.200.0/24" {
		t.Fatalf("v4: got %q", got)
	}
	if got := SuggestedPrefix(net.ParseIP("2001:db8:1::5")); got != "2001:db8:1::/64" {
		t.Fatalf("v6: got %q", got)
	}
}

func TestReverseZoneContainsReverseName(t *testing.T) {
	zone, err := ReverseZoneFromPrefix("192.168.200.0/24")
	if err != nil {
		t.Fatal(err)
	}
	ptr, err := ReverseName(net.ParseIP("192.168.200.77"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ptr) <= len(zone) || ptr[len(ptr)-len(zone):] != zone {
		t.Fatalf("%s must be inside %s", ptr, zone)
	}
}
