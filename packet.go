package main

import (
	"crypto/ed25519"
	"encoding/binary"
	"encoding/hex"
	"math"
	"strings"
	"unicode"
)

const (
	pushHeard     = 0x88 // the radio's report of a packet it heard
	typeAdvert    = 4
	typeTrace     = 9
	advertMin     = 32 + 4 + 64 + 1 // key, time, signature, flags
	maxNameLength = 64
)

var routes = [4]string{"transport-flood", "flood", "direct", "transport-direct"}
var kinds = [5]string{"none", "chat", "repeater", "room", "sensor"}

// Packet is everything that leaves the house about one packet. The packet's contents are never part of it.
type Packet struct {
	At    int64    `json:"at"`
	SNR   *float64 `json:"snr,omitempty"`
	RSSI  *int     `json:"rssi,omitempty"`
	Route string   `json:"route"`
	Type  int      `json:"type"`
	Hops  int      `json:"hops"`
	Path  string   `json:"path,omitempty"`
	// From a signed advert only, which every node broadcasts about itself.
	Key  string   `json:"key,omitempty"`
	Name string   `json:"name,omitempty"`
	Kind string   `json:"kind,omitempty"`
	Lat  *float64 `json:"lat,omitempty"`
	Lon  *float64 `json:"lon,omitempty"`
}

// readHeard turns one report from the radio into a Packet; false for any other frame or an unreadable packet.
func readHeard(frame []byte, at int64) (Packet, bool) {
	if len(frame) < 5 || frame[0] != pushHeard {
		return Packet{}, false
	}
	snr, rssi, raw := float64(int8(frame[1]))/4, int(int8(frame[2])), frame[3:]
	header, rest := raw[0], raw[1:]
	route := header & 3
	if route == 0 || route == 3 { // transport codes
		if len(rest) < 4 {
			return Packet{}, false
		}
		rest = rest[4:]
	}
	if len(rest) < 1 {
		return Packet{}, false
	}
	size, hops := int(rest[0]>>6)+1, int(rest[0]&63)
	rest = rest[1:]
	if size > 3 || len(rest) < size*hops {
		return Packet{}, false
	}
	p := Packet{At: at, Route: routes[route], Type: int(header >> 2 & 15), Hops: hops}
	if snr != 0 || rssi != 0 {
		p.SNR, p.RSSI = &snr, &rssi
	}
	if p.Type != typeTrace { // a trace's path holds signal readings, not repeaters
		p.Path = hex.EncodeToString(rest[:size*hops])
	}
	if p.Type == typeAdvert {
		p.readAdvert(rest[size*hops:])
	}
	return p, true
}

// readAdvert adds who sent it, only when the signature checks.
func (p *Packet) readAdvert(b []byte) {
	if len(b) < advertMin {
		return
	}
	key, sig, app := b[:32], b[36:100], b[100:]
	signed := append(append([]byte{}, b[:36]...), app...)
	if !ed25519.Verify(ed25519.PublicKey(key), signed, sig) {
		return
	}
	flags, rest := app[0], app[1:]
	if int(flags&15) >= len(kinds) {
		return
	}
	take := func(mask byte, n int) []byte {
		if flags&mask == 0 {
			return nil
		}
		if len(rest) < n {
			rest = nil
			return nil
		}
		got := rest[:n]
		rest = rest[n:]
		return got
	}
	place := take(0x10, 8)
	take(0x20, 2)
	take(0x40, 2)
	p.Key, p.Kind = hex.EncodeToString(key), kinds[flags&15]
	if flags&0x80 != 0 {
		p.Name = cleanName(string(rest))
	}
	if place != nil {
		lat := float64(int32(binary.LittleEndian.Uint32(place))) / 1e6
		lon := float64(int32(binary.LittleEndian.Uint32(place[4:]))) / 1e6
		if math.Abs(lat) <= 90 && math.Abs(lon) <= 180 && (lat != 0 || lon != 0) {
			p.Lat, p.Lon = &lat, &lon
		}
	}
}

func cleanName(s string) string {
	r := []rune(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return -1
		}
		return c
	}, strings.ToValidUTF8(s, "\uFFFD")))
	if len(r) > maxNameLength {
		r = r[:maxNameLength]
	}
	return string(r)
}
