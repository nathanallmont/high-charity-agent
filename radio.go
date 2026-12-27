package main

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"time"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

// The only two things ever sent to the radio: hello, and a question that proves it is still there. Neither transmits.
var (
	hello = append([]byte{1, 1, 0, 0, 0, 0, 0, 0}, "hc-agent"...)
	ping  = []byte{22, 3}
)

const (
	replyHello = 5
	maxFrame   = 1024
)

// link holds the radio connection's timings, so tests can shorten them.
type link struct {
	port        string // empty means any USB port with a MeshCore radio on it
	helloEvery  time.Duration
	helloTries  int
	quietPing   time.Duration
	quietGiveUp time.Duration
	retry       time.Duration
	onState     func(connected bool)
	onFrame     func(frame []byte)
}

func newLink(port string) *link {
	return &link{port: port, helloEvery: 2 * time.Second, helloTries: 5, quietPing: time.Minute,
		quietGiveUp: 90 * time.Second, retry: 5 * time.Second}
}

// run keeps a radio connected until the context ends.
func (l *link) run(ctx context.Context) {
	for ctx.Err() == nil {
		for _, name := range l.candidates() {
			if ctx.Err() != nil {
				return
			}
			rw, err := open(name)
			if err != nil {
				continue
			}
			_ = l.session(ctx, rw)
			l.onState(false)
		}
		select {
		case <-ctx.Done():
		case <-time.After(l.retry):
		}
	}
}

func (l *link) candidates() []string {
	if l.port != "" {
		return []string{l.port}
	}
	ports, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return nil
	}
	var names []string
	for _, p := range ports {
		if p.IsUSB {
			names = append(names, p.Name)
		}
	}
	return names
}

func open(name string) (io.ReadWriteCloser, error) {
	if strings.Contains(name, ":") { // a radio on the network
		return net.DialTimeout("tcp", name, 10*time.Second)
	}
	return serial.Open(name, &serial.Mode{BaudRate: 115200})
}

// session talks to one port until it fails, goes quiet or the context ends.
func (l *link) session(ctx context.Context, rw io.ReadWriteCloser) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer rw.Close()
	frames, failed := make(chan []byte), make(chan error, 1)
	go func() {
		failed <- readFrames(rw, func(f []byte) {
			select {
			case frames <- f:
			case <-ctx.Done():
			}
		})
	}()
	if err := send(rw, hello); err != nil {
		return err
	}
	connected, tries, last := false, 1, time.Now()
	tick := time.NewTicker(l.helloEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-failed:
			return err
		case f := <-frames:
			last = time.Now()
			if !connected && f[0] == replyHello {
				connected = true
				l.onState(true)
			}
			if connected {
				l.onFrame(f)
			}
		case <-tick.C:
			quiet := time.Since(last)
			switch {
			case !connected && tries >= l.helloTries:
				return errors.New("no MeshCore radio on this port")
			case !connected:
				tries++
				if err := send(rw, hello); err != nil {
					return err
				}
			case quiet > l.quietGiveUp:
				return errors.New("the radio stopped answering")
			case quiet > l.quietPing:
				if err := send(rw, ping); err != nil {
					return err
				}
			}
		}
	}
}

func send(w io.Writer, data []byte) error {
	_, err := w.Write(append([]byte{'<', byte(len(data)), byte(len(data) >> 8)}, data...))
	return err
}

// readFrames finds whole frames in the stream, skipping boot messages and noise.
func readFrames(r io.Reader, on func([]byte)) error {
	var buf []byte
	chunk := make([]byte, 512)
	for {
		n, err := r.Read(chunk)
		buf = append(buf, chunk[:n]...)
		for len(buf) >= 3 {
			size := int(buf[1]) | int(buf[2])<<8
			if buf[0] != '>' || size == 0 || size > maxFrame {
				buf = buf[1:]
				continue
			}
			if len(buf) < 3+size {
				break
			}
			on(append([]byte{}, buf[3:3+size]...))
			buf = buf[3+size:]
		}
		if err != nil {
			return err
		}
	}
}
