package handlers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jmoiron/sqlx"

	"pdns-panel/auth"
	"pdns-panel/config"
	"pdns-panel/database"
	"pdns-panel/handlers"
	"pdns-panel/pdns"
)

// ---------------------------------------------------------------------------
// Mock PowerDNS
// ---------------------------------------------------------------------------

type fakePDNS struct {
	mu      sync.Mutex
	zones   map[string]*pdns.Zone
	patches []pdns.RRSet
	puts    []map[string]any

	// version управляет полями, зависящими от версии PowerDNS.
	version string
	// disabled эмулирует отсутствие эндпоинта (404) в старых версиях.
	disabled map[string]bool

	tsig          map[string]pdns.TSIGKey
	autoprimaries []pdns.Autoprimary
	cryptokeys    map[string][]pdns.CryptoKey
	metadata      map[string][]pdns.ZoneMetadata
	nextKeyID     int
	cacheFlushes  []string
	// serverDNSSECOff эмулирует сервер с dnssec=no.
	serverDNSSECOff bool

	lastErr error
}

func newFakePDNS() *fakePDNS {
	f := &fakePDNS{
		zones:      map[string]*pdns.Zone{},
		version:    "4.9.0",
		disabled:   map[string]bool{},
		tsig:       map[string]pdns.TSIGKey{},
		cryptokeys: map[string][]pdns.CryptoKey{},
		metadata:   map[string][]pdns.ZoneMetadata{},
	}
	f.zones["example.org."] = &pdns.Zone{
		ID: "example.org.", Name: "example.org.", Kind: "Native", Serial: 2024010101,
		SoaEditAPI: "DEFAULT",
		RRsets: []pdns.RRSet{
			{Name: "example.org.", Type: "SOA", TTL: 3600, Records: []pdns.Record{{Content: "ns1.example.org. hostmaster.example.org. 2024010101 10800 3600 604800 3600"}}},
			{Name: "example.org.", Type: "NS", TTL: 3600, Records: []pdns.Record{{Content: "ns1.example.org."}}},
		},
	}
	f.tsig["tsig-main"] = pdns.TSIGKey{ID: "tsig-main", Name: "tsig-main", Algorithm: "hmac-sha256"}
	f.autoprimaries = []pdns.Autoprimary{{IP: "192.0.2.10", Nameserver: "ns1.example.org.", Account: "default"}}
	return f
}

func (f *fakePDNS) setVersion(v string) {
	f.mu.Lock()
	f.version = v
	f.mu.Unlock()
}

func (f *fakePDNS) serverVersion() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.version == "" {
		return "4.9.0"
	}
	return f.version
}

func (f *fakePDNS) supportsPublished() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.supportsPublishedLocked()
}

// supportsPublishedLocked требует уже захваченного мьютекса.
func (f *fakePDNS) supportsPublishedLocked() bool {
	v := f.version
	if v == "" {
		v = "4.9.0"
	}
	parts := strings.SplitN(v, ".", 2)
	if len(parts) < 2 {
		return false
	}
	major, _ := strconv.Atoi(parts[0])
	minor, _ := strconv.Atoi(strings.TrimSuffix(parts[1], ".0"))
	return major > 4 || (major == 4 && minor >= 9)
}

func (f *fakePDNS) snapshotCacheFlushes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.cacheFlushes))
	copy(out, f.cacheFlushes)
	return out
}

func (f *fakePDNS) snapshotCryptokeys(zoneID string) []pdns.CryptoKey {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]pdns.CryptoKey, len(f.cryptokeys[zoneID]))
	copy(out, f.cryptokeys[zoneID])
	return out
}

func (f *fakePDNS) snapshotPatches() []pdns.RRSet {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]pdns.RRSet, len(f.patches))
	copy(out, f.patches)
	return out
}

func (f *fakePDNS) snapshotPuts() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]map[string]any, len(f.puts))
	copy(out, f.puts)
	return out
}

func (f *fakePDNS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	const prefix = "/api/v1/servers/localhost"
	if r.URL.Path == prefix {
		writeJSON(w, 200, pdns.Server{ID: "localhost", Type: "Server", DaemonType: "authoritative", Version: f.serverVersion()})
		return
	}
	if !strings.HasPrefix(r.URL.Path, prefix+"/zones") {
		if f.serveOther(w, r, strings.TrimPrefix(r.URL.Path, prefix)) {
			return
		}
		writeJSON(w, 404, map[string]string{"error": "Unknown endpoint"})
		return
	}
	rest := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, prefix+"/zones"), "/")

	// Подресурсы зоны: cryptokeys, metadata, notify, rectify, export и т.п.
	if idx := strings.IndexByte(rest, '/'); idx > 0 {
		f.serveZoneSub(w, r, rest[:idx], rest[idx+1:])
		return
	}

	switch {
	case rest == "" && r.Method == http.MethodGet:
		f.mu.Lock()
		names := make([]string, 0, len(f.zones))
		for name := range f.zones {
			names = append(names, name)
		}
		sort.Strings(names)
		out := make([]pdns.Zone, 0, len(names))
		for _, name := range names {
			zone := *f.zones[name]
			zone.RRsets = nil
			out = append(out, zone)
		}
		f.mu.Unlock()
		writeJSON(w, 200, out)

	case rest == "" && r.Method == http.MethodPost:
		var req pdns.ZoneCreateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if strings.TrimSpace(req.Zone) != "" {
			// Импорт зоны из AXFR-текста.
			zone := parseZoneText(req.Name, req.Kind, req.Zone)
			f.mu.Lock()
			f.zones[req.Name] = zone
			f.mu.Unlock()
			writeJSON(w, 201, zone)
			return
		}
		if req.Kind == "Slave" && len(req.Masters) == 0 {
			writeJSON(w, 422, map[string]string{"error": "masters required"})
			return
		}
		zone := &pdns.Zone{
			ID: req.Name, Name: req.Name, Kind: req.Kind, Serial: 7,
			Masters: req.Masters, SoaEditAPI: "DEFAULT",
			RRsets: []pdns.RRSet{
				{Name: req.Name, Type: "SOA", TTL: 3600, Records: []pdns.Record{{Content: "ns1." + req.Name + " hostmaster." + req.Name + " 7 10800 3600 604800 3600"}}},
			},
		}
		if len(req.Nameservers) > 0 {
			records := make([]pdns.Record, 0, len(req.Nameservers))
			for _, ns := range req.Nameservers {
				records = append(records, pdns.Record{Content: ns})
			}
			zone.RRsets = append(zone.RRsets, pdns.RRSet{Name: req.Name, Type: "NS", TTL: 3600, Records: records})
		}
		f.mu.Lock()
		f.zones[req.Name] = zone
		f.mu.Unlock()
		writeJSON(w, 201, zone)

	case rest != "" && r.Method == http.MethodGet:
		f.mu.Lock()
		zone, ok := f.zones[rest]
		f.mu.Unlock()
		if !ok {
			writeJSON(w, 404, map[string]string{"error": "Not Found"})
			return
		}
		out := *zone
		if r.URL.Query().Get("record_count") == "true" {
			out.RecordCount = len(zone.RRsets)
		}
		writeJSON(w, 200, out)

	case rest != "" && r.Method == http.MethodPatch:
		var req pdns.PatchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		f.mu.Lock()
		zone, ok := f.zones[rest]
		if ok {
			f.patches = req.RRsets
			applyPatches(zone, req.RRsets)
		}
		f.mu.Unlock()
		if !ok {
			writeJSON(w, 404, map[string]string{"error": "Not Found"})
			return
		}
		w.WriteHeader(204)

	case rest != "" && r.Method == http.MethodPut:
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		f.mu.Lock()
		zone, ok := f.zones[rest]
		if ok {
			f.puts = append(f.puts, body)
			if v, ok := body["kind"].(string); ok {
				zone.Kind = v
			}
			if v, ok := body["account"].(string); ok {
				zone.Account = v
			}
		}
		f.mu.Unlock()
		if !ok {
			writeJSON(w, 404, map[string]string{"error": "Not Found"})
			return
		}
		w.WriteHeader(204)

	case rest != "" && r.Method == http.MethodDelete:
		f.mu.Lock()
		_, ok := f.zones[rest]
		delete(f.zones, rest)
		f.mu.Unlock()
		if !ok {
			writeJSON(w, 404, map[string]string{"error": "Not Found"})
			return
		}
		w.WriteHeader(204)

	default:
		writeJSON(w, 405, map[string]string{"error": "Method Not Allowed"})
	}
}

