package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func heardFrame(raw ...byte) []byte { return append([]byte{pushHeard, 26, 0x9c}, raw...) } // SNR 6.5, RSSI -100

func advertPacket(t *testing.T, name string, breakIt bool) ([]byte, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	app := []byte{0x10 | 0x40 | 0x80 | 2}
	app = binary.LittleEndian.AppendUint32(app, uint32(int32(52_300_000)))
	west := int32(-1_940_000)
	app = binary.LittleEndian.AppendUint32(app, uint32(west))
	app = append(append(app, 'V', 'B'), name...)
	head := binary.LittleEndian.AppendUint32(append([]byte{}, pub...), 1_800_000_000)
	sig := ed25519.Sign(priv, append(append([]byte{}, head...), app...))
	if breakIt {
		sig[0] ^= 1
	}
	raw := append([]byte{typeAdvert<<2 | 1, 1, 0xa1}, head...)
	return append(append(raw, sig...), app...), hex.EncodeToString(pub)
}

func TestMessageContentsNeverLeave(t *testing.T) {
	secret := []byte("meet me at the hill")
	p, ok := readHeard(heardFrame(append([]byte{5<<2 | 1, 0x42, 0xa1, 0xb2, 0xc3, 0xd4}, secret...)...), 1000)
	if !ok || p.Route != "flood" || p.Type != 5 || p.Hops != 2 || p.Path != "a1b2c3d4" || *p.SNR != 6.5 || *p.RSSI != -100 {
		t.Fatalf("read as %+v, %v", p, ok)
	}
	b, _ := json.Marshal(p)
	if bytes.Contains(b, []byte(hex.EncodeToString(secret))) || bytes.Contains(b, secret) {
		t.Fatalf("contents left in %s", b)
	}
}

func TestAdvert(t *testing.T) {
	raw, key := advertPacket(t, "Hill\x00top", false)
	p, ok := readHeard(heardFrame(raw...), 1000)
	if !ok || p.Key != key || p.Name != "Hilltop" || p.Kind != "repeater" || *p.Lat != 52.3 || *p.Lon != -1.94 {
		t.Fatalf("read as %+v", p)
	}
	raw, _ = advertPacket(t, "Fake", true)
	if p, ok = readHeard(heardFrame(raw...), 1000); !ok || p.Key != "" || p.Name != "" || p.Lat != nil {
		t.Fatalf("a bad signature was believed: %+v", p)
	}
}

func TestOddPackets(t *testing.T) {
	for name, raw := range map[string][]byte{
		"empty": {}, "header only": {0x15}, "path cut short": {0x15, 5, 1, 2}, "reserved size": {0x15, 0xc1, 1, 2, 3, 4},
		"no transport codes": {0x14, 1, 2},
	} {
		if p, ok := readHeard(heardFrame(raw...), 1); ok {
			t.Errorf("%s read as %+v", name, p)
		}
	}
	if _, ok := readHeard([]byte{5, 1, 2, 3, 4, 5}, 1); ok {
		t.Error("another kind of frame was read")
	}
	p, ok := readHeard([]byte{pushHeard, 0, 0, 0x15, 0, 9}, 1)
	if !ok || p.SNR != nil || p.RSSI != nil {
		t.Errorf("no signal read as %+v", p)
	}
	if p, _ = readHeard(heardFrame(typeTrace<<2|2, 2, 0x18, 0x20, 1, 2, 3), 1); p.Path != "" || p.Hops != 2 {
		t.Errorf("a trace's readings were taken for repeaters: %+v", p)
	}
	if n := []rune(cleanName(strings.Repeat("é", 200))); len(n) != maxNameLength {
		t.Errorf("name of %d", len(n))
	}
}

func TestFramesSurviveNoise(t *testing.T) {
	stream := append([]byte("boot: ok\r\n>"), 0, 0)
	stream = append(stream, '>', 2, 0, 7, 8, 'x', '>', 1, 0, 9)
	var got []byte
	err := readFrames(iotestOneByte{bytes.NewReader(stream)}, func(f []byte) { got = append(got, f...) })
	if err != io.EOF || !bytes.Equal(got, []byte{7, 8, 9}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

type iotestOneByte struct{ r io.Reader }

func (o iotestOneByte) Read(p []byte) (int, error) { return o.r.Read(p[:1]) }
