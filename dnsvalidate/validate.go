// Package dnsvalidate содержит серверную валидацию имён и записей DNS.
// Правила намеренно совпадают с клиентской проверкой во фронтенде.
package dnsvalidate

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"pdns-panel/config"
)

// RecordInput — запись в том виде, в каком её присылает API панели.
type RecordInput struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	TTL      int    `json:"ttl"`
	Content  string `json:"content"`
	Disabled bool   `json:"disabled"`
}

// ValidationError описывает ошибку валидации конкретного поля.
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *ValidationError) Error() string { return e.Message }

func errField(field, msg string) error {
	return &ValidationError{Field: field, Message: msg}
}

// KnownKinds — поддерживаемые типы зон.
var KnownKinds = map[string]bool{
	"Native": true,
	"Master": true,
	"Slave":  true,
}

// ValidateKind проверяет тип зоны.
func ValidateKind(kind string) (string, error) {
	k := strings.TrimSpace(kind)
	if k == "" {
		return "Native", nil
	}
	normalized := strings.ToUpper(k[:1]) + strings.ToLower(k[1:])
	if !KnownKinds[normalized] {
		return "", fmt.Errorf("недопустимый тип зоны %q (ожидается Native, Master или Slave)", kind)
	}
	return normalized, nil
}

// NormalizeDNSName превращает имя в FQDN с завершающей точкой.
func NormalizeDNSName(name string) (string, error) {
	s := strings.TrimSpace(name)
	if s == "" {
		return "", errors.New("имя не может быть пустым")
	}
	s = strings.TrimSuffix(s, ".")
	if s == "" {
		return "", errors.New("некорректное имя")
	}
	if len(s)+1 > 253 {
		return "", errors.New("имя слишком длинное (максимум 253 символа)")
	}
	labels := strings.Split(s, ".")
	for i, label := range labels {
		if label == "" {
			return "", errors.New("имя содержит пустую метку")
		}
		if len(label) > 63 {
			return "", errors.New("метка имени длиннее 63 символов")
		}
		if i == 0 && label == "*" {
			continue
		}
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return "", fmt.Errorf("метка %q не может начинаться или заканчиваться дефисом", label)
		}
		for _, r := range label {
			switch {
			case r >= 'a' && r <= 'z':
			case r >= 'A' && r <= 'Z':
			case r >= '0' && r <= '9':
			case r == '-' || r == '_':
			default:
				return "", fmt.Errorf("недопустимый символ %q в имени", string(r))
			}
		}
	}
	return s + ".", nil
}

// NormalizeZoneName проверяет и нормализует имя зоны.
func NormalizeZoneName(name string) (string, error) {
	fqdn, err := NormalizeDNSName(name)
	if err != nil {
		return "", fmt.Errorf("некорректное имя зоны: %w", err)
	}
	return fqdn, nil
}

// NormalizeRecordName нормализует имя записи относительно зоны.
// Пустое имя и "@" означают apex зоны; имя без завершающей точки считается
// относительным и дополняется зоной (как принято в DNS).
func NormalizeRecordName(name, zone string) (string, error) {
	z := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(zone), ".") + ".")

	n := strings.TrimSpace(name)
	switch {
	case n == "" || n == "@":
		return z, nil
	case n == "*":
		return "*." + z, nil
	}

	if !strings.HasSuffix(n, ".") {
		n += "." + z
	}
	fqdn, err := NormalizeDNSName(n)
	if err != nil {
		return "", err
	}
	if !InZone(fqdn, z) {
		return "", fmt.Errorf("имя должно находиться в зоне %s", z)
	}
	return strings.ToLower(fqdn), nil
}

// InZone сообщает, принадлежит ли имя зоне (сама зона или её подобласть).
func InZone(name, zone string) bool {
	name = strings.ToLower(strings.TrimSuffix(name, ".") + ".")
	zone = strings.ToLower(strings.TrimSuffix(zone, ".") + ".")
	if name == zone {
		return true
	}
	return strings.HasSuffix(name, "."+zone)
}

