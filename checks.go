package main

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"time"
)

// clockLeeway is how far this computer's clock may be out before what it hears is given the wrong time.
const clockLeeway = 5 * time.Minute

var versionShape = regexp.MustCompile(`^v?(\d{1,6})\.(\d{1,6})\.(\d{1,6})$`)

// newer says whether one version comes after another; anything that isn't a version never does.
func newer(latest, current string) bool {
	l, c := versionShape.FindStringSubmatch(latest), versionShape.FindStringSubmatch(current)
	if l == nil || c == nil {
		return false
	}
	for i := 1; i < 4; i++ {
		a, _ := strconv.Atoi(l[i])
		b, _ := strconv.Atoi(c[i])
		if a != b {
			return a > b
		}
	}
	return false
}

// newest reads the latest version from where the download page points, without fetching anything.
func (s *sender) newest(ctx context.Context, page string) (string, error) {
	if u, err := url.Parse(page); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", errors.New("the website gave a download page that can't be used")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, page, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "high-charity-agent/"+version)
	res, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	to, err := res.Location()
	if err != nil {
		return "", fmt.Errorf("the download page answered %d", res.StatusCode)
	}
	v := versionShape.FindStringSubmatch(path.Base(to.Path))
	if v == nil {
		return "", errors.New("the download page names no version")
	}
	return v[1] + "." + v[2] + "." + v[3], nil
}

func (a *agent) checkVersion(ctx context.Context, page string) {
	if store != "" {
		return
	}
	v, err := a.sender.newest(ctx, page)
	if err != nil {
		log.Print("could not check for a newer version: ", err)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !newer(v, version) {
		v = ""
	}
	if v != "" && v != a.state.Newer {
		log.Printf("version %s is out; this is %s", v, version)
	}
	a.state.Newer = v
}

// clockWrong compares this computer's clock with High Charity's; it says nothing when it can't tell.
func clockWrong(date string, now time.Time) (wrong, known bool) {
	t, err := http.ParseTime(date)
	if err != nil {
		return false, false
	}
	return now.Sub(t).Abs() > clockLeeway, true
}

// expired is how a clock that is far out shows itself: the secure connection looks out of date.
func expired(err error) bool {
	var c x509.CertificateInvalidError
	return errors.As(err, &c) && c.Reason == x509.Expired
}

// setClock is called with the lock held.
func (a *agent) setClock(wrong bool) {
	if wrong != a.state.ClockWrong {
		log.Printf("this computer's clock is wrong: %t", wrong)
	}
	a.state.ClockWrong = wrong
}
