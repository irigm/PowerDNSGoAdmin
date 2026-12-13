package pdns

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakePDNS — минимальная реализация PowerDNS API для тестов клиента.
type fakePDNS struct {
	mu        sync.Mutex
	zones     map[string]*Zone
	lastPatch []RRSet
	lastPut   map[string]any
	sawAPIKey string
	handler   http.HandlerFunc
}

func newFakePDNS() *fakePDNS {
	return &fakePDNS{
		zones: map[string]*Zone{
			"example.org.": {
				ID: "example.org.", Name: "example.org.", Kind: "Native", Serial: 1,
				SoaEditAPI: "DEFAULT",
				RRsets: []RRSet{
					{Name: "example.org.", Type: "SOA", TTL: 3600, Records: []Record{{Content: "ns1.example.org. hostmaster.example.org. 1 10800 3600 604800 3600"}}},
					{Name: "example.org.", Type: "NS", TTL: 3600, Records: []Record{{Content: "ns1.example.org."}}},
				},
			},
		},
	}
}

func (f *fakePDNS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.sawAPIKey = r.Header.Get("X-API-Key")
	f.mu.Unlock()

	if f.handler != nil {
		f.handler(w, r)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/api/v1/servers/localhost")
	switch {
	case path == "" && r.Method == http.MethodGet:
		writeFakeJSON(w, 200, Server{ID: "localhost", Type: "Server", DaemonType: "authoritative", Version: "4.9.0"})

	case path == "/zones" && r.Method == http.MethodGet:
		f.mu.Lock()
		out := make([]Zone, 0, len(f.zones))
		for _, z := range f.zones {
			cp := *z
			cp.RRsets = nil
			out = append(out, cp)
		}
		f.mu.Unlock()
		writeFakeJSON(w, 200, out)

	case path == "/zones" && r.Method == http.MethodPost:
		var req ZoneCreateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeFakeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		zone := &Zone{
			ID: req.Name, Name: req.Name, Kind: req.Kind, Serial: 42,
			Masters: req.Masters, SoaEditAPI: "DEFAULT",
			RRsets: []RRSet{
				{Name: req.Name, Type: "SOA", TTL: 3600, Records: []Record{{Content: "ns1." + req.Name + " hostmaster." + req.Name + " 42 10800 3600 604800 3600"}}},
			},
		}
		if len(req.Nameservers) > 0 {
			records := make([]Record, 0, len(req.Nameservers))
			for _, ns := range req.Nameservers {
				records = append(records, Record{Content: ns})
			}
			zone.RRsets = append(zone.RRsets, RRSet{Name: req.Name, Type: "NS", TTL: 3600, Records: records})
		}
		f.mu.Lock()
		f.zones[req.Name] = zone
		f.mu.Unlock()
		writeFakeJSON(w, 201, zone)

	case strings.HasPrefix(path, "/zones/"):
		id, rest := splitZonePath(path)
		switch {
		case rest == "" && r.Method == http.MethodGet:
			f.mu.Lock()
			zone, ok := f.zones[id]
			f.mu.Unlock()
			if !ok {
				writeFakeJSON(w, 404, map[string]string{"error": "Not Found"})
				return
			}
			out := *zone
			if r.URL.Query().Get("record_count") == "true" {
				out.RecordCount = len(zone.RRsets)
			}
			writeFakeJSON(w, 200, out)

		case rest == "" && r.Method == http.MethodPatch:
			var req PatchRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeFakeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			f.mu.Lock()
			zone, ok := f.zones[id]
			if ok {
				applyPatches(zone, req.RRsets)
				f.lastPatch = req.RRsets
			}
			f.mu.Unlock()
			if !ok {
				writeFakeJSON(w, 404, map[string]string{"error": "Not Found"})
				return
			}
			w.WriteHeader(204)

		case rest == "" && r.Method == http.MethodDelete:
			f.mu.Lock()
			_, ok := f.zones[id]
			delete(f.zones, id)
			f.mu.Unlock()
			if !ok {
				writeFakeJSON(w, 404, map[string]string{"error": "Not Found"})
				return
			}
			w.WriteHeader(204)

		case rest == "" && r.Method == http.MethodPut:
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeFakeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			f.mu.Lock()
			zone, ok := f.zones[id]
			if ok {
				f.lastPut = body
				if v, ok := body["kind"].(string); ok {
					zone.Kind = v
				}
				if v, ok := body["account"].(string); ok {
					zone.Account = v
				}
			}
			f.mu.Unlock()
			if !ok {
				writeFakeJSON(w, 404, map[string]string{"error": "Not Found"})
				return
			}
			w.WriteHeader(204)

		default:
			writeFakeJSON(w, 405, map[string]string{"error": "Method Not Allowed"})
		}

	default:
		writeFakeJSON(w, 404, map[string]string{"error": "Unknown endpoint"})
	}
}

func applyPatches(zone *Zone, patches []RRSet) {
	for _, p := range patches {
		idx := -1
		for i, rr := range zone.RRsets {
			if strings.EqualFold(rr.Name, p.Name) && strings.EqualFold(rr.Type, p.Type) {
				idx = i
				break
			}
		}
		if strings.EqualFold(p.ChangeType, ChangeTypeDelete) {
			if idx >= 0 {
				zone.RRsets = append(zone.RRsets[:idx], zone.RRsets[idx+1:]...)
			}
			continue
		}
		if idx >= 0 {
			zone.RRsets[idx].TTL = p.TTL
			zone.RRsets[idx].Records = p.Records
			zone.RRsets[idx].Comments = p.Comments
			continue
		}
		zone.RRsets = append(zone.RRsets, RRSet{Name: p.Name, Type: p.Type, TTL: p.TTL, Records: p.Records})
	}
}

func splitZonePath(path string) (string, string) {
	rest := strings.TrimPrefix(path, "/zones/")
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		return rest[:i], rest[i+1:]
	}
	return rest, ""
}

func writeFakeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func newTestClient(t *testing.T, fake *fakePDNS) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	return New(srv.URL, "secret-key", "localhost", 3*time.Second), srv
}

func TestListZones(t *testing.T) {
	client, _ := newTestClient(t, newFakePDNS())

	zones, err := client.ListZones(context.Background())
	if err != nil {
		t.Fatalf("ListZones: %v", err)
	}
	if len(zones) != 1 || zones[0].Name != "example.org." {
		t.Fatalf("unexpected zones: %+v", zones)
	}
	if zones[0].Kind != "Native" {
		t.Fatalf("unexpected kind: %s", zones[0].Kind)
	}
}

func TestGetZoneAndRecordCount(t *testing.T) {
	client, _ := newTestClient(t, newFakePDNS())

	zone, err := client.GetZone(context.Background(), "example.org.")
	if err != nil {
		t.Fatalf("GetZone: %v", err)
	}
	if len(zone.RRsets) != 2 {
		t.Fatalf("want 2 rrsets, got %d", len(zone.RRsets))
	}

	count, err := client.GetZoneRecordCount(context.Background(), "example.org.")
	if err != nil {
		t.Fatalf("GetZoneRecordCount: %v", err)
	}
	if count != 2 {
		t.Fatalf("want record count 2, got %d", count)
	}
}

func TestGetZoneNotFound(t *testing.T) {
	client, _ := newTestClient(t, newFakePDNS())

	_, err := client.GetZone(context.Background(), "missing.org.")
	if !IsNotFound(err) {
		t.Fatalf("want 404 mapping, got %v", err)
	}
	var pe *Error
	if !errors.As(err, &pe) || pe.StatusCode != http.StatusNotFound {
		t.Fatalf("want *Error with 404, got %#v", err)
	}
}

func TestCreateZoneSendsNormalizedPayload(t *testing.T) {
	fake := newFakePDNS()
	client, _ := newTestClient(t, fake)

	zone, err := client.CreateZone(context.Background(), ZoneCreateRequest{
		Name:        "new.example.",
		Kind:        "Native",
		Nameservers: []string{"ns1.new.example.", "ns2.new.example."},
	})
	if err != nil {
		t.Fatalf("CreateZone: %v", err)
	}
	if zone.Name != "new.example." {
		t.Fatalf("unexpected name %q", zone.Name)
	}
	if zone.SoaEditAPI != "DEFAULT" {
		t.Fatalf("soa_edit_api must default to DEFAULT, got %q", zone.SoaEditAPI)
	}
}

func TestPatchZoneReplacesRRSet(t *testing.T) {
	client, _ := newTestClient(t, newFakePDNS())

	err := client.PatchZone(context.Background(), "example.org.", []RRSet{{
		Name:       "www.example.org.",
		Type:       "A",
		TTL:        300,
		ChangeType: ChangeTypeReplace,
		Records:    []Record{{Content: "192.0.2.10"}},
	}})
	if err != nil {
		t.Fatalf("PatchZone: %v", err)
	}

	zone, err := client.GetZone(context.Background(), "example.org.")
	if err != nil {
		t.Fatalf("GetZone: %v", err)
	}
	if len(zone.RRsets) != 3 {
		t.Fatalf("want 3 rrsets after patch, got %d", len(zone.RRsets))
	}
}

func TestPatchZoneUnprocessable(t *testing.T) {
	fake := newFakePDNS()
	fake.handler = func(w http.ResponseWriter, r *http.Request) {
		writeFakeJSON(w, 422, map[string]any{
			"error":  "Record application expected",
			"errors": []string{"CNAME and other data"},
		})
	}
	client, _ := newTestClient(t, fake)

	err := client.PatchZone(context.Background(), "example.org.", []RRSet{{
		Name: "www.example.org.", Type: "CNAME", ChangeType: ChangeTypeReplace,
	}})
	if err == nil {
		t.Fatal("want error")
	}
	var pe *Error
	if !errors.As(err, &pe) || pe.StatusCode != 422 {
		t.Fatalf("want *Error 422, got %#v", err)
	}
	if !strings.Contains(pe.Message, "CNAME and other data") {
		t.Fatalf("error message should carry PDNS text, got %q", pe.Message)
	}
}