// serveOther обслуживает эндпоинты вне /zones; false — путь неизвестен.
func (f *fakePDNS) serveOther(w http.ResponseWriter, r *http.Request, path string) bool {
	segments := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(segments) == 0 || segments[0] == "" {
		return false
	}
	if f.isDisabled(segments[0]) {
		writeJSON(w, 404, map[string]string{"error": "Not Found"})
		return true
	}
	switch segments[0] {
	case "tsigkeys":
		f.serveTSIG(w, r, segments[1:])
	case "autoprimaries":
		f.serveAutoprimaries(w, r, segments[1:])
	case "statistics":
		f.serveStatistics(w, r)
	case "config":
		f.serveConfig(w, r)
	case "cache":
		f.serveCache(w, r, segments[1:])
	case "search-data":
		f.serveSearch(w, r)
	default:
		return false
	}
	return true
}

// serveZoneSub обслуживает подресурсы зоны.
func (f *fakePDNS) serveZoneSub(w http.ResponseWriter, r *http.Request, zoneID, sub string) {
	segments := strings.Split(strings.TrimPrefix(sub, "/"), "/")
	name := segments[0]

	f.mu.Lock()
	_, exists := f.zones[zoneID]
	f.mu.Unlock()

	switch name {
	case "cryptokeys":
		f.serveCryptoKeys(w, r, zoneID, segments[1:])
	case "metadata":
		f.serveMetadata(w, r, zoneID, segments[1:])
	case "notify", "axfr-retrieve", "rectify":
		if r.Method != http.MethodPut {
			writeJSON(w, 405, map[string]string{"error": "Method Not Allowed"})
			return
		}
		if !exists {
			writeJSON(w, 404, map[string]string{"error": "Not Found"})
			return
		}
		w.WriteHeader(204)
	case "export":
		if r.Method != http.MethodGet {
			writeJSON(w, 405, map[string]string{"error": "Method Not Allowed"})
			return
		}
		f.serveExport(w, r, zoneID)
	default:
		writeJSON(w, 404, map[string]string{"error": "Unknown endpoint"})
	}
}

func (f *fakePDNS) serveExport(w http.ResponseWriter, r *http.Request, zoneID string) {
	f.mu.Lock()
	zone, ok := f.zones[zoneID]
	f.mu.Unlock()
	if !ok {
		writeJSON(w, 404, map[string]string{"error": "Not Found"})
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "$ORIGIN %s\n", zone.Name)
	for _, rr := range zone.RRsets {
		for _, rec := range rr.Records {
			fmt.Fprintf(&b, "%s %d IN %s %s\n", rr.Name, rr.TTL, rr.Type, rec.Content)
		}
	}
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(200)
	_, _ = w.Write([]byte(b.String()))
}

func (f *fakePDNS) serveCryptoKeys(w http.ResponseWriter, r *http.Request, zoneID string, rest []string) {
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			f.mu.Lock()
			keys := append([]pdns.CryptoKey{}, f.cryptokeys[zoneID]...)
			f.mu.Unlock()
			if keys == nil {
				keys = []pdns.CryptoKey{}
			}
			if !f.supportsPublished() {
				for i := range keys {
					keys[i].Published = nil
				}
			}
			writeJSON(w, 200, keys)
		case http.MethodPost:
			var req pdns.CryptoKeyRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			active := true
			if req.Active != nil {
				active = *req.Active
			}
			f.mu.Lock()
			f.nextKeyID++
			key := pdns.CryptoKey{
				ID: f.nextKeyID, KeyType: req.KeyType, Active: active,
				Algorithm: strings.ToLower(req.Algorithm), Bits: req.Bits,
				DNSKEY: fmt.Sprintf("257 3 13 key%d", f.nextKeyID),
				DS:     []string{fmt.Sprintf("%d 13 2 abcdef%d", 10000+f.nextKeyID, f.nextKeyID)},
			}
			if f.supportsPublishedLocked() {
				published := true
				key.Published = &published
			}
			f.cryptokeys[zoneID] = append(f.cryptokeys[zoneID], key)
			f.mu.Unlock()
			writeJSON(w, 201, key)
		default:
			writeJSON(w, 405, map[string]string{"error": "Method Not Allowed"})
		}
		return
	}

	keyID, err := strconv.Atoi(rest[0])
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "Not Found"})
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	idx := -1
	for i, k := range f.cryptokeys[zoneID] {
		if k.ID == keyID {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeJSON(w, 404, map[string]string{"error": "Not Found"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, f.cryptokeys[zoneID][idx])
	case http.MethodPut:
		var req pdns.CryptoKeyRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if req.Active != nil {
			f.cryptokeys[zoneID][idx].Active = *req.Active
		}
		if req.Published != nil {
			f.cryptokeys[zoneID][idx].Published = req.Published
		}
		writeJSON(w, 204, nil)
	case http.MethodDelete:
		f.cryptokeys[zoneID] = append(f.cryptokeys[zoneID][:idx], f.cryptokeys[zoneID][idx+1:]...)
		writeJSON(w, 204, nil)
	default:
		writeJSON(w, 405, map[string]string{"error": "Method Not Allowed"})
	}
}

func (f *fakePDNS) serveMetadata(w http.ResponseWriter, r *http.Request, zoneID string, rest []string) {
	f.mu.Lock()
	items := append([]pdns.ZoneMetadata{}, f.metadata[zoneID]...)
	f.mu.Unlock()

	if len(rest) == 0 {
		if r.Method != http.MethodGet {
			writeJSON(w, 405, map[string]string{"error": "Method Not Allowed"})
			return
		}
		if items == nil {
			items = []pdns.ZoneMetadata{}
		}
		writeJSON(w, 200, items)
		return
	}

	kind := strings.ToUpper(rest[0])
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.Method {
	case http.MethodPut:
		var body pdns.ZoneMetadata
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		replaced := false
		for i := range f.metadata[zoneID] {
			if strings.EqualFold(f.metadata[zoneID][i].Kind, kind) {
				f.metadata[zoneID][i].Value = body.Value
				replaced = true
			}
		}
		if !replaced {
			f.metadata[zoneID] = append(f.metadata[zoneID], pdns.ZoneMetadata{Kind: kind, Value: body.Value})
		}
		writeJSON(w, 204, nil)
	case http.MethodDelete:
		out := f.metadata[zoneID][:0]
		for _, item := range f.metadata[zoneID] {
			if !strings.EqualFold(item.Kind, kind) {
				out = append(out, item)
			}
		}
		f.metadata[zoneID] = out
		writeJSON(w, 204, nil)
	case http.MethodGet:
		for _, item := range items {
			if strings.EqualFold(item.Kind, kind) {
				writeJSON(w, 200, item)
				return
			}
		}
		writeJSON(w, 404, map[string]string{"error": "Not Found"})
	default:
		writeJSON(w, 405, map[string]string{"error": "Method Not Allowed"})
	}
}

func (f *fakePDNS) serveTSIG(w http.ResponseWriter, r *http.Request, rest []string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			out := make([]pdns.TSIGKey, 0, len(f.tsig))
			for _, key := range f.tsig {
				key.Key = ""
				out = append(out, key)
			}
			sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
			writeJSON(w, 200, out)
		case http.MethodPost:
			var req pdns.TSIGKey
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			if _, exists := f.tsig[req.Name]; exists {
				writeJSON(w, 409, map[string]string{"error": "Duplicate key"})
				return
			}
			if strings.TrimSpace(req.Key) == "" {
				req.Key = "R2VuZXJhdGVkS2V5VmFsdWU="
			}
			req.ID = req.Name
			req.Type = "TSIGKey"
			f.tsig[req.ID] = req
			writeJSON(w, 201, req)
		default:
			writeJSON(w, 405, map[string]string{"error": "Method Not Allowed"})
		}
		return
	}

	id := rest[0]
	key, ok := f.tsig[id]
	if !ok {
		writeJSON(w, 404, map[string]string{"error": "Not Found"})
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req pdns.TSIGKey
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		if req.Name != "" {
			delete(f.tsig, id)
			key.Name = req.Name
			key.ID = req.Name
		}
		if req.Algorithm != "" {
			key.Algorithm = req.Algorithm
		}
		if req.Key != "" {
			key.Key = req.Key
		}
		f.tsig[key.ID] = key
		writeJSON(w, 200, key)
	case http.MethodDelete:
		delete(f.tsig, id)
		writeJSON(w, 204, nil)
	default:
		writeJSON(w, 405, map[string]string{"error": "Method Not Allowed"})
	}
}

