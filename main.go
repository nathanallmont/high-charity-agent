// High Charity Packet Collection Agent: sends what a MeshCore radio hears to high-charity.online.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
)

var version = "dev" // set when built
var store = ""      // set when built for the Microsoft Store, which does the updating

func main() {
	home, _ := os.UserConfigDir()
	dir := flag.String("data", filepath.Join(home, "high-charity-agent"), "where the key and unsent packets are kept")
	port := flag.String("port", "", "the radio's port, such as COM3 or /dev/ttyUSB0 (found by itself when left out)")
	key := flag.String("key", "", "save your code or key, then stop")
	noWindow := flag.Bool("no-window", false, "run without opening the window")
	url := flag.String("url", "", "send to this address instead of asking high-charity.online")
	show := flag.Bool("version", false, "print the version")
	flag.Parse()
	if *show {
		fmt.Println(version)
		return
	}
	if err := run(*dir, *port, *key, *url, *noWindow); err != nil {
		log.Fatal(err)
	}
}

func run(dir, port, key, url string, noWindow bool) error {
	a, err := newAgent(dir, url)
	if err != nil {
		return err
	}
	if key != "" {
		if !a.enter(key) {
			return fmt.Errorf("that doesn't look like a High Charity code or key")
		}
		fmt.Println("Saved. It is checked when the agent next runs.")
		return nil
	}
	l, running, err := listen()
	if err != nil {
		return err
	}
	if running {
		openWindow(fmt.Sprintf("http://127.0.0.1:%d", windowPort))
		return nil
	}
	if runtime.GOOS == "windows" { // there is no console to write to
		if f, err := os.Create(filepath.Join(dir, "agent.log")); err == nil {
			defer f.Close()
			log.SetOutput(f)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("agent %s started, window at http://%s", version, l.Addr())

	r := newLink(port)
	r.onState, r.onFrame = a.radio, a.heard
	var wg sync.WaitGroup
	for _, job := range []func(){
		func() { r.run(ctx) },
		func() { a.run(ctx) },
		func() { serve(ctx, l, handler(a, l.Addr().String(), stop)) },
	} {
		wg.Add(1)
		go func() { defer wg.Done(); job() }()
	}
	open := func() { openWindow("http://" + l.Addr().String()) }
	if !noWindow {
		open()
	}
	tray(ctx, a, open, stop)
	wg.Wait()
	return nil
}