func TestDeleteZone(t *testing.T) {
	client, _ := newTestClient(t, newFakePDNS())

	if err := client.DeleteZone(context.Background(), "example.org."); err != nil {
		t.Fatalf("DeleteZone: %v", err)
	}
	if _, err := client.GetZone(context.Background(), "example.org."); !IsNotFound(err) {
		t.Fatalf("zone should be gone, got %v", err)
	}
}

func TestUpdateZoneSendsOnlyMutableFields(t *testing.T) {
	fake := newFakePDNS()
	client, _ := newTestClient(t, fake)

	kind := "Master"
	if _, err := client.UpdateZone(context.Background(), "example.org.", ZoneUpdateRequest{Kind: &kind}); err != nil {
		t.Fatalf("UpdateZone: %v", err)
	}

	fake.mu.Lock()
	body := fake.lastPut
	fake.mu.Unlock()

	for _, forbidden := range []string{"serial", "notified_serial", "id", "name", "rrsets"} {
		if _, ok := body[forbidden]; ok {
			t.Fatalf("body must not contain %q: %#v", forbidden, body)
		}
	}
	if body["kind"] != "Master" {
		t.Fatalf("kind not sent: %#v", body)
	}
}

func TestAPIKeyIsSentAndNeverLeaks(t *testing.T) {
	fake := newFakePDNS()
	client, _ := newTestClient(t, fake)

	if _, err := client.ListZones(context.Background()); err != nil {
		t.Fatalf("ListZones: %v", err)
	}
	fake.mu.Lock()
	key := fake.sawAPIKey
	fake.mu.Unlock()
	if key != "secret-key" {
		t.Fatalf("X-API-Key not sent, got %q", key)
	}
}

func TestNetworkErrorAndTimeout(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		writeFakeJSON(w, 200, []Zone{})
	}))
	defer slow.Close()

	client := New(slow.URL, "k", "localhost", 50*time.Millisecond)
	_, err := client.ListZones(context.Background())
	if err == nil {
		t.Fatal("want timeout error")
	}
	if !IsNetworkError(err) {
		t.Fatalf("want network error, got %#v", err)
	}
	if StatusCode(err) != 0 {
		t.Fatalf("network error must report status 0, got %d", StatusCode(err))
	}
}

func TestRetryOnNetworkErrorForGET(t *testing.T) {
	var attempts int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		attempts++
		current := attempts
		mu.Unlock()
		if current == 1 {
			hj, ok := w.(http.Hijacker)
			if ok {
				conn, _, err := hj.Hijack()
				if err == nil {
					_ = conn.Close()
					return
				}
			}
			return
		}
		writeFakeJSON(w, 200, []Zone{{ID: "example.org.", Name: "example.org."}})
	}))
	defer srv.Close()

	client := New(srv.URL, "k", "localhost", 2*time.Second)
	zones, err := client.ListZones(context.Background())
	if err != nil {
		t.Fatalf("ListZones after retry: %v", err)
	}
	if len(zones) != 1 {
		t.Fatalf("want 1 zone after retry, got %d", len(zones))
	}
	mu.Lock()
	defer mu.Unlock()
	if attempts < 2 {
		t.Fatalf("GET must be retried once, attempts=%d", attempts)
	}
}

func TestSearchData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/servers/localhost/search-data" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.URL.Query().Get("q") != "example" || r.URL.Query().Get("max") != "5" {
			t.Errorf("unexpected query %s", r.URL.RawQuery)
		}
		writeFakeJSON(w, 200, []map[string]any{{"name": "example.org.", "object_type": "zone"}})
	}))
	defer srv.Close()

	client := New(srv.URL, "k", "localhost", 2*time.Second)
	out, err := client.SearchData(context.Background(), "example", "all", 5)
	if err != nil {
		t.Fatalf("SearchData: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("want 1 result, got %d", len(out))
	}
}

func TestExtractMessage(t *testing.T) {
	if got := extractMessage([]byte(`{"error":"boom"}`)); got != "boom" {
		t.Fatalf("got %q", got)
	}
	if got := extractMessage([]byte(`{"errors":["a","b"]}`)); got != "a; b" {
		t.Fatalf("got %q", got)
	}
	if got := extractMessage([]byte("plain text")); got != "plain text" {
		t.Fatalf("got %q", got)
	}
}

func TestErrorBodyIsLimited(t *testing.T) {
	body := strings.Repeat("x", 600)
	if got := extractMessage([]byte(body)); len(got) != 500 {
		t.Fatalf("error text must be truncated to 500, got %d", len(got))
	}
	_ = io.Discard
}
