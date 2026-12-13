// Package dnsutil содержит вычисления имён DNS вне семантики валидации:
// обратные зоны, PTR-имена, префиксы.
package dnsutil

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// ReverseName возвращает PTR-имя для адреса.
//
//	192.168.200.5 -> 5.200.168.192.in-addr.arpa.
//	2001:db8::1   -> 1.0.0.0.….ip6.arpa.
func ReverseName(ip net.IP) (string, error) {
	if ip == nil {
		return "", fmt.Errorf("некорректный IP-адрес")
	}
	if v4 := ip.To4(); v4 != nil {
		return fmt.Sprintf("%d.%d.%d.%d.in-addr.arpa.", v4[3], v4[2], v4[1], v4[0]), nil
	}
	v6 := ip.To16()
	if v6 == nil {
		return "", fmt.Errorf("некорректный IP-адрес")
	}
	nibbles := make([]string, 0, 32)
	for i := len(v6) - 1; i >= 0; i-- {
		// Младший nibble байта идёт первым — так порядок меток получается
		// строго обратным к hex-записи адреса.
		nibbles = append(nibbles, string(hexDigit(v6[i]&0x0f)), string(hexDigit(v6[i]>>4)))
	}
	return strings.Join(nibbles, ".") + ".ip6.arpa.", nil
}

// ParseReverseName выполняет обратную операцию: PTR-имя -> адрес.
//
//	5.200.168.192.in-addr.arpa. -> 192.168.200.5
func ParseReverseName(ptr string) (net.IP, error) {
	name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(ptr), "."))
	switch {
	case strings.HasSuffix(name, ".in-addr.arpa"):
		labels := strings.Split(strings.TrimSuffix(name, ".in-addr.arpa"), ".")
		if len(labels) != 4 {
			return nil, fmt.Errorf("некорректное обратное имя IPv4")
		}
		octets := make([]byte, 0, 4)
		for i := len(labels) - 1; i >= 0; i-- {
			n, err := strconv.Atoi(labels[i])
			if err != nil || n < 0 || n > 255 {
				return nil, fmt.Errorf("некорректное обратное имя IPv4")
			}
			octets = append(octets, byte(n))
		}
		return net.IPv4(octets[0], octets[1], octets[2], octets[3]).To4(), nil

	case strings.HasSuffix(name, ".ip6.arpa"):
		digits := strings.Split(strings.TrimSuffix(name, ".ip6.arpa"), ".")
		if len(digits) != 32 {
			return nil, fmt.Errorf("некорректное обратное имя IPv6")
		}
		buf := make([]byte, 16)
		for i, d := range digits {
			v, err := strconv.ParseUint(d, 16, 8)
			if err != nil {
				return nil, fmt.Errorf("некорректное обратное имя IPv6")
			}
			// digits[0] — младший nibble адреса.
			pos := 15 - i/2
			if i%2 == 0 {
				buf[pos] |= byte(v)
			} else {
				buf[pos] |= byte(v) << 4
			}
		}
		return net.IP(buf), nil

	default:
		return nil, fmt.Errorf("имя не является обратным (in-addr.arpa / ip6.arpa)")
	}
}

// ReverseZoneFromPrefix возвращает имя обратной зоны для подсети.
//
//	192.168.200.0/24 -> 200.168.192.in-addr.arpa.
//	10.0.0.0/16     -> 0.10.in-addr.arpa.
//	2001:db8::/32   -> 8.b.d.0.1.0.0.2.ip6.arpa.
//
// Поддерживаются только границы октетов для IPv4 (/8, /16, /24, /32) и
// границы nibble для IPv6 (кратные 4).
func ReverseZoneFromPrefix(cidr string) (string, error) {
	ip, network, err := net.ParseCIDR(strings.TrimSpace(cidr))
	if err != nil {
		return "", fmt.Errorf("некорректный CIDR: %s", cidr)
	}
	ones, bits := network.Mask.Size()
	if ones == 0 {
		return "", fmt.Errorf("нулевой префикс не образует обратную зону")
	}

	if v4 := ip.To4(); v4 != nil {
		if bits != 32 || ones%8 != 0 {
			return "", fmt.Errorf("для IPv4 поддерживаются только границы октетов: /8, /16, /24, /32")
		}
		octets := int(ones / 8)
		parts := make([]string, 0, octets)
		for i := octets - 1; i >= 0; i-- {
			parts = append(parts, strconv.Itoa(int(v4[i])))
		}
		return strings.Join(parts, ".") + ".in-addr.arpa.", nil
	}

	v6 := ip.To16()
	if v6 == nil || bits != 128 {
		return "", fmt.Errorf("некорректный CIDR: %s", cidr)
	}
	if ones%4 != 0 {
		return "", fmt.Errorf("для IPv6 префикс должен быть кратен 4 (граница nibble)")
	}
	digits := make([]string, 0, 32)
	for _, b := range v6 {
		digits = append(digits, string(hexDigit(b>>4)), string(hexDigit(b&0x0f)))
	}
	digits = digits[:ones/4]
	reversed := make([]string, 0, len(digits))
	for i := len(digits) - 1; i >= 0; i-- {
		reversed = append(reversed, digits[i])
	}
	return strings.Join(reversed, ".") + ".ip6.arpa.", nil
}

// SuggestedPrefix подсказывает размер обратной зоны для адреса: /24 для IPv4
// и /64 для IPv6 (граница подсети по умолчанию).
func SuggestedPrefix(ip net.IP) string {
	if v4 := ip.To4(); v4 != nil {
		return fmt.Sprintf("%d.%d.%d.0/24", v4[0], v4[1], v4[2])
	}
	if ip.To16() != nil {
		return ip.Mask(net.CIDRMask(64, 128)).String() + "/64"
	}
	return ""
}

func hexDigit(b byte) byte {
	const digits = "0123456789abcdef"
	return digits[b&0x0f]
}