// NormalizeType приводит тип записи к верхнему регистру.
func NormalizeType(t string) (string, error) {
	typ := strings.ToUpper(strings.TrimSpace(t))
	if typ == "" {
		return "", errField("type", "тип записи обязателен")
	}
	for _, r := range typ {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
			return "", errField("type", "недопустимый тип записи")
		}
	}
	return typ, nil
}

// ValidateTTL проверяет TTL и подставляет значение по умолчанию.
func ValidateTTL(ttl, fallback int) (int, error) {
	if ttl == 0 {
		if fallback < config.MinRecordTTL || fallback > config.MaxRecordTTL {
			fallback = config.DefaultRecordTTL
		}
		return fallback, nil
	}
	if ttl < config.MinRecordTTL || ttl > config.MaxRecordTTL {
		return 0, errField("ttl", fmt.Sprintf("TTL должен быть в диапазоне %d..%d", config.MinRecordTTL, config.MaxRecordTTL))
	}
	return ttl, nil
}

// ValidateRecord проверяет и нормализует запись. zone — FQDN зоны.
func ValidateRecord(in RecordInput, zone string, defaultTTL int) (RecordInput, error) {
	typ, err := NormalizeType(in.Type)
	if err != nil {
		return RecordInput{}, err
	}
	name, err := NormalizeRecordName(in.Name, zone)
	if err != nil {
		return RecordInput{}, errField("name", err.Error())
	}
	ttl, err := ValidateTTL(in.TTL, defaultTTL)
	if err != nil {
		return RecordInput{}, err
	}
	content, err := ValidateContent(typ, in.Content)
	if err != nil {
		return RecordInput{}, err
	}
	return RecordInput{
		Name:     name,
		Type:     typ,
		TTL:      ttl,
		Content:  content,
		Disabled: in.Disabled,
	}, nil
}

// ValidateContent проверяет значение записи в зависимости от типа.
func ValidateContent(typ, content string) (string, error) {
	value := strings.TrimSpace(content)
	if value == "" {
		return "", errField("content", "значение записи обязательно")
	}
	switch typ {
	case "A":
		ip := net.ParseIP(value)
		if ip == nil || ip.To4() == nil {
			return "", errField("content", "некорректный IPv4-адрес")
		}
		return ip.To4().String(), nil

	case "AAAA":
		ip := net.ParseIP(value)
		if ip == nil || ip.To4() != nil {
			return "", errField("content", "некорректный IPv6-адрес")
		}
		return ip.String(), nil

	case "CNAME", "NS", "PTR", "DNAME":
		fqdn, err := NormalizeDNSName(value)
		if err != nil {
			return "", errField("content", fmt.Sprintf("некорректное доменное имя: %v", err))
		}
		return fqdn, nil

	case "MX":
		fields := strings.Fields(value)
		if len(fields) != 2 {
			return "", errField("content", "формат MX: «приоритет хост.» (например, 10 mail.example.org.)")
		}
		prio, err := parseUint16(fields[0])
		if err != nil {
			return "", errField("content", "приоритет MX должен быть числом 0..65535")
		}
		target, err := NormalizeDNSName(fields[1])
		if err != nil {
			return "", errField("content", fmt.Sprintf("некорректный хост MX: %v", err))
		}
		return fmt.Sprintf("%d %s", prio, target), nil

	case "SRV":
		fields := strings.Fields(value)
		if len(fields) != 4 {
			return "", errField("content", "формат SRV: «приоритет вес порт цель.»")
		}
		nums := make([]uint64, 3)
		for i := 0; i < 3; i++ {
			n, err := parseUint16(fields[i])
			if err != nil {
				return "", errField("content", "приоритет, вес и порт SRV должны быть числами 0..65535")
			}
			nums[i] = uint64(n)
		}
		target, err := NormalizeDNSName(fields[3])
		if err != nil {
			return "", errField("content", fmt.Sprintf("некорректная цель SRV: %v", err))
		}
		return fmt.Sprintf("%d %d %d %s", nums[0], nums[1], nums[2], target), nil

	case "CAA":
		flags, tag, rest, ok := splitCAA(value)
		if !ok {
			return "", errField("content", "формат CAA: «флаги тег \"значение\"» (например, 0 issue \"letsencrypt.org\")")
		}
		if flags < 0 || flags > 255 {
			return "", errField("content", "флаги CAA должны быть в диапазоне 0..255")
		}
		switch tag {
		case "issue", "issuewild", "iodef", "contactemail", "contactphone":
		default:
			return "", errField("content", "тег CAA должен быть issue, issuewild или iodef")
		}
		if rest == "" {
			return "", errField("content", "значение CAA не может быть пустым")
		}
		return fmt.Sprintf("%d %s %s", flags, tag, quoteIfNeeded(rest)), nil

	case "TXT":
		return quoteIfNeeded(value), nil

	case "SOA":
		fields := strings.Fields(value)
		if len(fields) != 7 {
			return "", errField("content", "формат SOA: «mname rname serial refresh retry expire minimum»")
		}
		mname, err := NormalizeDNSName(fields[0])
		if err != nil {
			return "", errField("content", "некорректное первичное имя в SOA")
		}
		rname, err := NormalizeDNSName(fields[1])
		if err != nil {
			return "", errField("content", "некорректное имя ответственного в SOA")
		}
		for i := 2; i < 7; i++ {
			if _, err := strconv.ParseUint(fields[i], 10, 32); err != nil {
				return "", errField("content", "числовые поля SOA должны быть неотрицательными целыми")
			}
		}
		return fmt.Sprintf("%s %s %s %s %s %s %s",
			mname, rname, fields[2], fields[3], fields[4], fields[5], fields[6]), nil

	default:
		// Прочие типы: пропускаем с базовой проверкой длины.
		if len(value) > 4000 {
			return "", errField("content", "значение записи слишком длинное")
		}
		return value, nil
	}
}