func (f *fakePDNS) serveAutoprimaries(w http.ResponseWriter, r *http.Request, rest []string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, 200, f.autoprimaries)
		case http.MethodPost:
			var req pdns.Autoprimary
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSON(w, 400, map[string]string{"error": err.Error()})
				return
			}
			for _, item := range f.autoprimaries {
				if item.IP == req.IP && strings.EqualFold(item.Nameserver, req.Nameserver) {
					writeJSON(w, 409, map[string]string{"error": "Duplicate autoprimary"})
					return
				}
			}
			f.autoprimaries = append(f.autoprimaries, req)
			writeJSON(w, 201, req)
		default:
			writeJSON(w, 405, map[string]string{"error": "Method Not Allowed"})
		}
		return
	}

	if r.Method != http.MethodDelete {
		writeJSON(w, 405, map[string]string{"error": "Method Not Allowed"})
		return
	}
	out := f.autoprimaries[:0]
	for _, item := range f.autoprimaries {
		if item.IP == rest[0] && strings.EqualFold(item.Nameserver, rest[len(rest)-1]) {
			continue
		}
		out = append(out, item)
	}
	f.autoprimaries = out
	writeJSON(w, 204, nil)
}

func (f *fakePDNS) serveStatistics(w http.ResponseWriter, r *http.Request) {
	// Форма ответа повторяет реальный PowerDNS 4.8.3: скаляры + MapStatisticItem.
	items := []pdns.StatisticItem{
		{Name: "uptime", Type: "StatisticItem", Value: rawJSON(`"3600"`)},
		{Name: "latency", Type: "StatisticItem", Value: rawJSON(`"120"`)},
		{Name: "qsize-q", Type: "StatisticItem", Value: rawJSON(`"0"`)},
		{Name: "udp-queries", Type: "StatisticItem", Value: rawJSON(`"100"`)},
		{Name: "tcp-queries", Type: "StatisticItem", Value: rawJSON(`"5"`)},
		{Name: "udp-answers", Type: "StatisticItem", Value: rawJSON(`"95"`)},
		{Name: "packetcache-hit", Type: "StatisticItem", Value: rawJSON(`"90"`)},
		{Name: "packetcache-miss", Type: "StatisticItem", Value: rawJSON(`"10"`)},
		{Name: "query-cache-hit", Type: "StatisticItem", Value: rawJSON(`"55"`)},
		{Name: "query-cache-miss", Type: "StatisticItem", Value: rawJSON(`"45"`)},
		{Name: "servfail-packets", Type: "StatisticItem", Value: rawJSON(`"1"`)},
		{Name: "nxdomain-packets", Type: "StatisticItem", Value: rawJSON(`"2"`)},
		{Name: "security-status", Type: "StatisticItem", Value: rawJSON(`"1"`)},
		{Name: "response-by-qtype", Type: "MapStatisticItem",
			Value: rawJSON(`[{"name":"A","value":"50"},{"name":"AAAA","value":"30"}]`)},
		{Name: "response-by-rcode", Type: "MapStatisticItem",
			Value: rawJSON(`[{"name":"No Error","value":"90"}]`)},
	}
	if r.URL.Query().Get("includerings") == "true" {
		items = append(items, pdns.StatisticItem{
			Name: "ring-queries", Type: "RingStatisticItem",
			Value: rawJSON(`[{"qname":"example.org."},{"qname":"x.org."}]`),
		})
	}
	writeJSON(w, 200, items)
}

func (f *fakePDNS) serveConfig(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	value := `"yes"`
	if f.serverDNSSECOff {
		value = `"no"`
	}
	f.mu.Unlock()
	writeJSON(w, 200, []pdns.ConfigSetting{
		{Name: "api-key", Type: "ConfigSetting", Value: rawJSON(`"super-secret-value"`)},
		{Name: "webserver", Type: "ConfigSetting", Value: rawJSON(`"yes"`)},
		{Name: "local-port", Type: "ConfigSetting", Value: rawJSON(`"53"`)},
		{Name: "dnssec", Type: "ConfigSetting", Value: rawJSON(value)},
	})
}

