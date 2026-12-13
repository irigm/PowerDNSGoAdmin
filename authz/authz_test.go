package authz

import (
	"testing"

	"pdns-panel/database"
)

func TestAdminHasAllZones(t *testing.T) {
	policy := New(nil, true)
	if !policy.AllZones() {
		t.Fatal("admin must have access to all zones")
	}
	for _, zone := range []string{"example.org.", "other.net.", "any."} {
		if !policy.Can(zone, Read) || !policy.Can(zone, Write) {
			t.Fatalf("admin must access %s", zone)
		}
	}
}

func TestExactZoneMatching(t *testing.T) {
	policy := New([]database.ZonePermission{
		{Zone: "example.org.", Permission: database.PermRead},
		{Zone: "write.org.", Permission: database.PermWrite},
	}, false)

	cases := []struct {
		zone   string
		perm   Permission
		want   bool
		reason string
	}{
		{"example.org.", Read, true, "read granted"},
		{"example.org.", Write, false, "read does not imply write"},
		{"write.org.", Read, true, "write implies read"},
		{"write.org.", Write, true, "write granted"},
		{"other.org.", Read, false, "not granted"},
		{"sub.example.org.", Read, false, "subdomains are not inherited"},
		{"EXAMPLE.ORG", Read, true, "case and trailing dot are normalised"},
		{"example.org", Read, true, "missing trailing dot is normalised"},
	}
	for _, c := range cases {
		if got := policy.Can(c.zone, c.perm); got != c.want {
			t.Fatalf("%s %s: got %v (%s)", c.zone, c.perm, got, c.reason)
		}
	}
}

func TestStarPermissionGrantsAllZones(t *testing.T) {
	policy := New([]database.ZonePermission{{Zone: database.ZoneAll, Permission: database.PermWrite}}, false)
	if !policy.AllZones() {
		t.Fatal("'*' must grant all zones")
	}
	if !policy.Can("anything.example.", Write) {
		t.Fatal("'*' must grant write")
	}
}

func TestWriteWinsOverReadForSameZone(t *testing.T) {
	policy := New([]database.ZonePermission{
		{Zone: "example.org.", Permission: database.PermRead},
		{Zone: "example.org.", Permission: database.PermWrite},
	}, false)
	if !policy.Can("example.org.", Write) {
		t.Fatal("write must win over read when both are granted")
	}
}

func TestFilterKeepsAllowedZonesOnly(t *testing.T) {
	policy := New([]database.ZonePermission{{Zone: "a.org.", Permission: database.PermRead}}, false)
	got := policy.Filter([]string{"a.org.", "b.org.", "c.net."})
	if len(got) != 1 || got[0] != "a.org." {
		t.Fatalf("unexpected filter result: %v", got)
	}

	admin := New(nil, true)
	if got := admin.Filter([]string{"a.org.", "b.org."}); len(got) != 2 {
		t.Fatalf("admin must keep all zones: %v", got)
	}
}

func TestEmptyPolicyDeniesEverything(t *testing.T) {
	policy := New(nil, false)
	if policy.AllZones() {
		t.Fatal("empty policy must not grant all zones")
	}
	if policy.Can("example.org.", Read) || policy.Can("example.org.", Write) {
		t.Fatal("empty policy must deny access")
	}
	if got := policy.Filter([]string{"example.org."}); len(got) != 0 {
		t.Fatalf("empty policy must filter out everything: %v", got)
	}
}

func TestNormalizeZonePermission(t *testing.T) {
	ok := []struct {
		zone, perm, wantZone, wantPerm string
	}{
		{"Example.ORG", "READ", "example.org.", database.PermRead},
		{"example.org.", "write", "example.org.", database.PermWrite},
		{"*", "write", database.ZoneAll, database.PermWrite},
		{"sub.example.org", "read", "sub.example.org.", database.PermRead},
	}
	for _, c := range ok {
		got, valid := database.NormalizeZonePermission(c.zone, c.perm)
		if !valid {
			t.Fatalf("%s/%s must be valid", c.zone, c.perm)
		}
		if got.Zone != c.wantZone || got.Permission != c.wantPerm {
			t.Fatalf("%s/%s: got %+v", c.zone, c.perm, got)
		}
	}

	bad := []struct{ zone, perm string }{
		{"", "read"},
		{"example.org.", "admin"},
		{"example.org.", ""},
	}
	for _, c := range bad {
		if _, valid := database.NormalizeZonePermission(c.zone, c.perm); valid {
			t.Fatalf("%s/%s must be rejected", c.zone, c.perm)
		}
	}
}
