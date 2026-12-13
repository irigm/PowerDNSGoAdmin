package dnsvalidate

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeZoneName(t *testing.T) {
	got, err := NormalizeZoneName("Example.ORG")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Example.ORG." {
		t.Fatalf("want trailing dot preserved, got %q", got)
	}

	if _, err := NormalizeZoneName("bad domain.example."); err == nil {
		t.Fatal("space in name must be rejected")
	}
	if _, err := NormalizeZoneName(""); err == nil {
		t.Fatal("empty name must be rejected")
	}
	if _, err := NormalizeZoneName(strings.Repeat("a", 64) + ".example."); err == nil {
		t.Fatal("label longer than 63 must be rejected")
	}
	if _, err := NormalizeZoneName("-bad.example."); err == nil {
		t.Fatal("leading hyphen must be rejected")
	}
}

func TestNormalizeRecordName(t *testing.T) {
	cases := []struct {
		in, zone, want string
		wantErr        bool
	}{
		{in: "www", zone: "example.org", want: "www.example.org."},
		{in: "www.example.org.", zone: "example.org.", want: "www.example.org."},
		{in: "", zone: "example.org.", want: "example.org."},
		{in: "@", zone: "example.org", want: "example.org."},
		{in: "_dmarc", zone: "example.org", want: "_dmarc.example.org."},
		{in: "www.other.org.", zone: "example.org", wantErr: true},
		{in: "..bad", zone: "example.org", wantErr: true},
		{in: "*.wild", zone: "example.org", want: "*.wild.example.org."},
		{in: "*", zone: "example.org", want: "*.example.org."},
	}
	for _, c := range cases {
		got, err := NormalizeRecordName(c.in, c.zone)
		if c.wantErr {
			if err == nil {
				t.Fatalf("%q should fail", c.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if got != c.want {
			t.Fatalf("%q: want %q, got %q", c.in, c.want, got)
		}
	}
}

func TestValidateContent(t *testing.T) {
	ok := []struct {
		typ, in, want string
	}{
		{"A", "192.0.2.1", "192.0.2.1"},
		{"AAAA", "2001:DB8::1", "2001:db8::1"},
		{"CNAME", "target.example.org", "target.example.org."},
		{"MX", "10 mail.example.org", "10 mail.example.org."},
		{"TXT", "hello world", `"hello world"`},
		{"TXT", `"quoted"`, `"quoted"`},
		{"SRV", "0 5 443 sip.example.org", "0 5 443 sip.example.org."},
		{"CAA", `0 issue "letsencrypt.org"`, `0 issue "letsencrypt.org"`},
		{"SOA", "ns1.example.org. hostmaster.example.org. 1 10800 3600 604800 3600",
			"ns1.example.org. hostmaster.example.org. 1 10800 3600 604800 3600"},
	}
	for _, c := range ok {
		got, err := ValidateContent(c.typ, c.in)
		if err != nil {
			t.Fatalf("%s %q: %v", c.typ, c.in, err)
		}
		if got != c.want {
			t.Fatalf("%s %q: want %q, got %q", c.typ, c.in, c.want, got)
		}
	}

	bad := []struct{ typ, in string }{
		{"A", "300.1.1.1"},
		{"A", "2001:db8::1"},
		{"AAAA", "192.0.2.1"},
		{"CNAME", "not a domain"},
		{"MX", "mail.example.org"},
		{"MX", "70000 mail.example.org"},
		{"SRV", "0 5 target.example.org"},
		{"CAA", `0 bogus "x"`},
		{"SOA", "ns1. hostmaster. 1 2 3 4"},
		{"TXT", "   "},
	}
	for _, c := range bad {
		if _, err := ValidateContent(c.typ, c.in); err == nil {
			t.Fatalf("%s %q must be rejected", c.typ, c.in)
		}
	}
}

func TestValidateRecordTTLAndFieldErrors(t *testing.T) {
	in := RecordInput{Name: "www", Type: "A", TTL: 5, Content: "192.0.2.1"}
	_, err := ValidateRecord(in, "example.org.", 3600)
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Field != "ttl" {
		t.Fatalf("want ttl validation error, got %#v", err)
	}

	in.TTL = 0
	got, err := ValidateRecord(in, "example.org.", 3600)
	if err != nil {
		t.Fatalf("default ttl: %v", err)
	}
	if got.TTL != 3600 {
		t.Fatalf("want default ttl 3600, got %d", got.TTL)
	}

	in.Content = "999.1.1.1"
	_, err = ValidateRecord(in, "example.org.", 3600)
	if !errors.As(err, &ve) || ve.Field != "content" {
		t.Fatalf("want content validation error, got %#v", err)
	}
}

func TestCheckConflicts(t *testing.T) {
	existing := []RRSetView{
		{Name: "www.example.org.", Type: "A"},
		{Name: "cname.example.org.", Type: "CNAME"},
	}

	if err := CheckConflicts("CNAME", "www.example.org.", existing); err == nil {
		t.Fatal("CNAME next to A must conflict")
	}
	if err := CheckConflicts("TXT", "cname.example.org.", existing); err == nil {
		t.Fatal("other type next to CNAME must conflict")
	}
	if err := CheckConflicts("CNAME", "cname.example.org.", existing); err != nil {
		t.Fatalf("CNAME next to CNAME: %v", err)
	}
	if err := CheckConflicts("TXT", "other.example.org.", existing); err != nil {
		t.Fatalf("unrelated name: %v", err)
	}
}

func TestValidateKind(t *testing.T) {
	for _, in := range []string{"native", "MASTER", "Slave", ""} {
		if _, err := ValidateKind(in); err != nil {
			t.Fatalf("%q should be valid: %v", in, err)
		}
	}
	if _, err := ValidateKind("bogus"); err == nil {
		t.Fatal("bogus kind must be rejected")
	}
}

func TestIsApexAndInZone(t *testing.T) {
	if !IsApex("example.org.", "example.org.") {
		t.Fatal("apex must match")
	}
	if IsApex("www.example.org.", "example.org.") {
		t.Fatal("subdomain is not apex")
	}
	if !InZone("www.example.org.", "example.org.") {
		t.Fatal("subdomain must be in zone")
	}
	if InZone("other.org.", "example.org.") {
		t.Fatal("other zone must not match")
	}
}