func (f *fakePDNS) serveCache(w http.ResponseWriter, r *http.Request, rest []string) {
	if len(rest) == 0 || rest[0] != "flush" || r.Method != http.MethodPut {
		writeJSON(w, 404, map[string]string{"error": "Not Found"})
		return
	}
	var body struct {
		Domain string `json:"domain"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	f.cacheFlushes = append(f.cacheFlushes, body.Domain)
	f.mu.Unlock()
	writeJSON(w, 204, nil)
}

func (f *fakePDNS) serveSearch(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	if strings.TrimSpace(query) == "" {
		writeJSON(w, 422, map[string]string{"error": "q is required"})
		return
	}
	items := []map[string]any{
		{"object_type": "zone", "name": "example.org.", "zone_id": "example.org.", "kind": "Native"},
		{"object_type": "record", "name": "www.example.org.", "type": "A", "content": "192.0.2.5",
			"zone": "example.org.", "zone_id": "example.org."},
	}
	max, _ := strconv.Atoi(r.URL.Query().Get("max"))
	if max > 0 && len(items) > max {
		items = items[:max]
	}
	writeJSON(w, 200, items)
}

func (f *fakePDNS) isDisabled(feature string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.disabled[feature]
}

func rawJSON(s string) json.RawMessage { return json.RawMessage(s) }

// parseZoneText строит зону из текста в формате AXFR (упрощённо).
func parseZoneText(name, kind, text string) *pdns.Zone {
	zone := &pdns.Zone{
		ID: name, Name: name, Kind: kind, Serial: 1, SoaEditAPI: "DEFAULT",
		RRsets: []pdns.RRSet{},
	}
	for _, rawLine := range strings.Split(text, "\n") {
		line := rawLine
		if i := strings.IndexByte(line, ';'); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "$") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		// name ttl IN TYPE content...
		owner, ttlText, typ := fields[0], fields[1], strings.ToUpper(fields[3])
		content := strings.Join(fields[4:], " ")
		ttl, _ := strconv.Atoi(ttlText)
		if owner == "@" {
			owner = name
		} else if !strings.HasSuffix(owner, ".") {
			owner = owner + "." + name
		}
		idx := -1
		for i, rr := range zone.RRsets {
			if strings.EqualFold(rr.Name, owner) && rr.Type == typ {
				idx = i
				break
			}
		}
		if idx >= 0 {
			zone.RRsets[idx].Records = append(zone.RRsets[idx].Records, pdns.Record{Content: content})
			continue
		}
		zone.RRsets = append(zone.RRsets, pdns.RRSet{
			Name: owner, Type: typ, TTL: ttl,
			Records: []pdns.Record{{Content: content}},
		})
	}
	return zone
}

func applyPatches(zone *pdns.Zone, patches []pdns.RRSet) {
	for _, p := range patches {
		idx := -1
		for i, rr := range zone.RRsets {
			if strings.EqualFold(rr.Name, p.Name) && strings.EqualFold(rr.Type, p.Type) {
				idx = i
				break
			}
		}
		if strings.EqualFold(p.ChangeType, pdns.ChangeTypeDelete) {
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
		zone.RRsets = append(zone.RRsets, pdns.RRSet{Name: p.Name, Type: p.Type, TTL: p.TTL, Records: p.Records})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ---------------------------------------------------------------------------
// Test environment
// ---------------------------------------------------------------------------

const (
	adminUser     = "admin"
	adminPassword = "admin_password"
	apiKey        = "test-api-key"
)

type testEnv struct {
	t      *testing.T
	srv    *httptest.Server
	client *testClient
	db     *sqlx.DB
	fake   *fakePDNS
	// router — тот же роутер, что обслуживает srv (для проверки маршрутов).
	router *chi.Mux
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	return newTestEnvWith(t, nil)
}

// newTestEnvWith позволяет изменить конфигурацию до создания сервера.
func newTestEnvWith(t *testing.T, mutate func(*config.Config)) *testEnv {
	t.Helper()

	db, err := database.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(db, nil); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	hash, err := auth.HashPassword(adminPassword)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if _, err := database.SeedAdmin(db, adminUser, adminPassword, hash, nil); err != nil {
		t.Fatalf("seed: %v", err)
	}

	cfg := &config.Config{
		Listen:           ":0",
		DatabasePath:     "test.db",
		JWTSecret:        "test-secret-0123456789abcdef",
		AccessTTLMinutes: 15,
		RefreshTTLDays:   7,
		PowerDNS: config.PowerDNS{
			APIURL: "http://127.0.0.1:8081", APIKey: apiKey, ServerID: "localhost", TimeoutSeconds: 3,
		},
		Defaults: config.Defaults{Nameservers: []string{"ns1.example.net.", "ns2.example.net."}, RecordTTL: 3600},
	}

	if mutate != nil {
		mutate(cfg)
	}

	jwtMgr := auth.NewManager(cfg.JWTSecret, cfg.AccessTTL(), cfg.RefreshTTL(), false)
	fake := newFakePDNS()
	pdnsSrv := httptest.NewServer(fake)
	t.Cleanup(pdnsSrv.Close)
	pdnsClient := pdns.New(pdnsSrv.URL, apiKey, "localhost", 3*time.Second)

	logWriter := io.Writer(io.Discard)
	if os.Getenv("PANEL_TEST_VERBOSE") != "" {
		logWriter = os.Stderr
	}
	log := slog.New(slog.NewTextHandler(logWriter, &slog.HandlerOptions{Level: slog.LevelDebug}))
	server := handlers.NewServer(db, cfg, jwtMgr, pdnsClient, log, "test", "test", nil)
	router := server.Router()
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	return &testEnv{
		t:      t,
		srv:    srv,
		client: &testClient{t: t, srv: srv, cookies: map[string]string{}},
		db:     db,
		fake:   fake,
		router: router,
	}
}

type testClient struct {
	t       *testing.T
	srv     *httptest.Server
	cookies map[string]string
}

type response struct {
	status int
	body   []byte
	header http.Header
}

func (c *testClient) do(method, path string, body any, headers map[string]string) response {
	c.t.Helper()

	var reader io.Reader
	if body != nil {
		blob, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(blob)
	}

	req, err := http.NewRequest(method, c.srv.URL+path, reader)
	if err != nil {
		c.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if len(c.cookies) > 0 {
		parts := make([]string, 0, len(c.cookies))
		for name, value := range c.cookies {
			parts = append(parts, name+"="+value)
		}
		sort.Strings(parts)
		req.Header.Set("Cookie", strings.Join(parts, "; "))
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.srv.Client().Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	for _, cookie := range resp.Cookies() {
		if cookie.MaxAge < 0 || cookie.Value == "" {
			delete(c.cookies, cookie.Name)
			continue
		}
		c.cookies[cookie.Name] = cookie.Value
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatalf("read body: %v", err)
	}
	return response{status: resp.StatusCode, body: data, header: resp.Header}
}

func (c *testClient) json(method, path string, body, out any) response {
	c.t.Helper()
	resp := c.do(method, path, body, nil)
	if out != nil && len(bytes.TrimSpace(resp.body)) > 0 {
		if err := json.Unmarshal(resp.body, out); err != nil {
			c.t.Fatalf("%s %s: decode %q: %v", method, path, string(resp.body), err)
		}
	}
	return resp
}

func (e *testEnv) login(username, password string) response {
	e.t.Helper()
	return e.client.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": username,
		"password": password,
	}, nil)
}

func (e *testEnv) mustLogin(username, password string) map[string]any {
	e.t.Helper()
	var user map[string]any
	resp := e.client.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": username,
		"password": password,
	}, &user)
	if resp.status != http.StatusOK {
		e.t.Fatalf("login %s: status %d body %s", username, resp.status, resp.body)
	}
	return user
}

func (e *testEnv) auditEntries() []database.AuditEntry {
	e.t.Helper()
	page, err := database.ListAudit(e.db, database.AuditFilter{Limit: 200})
	if err != nil {
		e.t.Fatalf("list audit: %v", err)
	}
	return page.Items
}

func (e *testEnv) auditByAction(action string) []database.AuditEntry {
	e.t.Helper()
	var out []database.AuditEntry
	for _, entry := range e.auditEntries() {
		if entry.Action == action {
			out = append(out, entry)
		}
	}
	return out
}

func decodeError(t *testing.T, resp response) string {
	t.Helper()
	var payload struct {
		Error   string         `json:"error"`
		Details map[string]any `json:"details"`
	}
	if err := json.Unmarshal(resp.body, &payload); err != nil {
		t.Fatalf("decode error body %q: %v", string(resp.body), err)
	}
	return payload.Error
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestHealthIsPublicAndHidesSecrets(t *testing.T) {
	env := newTestEnv(t)

	var body map[string]any
	resp := env.client.json(http.MethodGet, "/api/health", nil, &body)
	if resp.status != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("health: %d %v", resp.status, body)
	}
	if body["version"] != "test" || body["build_date"] != "test" {
		t.Fatalf("health build info: %v", body)
	}
	if strings.Contains(string(resp.body), apiKey) {
		t.Fatal("api key leaked into health response")
	}

	pdnsHealth := env.client.do(http.MethodGet, "/api/health/pdns", nil, nil)
	if pdnsHealth.status != http.StatusUnauthorized {
		t.Fatalf("pdns health must require auth, got %d", pdnsHealth.status)
	}

	env.mustLogin(adminUser, adminPassword)
	var info map[string]any
	resp = env.client.json(http.MethodGet, "/api/health/pdns", nil, &info)
	if resp.status != http.StatusOK || info["status"] != "ok" {
		t.Fatalf("pdns health after login: %d %v", resp.status, info)
	}
	if strings.Contains(string(resp.body), apiKey) {
		t.Fatal("api key leaked into pdns health response")
	}
}

func TestSPAFallbackServesHTML(t *testing.T) {
	env := newTestEnv(t)

	resp := env.client.do(http.MethodGet, "/zones/example.org.", nil, nil)
	if resp.status != http.StatusOK {
		t.Fatalf("deep link must serve SPA, got %d", resp.status)
	}
	if !strings.Contains(strings.ToLower(resp.header.Get("Content-Type")), "text/html") {
		t.Fatalf("want html content type, got %q", resp.header.Get("Content-Type"))
	}
	if !strings.Contains(resp.header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatal("CSP header missing on SPA response")
	}

	api := env.client.do(http.MethodGet, "/api/does-not-exist", nil, nil)
	if api.status != http.StatusNotFound {
		t.Fatalf("unknown api route must be 404 JSON, got %d", api.status)
	}
	if strings.Contains(strings.ToLower(api.header.Get("Content-Type")), "text/html") {
		t.Fatal("api 404 must not be HTML")
	}
}

func TestUnauthenticatedAPI(t *testing.T) {
	env := newTestEnv(t)

	for _, path := range []string{"/api/zones", "/api/audit", "/api/users", "/api/auth/me"} {
		resp := env.client.do(http.MethodGet, path, nil, nil)
		if resp.status != http.StatusUnauthorized {
			t.Fatalf("%s must be 401, got %d", path, resp.status)
		}
	}
}

func TestLoginFailuresAreAuditedIndistinguishably(t *testing.T) {
	env := newTestEnv(t)

	unknown := env.login("nobody", "whatever-password")
	badPassword := env.login(adminUser, "wrong-password")
	if unknown.status != http.StatusUnauthorized || badPassword.status != http.StatusUnauthorized {
		t.Fatalf("want 401 for both, got %d and %d", unknown.status, badPassword.status)
	}
	if decodeError(t, unknown) != decodeError(t, badPassword) {
		t.Fatal("error message must not reveal whether the user exists")
	}

	failures := env.auditByAction(database.ActionLoginFailed)
	if len(failures) != 2 {
		t.Fatalf("want 2 failed login audit rows, got %d", len(failures))
	}
	for _, f := range failures {
		if f.Status != database.StatusFailure {
			t.Fatalf("failed login must be audited as failure: %+v", f)
		}
	}
}

func TestLoginSetsSecureCookieAttributes(t *testing.T) {
	env := newTestEnv(t)

	resp := env.doLoginRaw()
	if resp.status != http.StatusOK {
		t.Fatalf("login failed: %d %s", resp.status, resp.body)
	}

	var access, refresh *http.Cookie
	for _, raw := range resp.header.Values("Set-Cookie") {
		cookie := parseSetCookie(t, raw)
		switch cookie.Name {
		case auth.AccessCookieName:
			access = cookie
		case auth.RefreshCookieName:
			refresh = cookie
		}
	}
	if access == nil || refresh == nil {
		t.Fatalf("both cookies must be set, got %v", resp.header.Values("Set-Cookie"))
	}
	if !access.HttpOnly || access.SameSite != http.SameSiteStrictMode || access.Path != "/" {
		t.Fatalf("access cookie attributes wrong: %+v", access)
	}
	if !refresh.HttpOnly || refresh.SameSite != http.SameSiteStrictMode || refresh.Path != auth.RefreshCookiePath {
		t.Fatalf("refresh cookie attributes wrong: %+v", refresh)
	}

	var user map[string]any
	resp = env.client.json(http.MethodGet, "/api/auth/me", nil, &user)
	if resp.status != http.StatusOK || user["username"] != adminUser {
		t.Fatalf("me: %d %v", resp.status, user)
	}
	if user["must_change_password"] != true {
		t.Fatal("seeded admin must have must_change_password=true")
	}
}

func (e *testEnv) doLoginRaw() response {
	e.t.Helper()
	return e.client.do(http.MethodPost, "/api/auth/login",
		map[string]string{"username": adminUser, "password": adminPassword}, nil)
}

func parseSetCookie(t *testing.T, raw string) *http.Cookie {
	t.Helper()
	header := http.Header{}
	header.Add("Set-Cookie", raw)
	for _, c := range (&http.Response{Header: header}).Cookies() {
		return c
	}
	t.Fatalf("cannot parse cookie %q", raw)
	return nil
}

func TestRefreshRotationAndReuseDetection(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	first := env.client.cookies[auth.RefreshCookieName]
	if first == "" {
		t.Fatal("refresh cookie missing after login")
	}

	resp := env.client.json(http.MethodPost, "/api/auth/refresh", nil, nil)
	if resp.status != http.StatusOK {
		t.Fatalf("refresh failed: %d %s", resp.status, resp.body)
	}
	second := env.client.cookies[auth.RefreshCookieName]
	if second == "" || second == first {
		t.Fatal("refresh must rotate the refresh token")
	}

	// Повторное использование отозванного токена — атака.
	env.client.cookies[auth.RefreshCookieName] = first
	reuse := env.client.json(http.MethodPost, "/api/auth/refresh", nil, nil)
	if reuse.status != http.StatusUnauthorized {
		t.Fatalf("reused refresh token must be rejected, got %d", reuse.status)
	}
	if len(env.auditByAction(database.ActionRefreshReuse)) != 1 {
		t.Fatal("reuse must be audited")
	}

	// Семья отозвана целиком, поэтому валидный второй токен тоже мёртв.
	env.client.cookies[auth.RefreshCookieName] = second
	afterRevoke := env.client.json(http.MethodPost, "/api/auth/refresh", nil, nil)
	if afterRevoke.status != http.StatusUnauthorized {
		t.Fatalf("whole family must be revoked, got %d", afterRevoke.status)
	}
}

func TestLogoutRevokesRefreshToken(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	resp := env.client.json(http.MethodPost, "/api/auth/logout", nil, nil)
	if resp.status != http.StatusNoContent {
		t.Fatalf("logout: %d", resp.status)
	}
	if len(env.auditByAction(database.ActionLogout)) != 1 {
		t.Fatal("logout must be audited")
	}

	env.client.cookies[auth.RefreshCookieName] = "revoked"
	if code := env.client.json(http.MethodPost, "/api/auth/refresh", nil, nil).status; code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout must be 401, got %d", code)
	}
}

func TestOriginGuardRejectsForeignOrigin(t *testing.T) {
	env := newTestEnv(t)

	resp := env.client.do(http.MethodPost, "/api/auth/login",
		map[string]string{"username": adminUser, "password": adminPassword},
		map[string]string{"Origin": "http://evil.example"})
	if resp.status != http.StatusForbidden {
		t.Fatalf("foreign origin must be rejected, got %d", resp.status)
	}

	same := env.client.do(http.MethodPost, "/api/auth/login",
		map[string]string{"username": adminUser, "password": adminPassword},
		map[string]string{"Origin": env.srv.URL})
	if same.status != http.StatusOK {
		t.Fatalf("same origin must pass, got %d (%s)", same.status, same.body)
	}
}

func TestChangePasswordClearsMustChangeFlag(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	wrong := env.client.json(http.MethodPost, "/api/auth/change-password", map[string]string{
		"current_password": "nope", "new_password": "brand-new-password",
	}, nil)
	if wrong.status != http.StatusBadRequest {
		t.Fatalf("wrong current password must be 400, got %d", wrong.status)
	}

	short := env.client.json(http.MethodPost, "/api/auth/change-password", map[string]string{
		"current_password": adminPassword, "new_password": "short",
	}, nil)
	if short.status != http.StatusUnprocessableEntity {
		t.Fatalf("short password must be 422, got %d", short.status)
	}

	resp := env.client.json(http.MethodPost, "/api/auth/change-password", map[string]string{
		"current_password": adminPassword, "new_password": "brand-new-password",
	}, nil)
	if resp.status != http.StatusNoContent {
		t.Fatalf("change password: %d %s", resp.status, resp.body)
	}

	var user map[string]any
	env.client.json(http.MethodGet, "/api/auth/me", nil, &user)
	if user["must_change_password"] != false {
		t.Fatal("must_change_password must be cleared")
	}

	// Старый пароль больше не работает, новый — работает.
	if code := env.login(adminUser, adminPassword).status; code != http.StatusUnauthorized {
		t.Fatalf("old password must stop working, got %d", code)
	}
	if code := env.login(adminUser, "brand-new-password").status; code != http.StatusOK {
		t.Fatalf("new password must work, got %d", code)
	}
}

func TestZoneLifecycle(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	var created map[string]any
	resp := env.client.json(http.MethodPost, "/api/zones", map[string]any{
		"name":        "new.example",
		"kind":        "Native",
		"nameservers": []string{"ns1.new.example.", "ns2.new.example."},
	}, &created)
	if resp.status != http.StatusCreated {
		t.Fatalf("create zone: %d %s", resp.status, resp.body)
	}
	if created["id"] != "new.example." {
		t.Fatalf("zone id must be normalised with trailing dot, got %v", created["id"])
	}

	var list []map[string]any
	env.client.json(http.MethodGet, "/api/zones", nil, &list)
	if len(list) != 2 {
		t.Fatalf("want 2 zones, got %d", len(list))
	}
	for _, zone := range list {
		if zone["name"] == "new.example." && zone["record_count"] != float64(3) {
			t.Fatalf("record_count must count individual records (SOA + 2 NS), got %v", zone["record_count"])
		}
	}

	var search []map[string]any
	env.client.json(http.MethodGet, "/api/zones?search=NEW.exam", nil, &search)
	if len(search) != 1 || search[0]["name"] != "new.example." {
		t.Fatalf("search filter failed: %v", search)
	}

	var detail struct {
		Zone    map[string]any   `json:"zone"`
		Records []map[string]any `json:"records"`
	}
	resp = env.client.json(http.MethodGet, "/api/zones/new.example.", nil, &detail)
	if resp.status != http.StatusOK {
		t.Fatalf("get zone: %d", resp.status)
	}
	if len(detail.Records) != 3 {
		t.Fatalf("want SOA + 2 NS records, got %d", len(detail.Records))
	}

	// PUT: только разрешённые поля, без serial.
	kind := "Master"
	resp = env.client.json(http.MethodPut, "/api/zones/new.example.", map[string]any{"kind": kind}, nil)
	if resp.status != http.StatusOK {
		t.Fatalf("update zone: %d %s", resp.status, resp.body)
	}
	puts := env.fake.snapshotPuts()
	if len(puts) != 1 {
		t.Fatalf("want 1 put, got %d", len(puts))
	}
	for _, forbidden := range []string{"serial", "notified_serial", "rrsets", "id"} {
		if _, ok := puts[len(puts)-1][forbidden]; ok {
			t.Fatalf("PUT body must not contain %q: %v", forbidden, puts)
		}
	}

	createAudit := env.auditByAction(database.ActionZoneCreate)
	if len(createAudit) != 1 || createAudit[0].Zone == nil || *createAudit[0].Zone != "new.example." {
		t.Fatalf("zone.create audit missing: %+v", createAudit)
	}
	if createAudit[0].OldValue != nil {
		t.Fatal("zone.create must have null old_value")
	}
	if createAudit[0].NewValue == nil || !strings.Contains(*createAudit[0].NewValue, "new.example.") {
		t.Fatalf("zone.create must store new_value: %+v", createAudit[0].NewValue)
	}
	if len(env.auditByAction(database.ActionZoneUpdate)) != 1 {
		t.Fatal("zone.update must be audited")
	}

	resp = env.client.json(http.MethodDelete, "/api/zones/new.example.", nil, nil)
	if resp.status != http.StatusNoContent {
		t.Fatalf("delete zone: %d", resp.status)
	}
	if code := env.client.json(http.MethodGet, "/api/zones/new.example.", nil, nil).status; code != http.StatusNotFound {
		t.Fatalf("deleted zone must be 404, got %d", code)
	}
	deleted := env.auditByAction(database.ActionZoneDelete)
	if len(deleted) != 1 || deleted[0].OldValue == nil {
		t.Fatal("zone.delete must audit the zone snapshot")
	}

	// Некорректный kind отклоняется без обращения к PowerDNS.
	bad := env.client.json(http.MethodPost, "/api/zones", map[string]any{"name": "x.example.", "kind": "Bogus"}, nil)
	if bad.status != http.StatusUnprocessableEntity {
		t.Fatalf("bogus kind must be 422, got %d", bad.status)
	}
}

func TestRecordMutationsAndAudit(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	// Добавление первой A-записи.
	var record map[string]any
	resp := env.client.json(http.MethodPost, "/api/zones/example.org./records", map[string]any{
		"name": "www", "type": "A", "ttl": 300, "content": "192.0.2.5",
	}, &record)
	if resp.status != http.StatusCreated {
		t.Fatalf("add record: %d %s", resp.status, resp.body)
	}
	if record["name"] != "www.example.org." {
		t.Fatalf("record name must be expanded to FQDN, got %v", record["name"])
	}

	patches := env.fake.snapshotPatches()
	if len(patches) != 1 {
		t.Fatalf("want 1 patch, got %d", len(patches))
	}
	if patches[0].ChangeType != pdns.ChangeTypeReplace || patches[0].Name != "www.example.org." {
		t.Fatalf("unexpected patch: %+v", patches[0])
	}
	if patches[0].TTL != 300 || len(patches[0].Records) != 1 || patches[0].Records[0].Content != "192.0.2.5" {
		t.Fatalf("unexpected patch payload: %+v", patches[0])
	}

	// Вторая A-запись — RRSet перезаписывается целиком.
	env.client.json(http.MethodPost, "/api/zones/example.org./records", map[string]any{
		"name": "www.example.org.", "type": "A", "ttl": 300, "content": "192.0.2.6",
	}, nil)
	patches = env.fake.snapshotPatches()
	if len(patches[0].Records) != 2 {
		t.Fatalf("want 2 records in the RRSet, got %d", len(patches[0].Records))
	}

	// Изменение записи.
	resp = env.client.json(http.MethodPut, "/api/zones/example.org./records", map[string]any{
		"old": map[string]any{"name": "www", "type": "A", "content": "192.0.2.5"},
		"new": map[string]any{"name": "www", "type": "A", "ttl": 600, "content": "192.0.2.99"},
	}, nil)
	if resp.status != http.StatusOK {
		t.Fatalf("update record: %d %s", resp.status, resp.body)
	}
	patches = env.fake.snapshotPatches()
	if patches[0].TTL != 600 {
		t.Fatalf("ttl must be updated, got %d", patches[0].TTL)
	}
	contents := map[string]bool{}
	for _, r := range patches[0].Records {
		contents[r.Content] = true
	}
	if contents["192.0.2.5"] || !contents["192.0.2.99"] || !contents["192.0.2.6"] {
		t.Fatalf("unexpected records after update: %+v", patches[0].Records)
	}

	// Удаление одной из двух записей — RRSet остаётся.
	resp = env.client.json(http.MethodDelete, "/api/zones/example.org./records", map[string]any{
		"name": "www", "type": "A", "content": "192.0.2.6",
	}, nil)
	if resp.status != http.StatusNoContent {
		t.Fatalf("delete record: %d %s", resp.status, resp.body)
	}
	patches = env.fake.snapshotPatches()
	if patches[0].ChangeType != pdns.ChangeTypeReplace || len(patches[0].Records) != 1 {
		t.Fatalf("want REPLACE with 1 record, got %+v", patches[0])
	}

	// Удаление последней записи — RRSet удаляется.
	env.client.json(http.MethodDelete, "/api/zones/example.org./records", map[string]any{
		"name": "www", "type": "A", "content": "192.0.2.99",
	}, nil)
	patches = env.fake.snapshotPatches()
	if patches[0].ChangeType != pdns.ChangeTypeDelete {
		t.Fatalf("last record must delete the whole RRSet, got %+v", patches[0])
	}
	if len(patches[0].Records) != 0 || patches[0].TTL != 0 {
		t.Fatal("DELETE changetype must not include records or ttl")
	}

	if n := len(env.auditByAction(database.ActionRecordCreate)); n != 2 {
		t.Fatalf("want 2 record.create audit rows, got %d", n)
	}
	updates := env.auditByAction(database.ActionRecordUpdate)
	if len(updates) != 1 {
		t.Fatalf("want 1 record.update audit row, got %d", len(updates))
	}
	if updates[0].OldValue == nil || !strings.Contains(*updates[0].OldValue, "192.0.2.5") {
		t.Fatalf("record.update must audit the old RRSet: %+v", updates[0].OldValue)
	}
	if updates[0].NewValue == nil || !strings.Contains(*updates[0].NewValue, "192.0.2.99") {
		t.Fatalf("record.update must audit the new RRSet: %+v", updates[0].NewValue)
	}
	if updates[0].RecordName == nil || *updates[0].RecordName != "www.example.org." {
		t.Fatalf("record.update must store record_name: %+v", updates[0])
	}
	if n := len(env.auditByAction(database.ActionRecordDelete)); n != 2 {
		t.Fatalf("want 2 record.delete audit rows, got %d", n)
	}
}

func TestRecordValidationAndConflicts(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	badIP := env.client.json(http.MethodPost, "/api/zones/example.org./records", map[string]any{
		"name": "bad", "type": "A", "content": "300.1.1.1",
	}, nil)
	if badIP.status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid IPv4 must be 422, got %d", badIP.status)
	}
	var payload struct {
		Error   string         `json:"error"`
		Details map[string]any `json:"details"`
	}
	_ = json.Unmarshal(badIP.body, &payload)
	if payload.Details["field"] != "content" {
		t.Fatalf("validation error must point to the content field: %s", badIP.body)
	}

	env.client.json(http.MethodPost, "/api/zones/example.org./records", map[string]any{
		"name": "alias", "type": "CNAME", "content": "target.example.org.",
	}, nil)
	conflict := env.client.json(http.MethodPost, "/api/zones/example.org./records", map[string]any{
		"name": "alias", "type": "TXT", "content": "hello",
	}, nil)
	if conflict.status != http.StatusConflict {
		t.Fatalf("CNAME conflict must be 409, got %d (%s)", conflict.status, conflict.body)
	}

	env.client.json(http.MethodPost, "/api/zones/example.org./records", map[string]any{
		"name": "dup", "type": "TXT", "content": "same",
	}, nil)
	duplicate := env.client.json(http.MethodPost, "/api/zones/example.org./records", map[string]any{
		"name": "dup", "type": "TXT", "content": "same",
	}, nil)
	if duplicate.status != http.StatusConflict {
		t.Fatalf("duplicate record must be 409, got %d", duplicate.status)
	}

	outside := env.client.json(http.MethodPost, "/api/zones/example.org./records", map[string]any{
		"name": "www.other.org.", "type": "A", "content": "192.0.2.1",
	}, nil)
	if outside.status != http.StatusUnprocessableEntity {
		t.Fatalf("name outside the zone must be 422, got %d", outside.status)
	}

	failed := 0
	for _, entry := range env.auditEntries() {
		if entry.Status == database.StatusFailure {
			failed++
		}
	}
	if failed == 0 {
		t.Fatal("failed mutations must be audited")
	}
}

func TestApexInvariantsAreProtected(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	deleteNS := env.client.json(http.MethodDelete, "/api/zones/example.org./records", map[string]any{
		"name": "@", "type": "NS", "content": "ns1.example.org.",
	}, nil)
	if deleteNS.status != http.StatusUnprocessableEntity {
		t.Fatalf("removing the last apex NS must be 422, got %d", deleteNS.status)
	}

	deleteSOA := env.client.json(http.MethodDelete, "/api/zones/example.org./records", map[string]any{
		"name": "@", "type": "SOA", "content": "ns1.example.org. hostmaster.example.org. 2024010101 10800 3600 604800 3600",
	}, nil)
	if deleteSOA.status != http.StatusUnprocessableEntity {
		t.Fatalf("removing apex SOA must be 422, got %d", deleteSOA.status)
	}

	// Редактирование SOA разрешено.
	updateSOA := env.client.json(http.MethodPut, "/api/zones/example.org./records", map[string]any{
		"old": map[string]any{"name": "@", "type": "SOA", "content": "ns1.example.org. hostmaster.example.org. 2024010101 10800 3600 604800 3600"},
		"new": map[string]any{"name": "@", "type": "SOA", "ttl": 3600, "content": "ns1.example.org. hostmaster.example.org. 2024010199 10800 3600 604800 3600"},
	}, nil)
	if updateSOA.status != http.StatusOK {
		t.Fatalf("editing apex SOA must be allowed, got %d (%s)", updateSOA.status, updateSOA.body)
	}
}

func TestRecordChangesAllowedWhenApexNSIsAlreadyMissing(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	add := env.client.json(http.MethodPost, "/api/zones/example.org./records", map[string]any{
		"name": "recent", "type": "A", "content": "192.0.2.55",
	}, nil)
	if add.status != http.StatusCreated {
		t.Fatalf("add record: %d %s", add.status, add.body)
	}

	// Имитируем уже сломанную зону без apex-NS: такие зоны существуют,
	// например после импорта, и не должны блокировать правку прочих записей.
	env.fake.mu.Lock()
	zone := env.fake.zones["example.org."]
	for i, rr := range zone.RRsets {
		if strings.EqualFold(rr.Type, "NS") && rr.Name == zone.Name {
			zone.RRsets = append(zone.RRsets[:i], zone.RRsets[i+1:]...)
			break
		}
	}
	env.fake.mu.Unlock()

	del := env.client.json(http.MethodDelete, "/api/zones/example.org./records", map[string]any{
		"name": "recent", "type": "A", "content": "192.0.2.55",
	}, nil)
	if del.status != http.StatusNoContent {
		t.Fatalf("deleting a non-apex record without apex-NS must be allowed, got %d (%s)", del.status, del.body)
	}
}

func TestSlaveZoneIsReadOnly(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	resp := env.client.json(http.MethodPost, "/api/zones", map[string]any{
		"name": "slave.example", "kind": "Slave", "masters": []string{"192.0.2.1"},
	}, nil)
	if resp.status != http.StatusCreated {
		t.Fatalf("create slave zone: %d %s", resp.status, resp.body)
	}

	add := env.client.json(http.MethodPost, "/api/zones/slave.example./records", map[string]any{
		"name": "www", "type": "A", "content": "192.0.2.9",
	}, nil)
	if add.status != http.StatusUnprocessableEntity {
		t.Fatalf("slave zone must reject record changes, got %d", add.status)
	}

	slaveWithoutMasters := env.client.json(http.MethodPost, "/api/zones", map[string]any{
		"name": "slave2.example", "kind": "Slave",
	}, nil)
	if slaveWithoutMasters.status != http.StatusUnprocessableEntity {
		t.Fatalf("slave zone without masters must be 422, got %d", slaveWithoutMasters.status)
	}
}

func TestUsersPermissionsAndLastAdminGuard(t *testing.T) {
	env := newTestEnv(t)
	var admin map[string]any
	env.client.json(http.MethodPost, "/api/auth/login", map[string]string{
		"username": adminUser, "password": adminPassword}, &admin)
	adminID := int64(admin["id"].(float64))

	var bob map[string]any
	resp := env.client.json(http.MethodPost, "/api/users", map[string]any{
		"username": "bob", "password": "bob-password-1", "role": "user",
	}, &bob)
	if resp.status != http.StatusCreated {
		t.Fatalf("create user: %d %s", resp.status, resp.body)
	}
	bobID := int64(bob["id"].(float64))

	duplicate := env.client.json(http.MethodPost, "/api/users", map[string]any{
		"username": "BOB", "password": "bob-password-1", "role": "user",
	}, nil)
	if duplicate.status != http.StatusConflict {
		t.Fatalf("duplicate username must be 409, got %d", duplicate.status)
	}
	weak := env.client.json(http.MethodPost, "/api/users", map[string]any{
		"username": "weak", "password": "short", "role": "user",
	}, nil)
	if weak.status != http.StatusUnprocessableEntity {
		t.Fatalf("short password must be 422, got %d", weak.status)
	}
	badName := env.client.json(http.MethodPost, "/api/users", map[string]any{
		"username": "a", "password": "long-enough-password", "role": "user",
	}, nil)
	if badName.status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid username must be 422, got %d", badName.status)
	}

	// bob — обычный пользователь.
	env.mustLogin("bob", "bob-password-1")
	if code := env.client.json(http.MethodGet, "/api/users", nil, nil).status; code != http.StatusForbidden {
		t.Fatalf("regular user must not list users, got %d", code)
	}
	if code := env.client.json(http.MethodGet, "/api/zones", nil, nil).status; code != http.StatusOK {
		t.Fatalf("regular user must list zones, got %d", code)
	}

	// Админ сбрасывает пароль bob — сессии разрываются.
	env.mustLogin(adminUser, adminPassword)
	reset := env.client.json(http.MethodPut, "/api/users/"+itoa(bobID), map[string]any{
		"password": "bob-password-2",
	}, &bob)
	if reset.status != http.StatusOK {
		t.Fatalf("reset password: %d %s", reset.status, reset.body)
	}
	if bob["must_change_password"] != true {
		t.Fatal("reset password must force a password change")
	}
	if len(env.auditByAction(database.ActionUserResetPassword)) != 1 {
		t.Fatal("password reset must be audited")
	}

	// Сессия bob инвалидирована, но новые куки от последнего админ-логина
	// активны — поэтому проверяем именно отозванность refresh-токена bob.
	var revoked int
	if err := env.db.Get(&revoked, `SELECT COUNT(*) FROM refresh_tokens WHERE user_id = ? AND revoked_at IS NOT NULL`, bobID); err != nil {
		t.Fatalf("count revoked: %v", err)
	}
	if revoked == 0 {
		t.Fatal("password reset must revoke the user's refresh tokens")
	}

	// Защита последнего администратора.
	selfDelete := env.client.json(http.MethodDelete, "/api/users/"+itoa(adminID), nil, nil)
	if selfDelete.status != http.StatusConflict {
		t.Fatalf("self delete must be 409, got %d", selfDelete.status)
	}
	selfDemote := env.client.json(http.MethodPut, "/api/users/"+itoa(adminID), map[string]any{"role": "user"}, nil)
	if selfDemote.status != http.StatusConflict {
		t.Fatalf("self demotion must be 409, got %d", selfDemote.status)
	}
	selfDeactivate := env.client.json(http.MethodPut, "/api/users/"+itoa(adminID), map[string]any{"is_active": false}, nil)
	if selfDeactivate.status != http.StatusConflict {
		t.Fatalf("self deactivation must be 409, got %d", selfDeactivate.status)
	}

	deleted := env.client.json(http.MethodDelete, "/api/users/"+itoa(bobID), nil, nil)
	if deleted.status != http.StatusNoContent {
		t.Fatalf("delete user: %d %s", deleted.status, deleted.body)
	}
	if len(env.auditByAction(database.ActionUserDelete)) != 1 {
		t.Fatal("user.delete must be audited")
	}
}

func TestUserListNeverExposesPasswordHash(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	resp := env.client.do(http.MethodGet, "/api/users", nil, nil)
	if resp.status != http.StatusOK {
		t.Fatalf("list users: %d", resp.status)
	}
	if bytes.Contains(resp.body, []byte("password_hash")) || bytes.Contains(resp.body, []byte("$2a$")) {
		t.Fatalf("password hash must never be serialised: %s", resp.body)
	}
}

func TestZoneIDValidation(t *testing.T) {
	env := newTestEnv(t)
	env.mustLogin(adminUser, adminPassword)

	for _, bad := range []string{"/api/zones/%20", "/api/zones/not a domain"} {
		code := env.client.json(http.MethodGet, bad, nil, nil).status
		if code != http.StatusBadRequest {
			t.Fatalf("%s must be 400, got %d", bad, code)
		}
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