func parseUint16(s string) (uint16, error) {
	n, err := strconv.ParseUint(s, 10, 16)
	if err != nil {
		return 0, err
	}
	return uint16(n), nil
}

func quoteIfNeeded(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && strings.HasPrefix(s, "\"") && strings.HasSuffix(s, "\"") {
		return s
	}
	return "\"" + strings.ReplaceAll(s, "\"", "\\\"") + "\""
}

func splitCAA(value string) (flags int, tag, rest string, ok bool) {
	i := strings.IndexAny(value, " \t")
	if i <= 0 {
		return 0, "", "", false
	}
	n, err := strconv.Atoi(value[:i])
	if err != nil {
		return 0, "", "", false
	}
	remainder := strings.TrimSpace(value[i+1:])
	j := strings.IndexAny(remainder, " \t")
	if j <= 0 {
		return 0, "", "", false
	}
	return n, strings.ToLower(remainder[:j]), strings.TrimSpace(remainder[j+1:]), true
}

// IsApex сообщает, что имя совпадает с apex зоны.
func IsApex(name, zone string) bool {
	return strings.EqualFold(strings.TrimSuffix(name, "."), strings.TrimSuffix(zone, "."))
}

// CheckConflicts проверяет конфликты с уже существующими RRSet зоны.
// candidate — целевой набор (имя+тип) с учётом добавляемой/изменяемой записи.
func CheckConflicts(typ, name string, existing []RRSetView) error {
	name = strings.ToLower(strings.TrimSuffix(name, ".") + ".")
	hasCNAME := false
	hasOther := false
	for _, rr := range existing {
		if strings.ToLower(strings.TrimSuffix(rr.Name, ".")+".") != name {
			continue
		}
		if strings.EqualFold(rr.Type, "CNAME") {
			hasCNAME = true
		} else {
			hasOther = true
		}
	}
	if typ == "CNAME" && hasOther {
		return fmt.Errorf("рядом с CNAME не может быть других записей")
	}
	if typ != "CNAME" && hasCNAME {
		return fmt.Errorf("на этом имени уже есть запись CNAME, другие типы запрещены")
	}
	return nil
}

// RRSetView — минимальное представление RRSet для проверки конфликтов.
type RRSetView struct {
	Name string
	Type string
}
