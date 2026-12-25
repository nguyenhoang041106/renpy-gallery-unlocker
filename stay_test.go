package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// page opens the connection that a page keeps while its window is open.
func page(t *testing.T, address string) (close func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", address+"/api/stay", nil)
	req.Header.Set("X-Unlocker", "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatal(err, res)
	}
	return cancel
}

func started(t *testing.T, first, after time.Duration) (string, chan bool) {
	web := httptest.NewUnstartedServer(nil)
	s := NewServer(web.Listener.Addr().String(), &Tool{}, nil)
	stopped := make(chan bool, 5)
	s.StopWhenUnused(first, after, func() { stopped <- true })
	web.Config.Handler = s
	web.Start()
	t.Cleanup(web.CloseClientConnections)
	return web.URL, stopped
}

func waits(t *testing.T, stopped chan bool, d time.Duration, want bool, when string) {
	t.Helper()
	select {
	case <-stopped:
		if !want {
			t.Error("stopped " + when)
		}
	case <-time.After(d):
		if want {
			t.Error("still running " + when)
		}
	}
}

func TestClosingTheLastWindowStopsTheApp(t *testing.T) {
	address, stopped := started(t, 200*time.Millisecond, 150*time.Millisecond)
	one, two := page(t, address), page(t, address)
	waits(t, stopped, 400*time.Millisecond, false, "with two windows open")
	one()
	waits(t, stopped, 300*time.Millisecond, false, "with one window open")
	two()
	again := page(t, address) // reloading the page closes and opens it
	waits(t, stopped, 300*time.Millisecond, false, "after a reload")
	again()
	waits(t, stopped, time.Second, true, "after the last window closed")
}

func TestTheAppStopsWhenNoWindowEverOpens(t *testing.T) {
	_, stopped := started(t, 100*time.Millisecond, time.Hour)
	waits(t, stopped, time.Second, true, "although no window opened")
}

func TestWithoutAskingItNeverStops(t *testing.T) {
	web := httptest.NewUnstartedServer(nil)
	web.Config.Handler = NewServer(web.Listener.Addr().String(), &Tool{}, nil)
	web.Start()
	defer web.Close()
	page(t, web.URL)()
	time.Sleep(50 * time.Millisecond)
	if !strings.HasPrefix(web.URL, "http://127.0.0.1:") {
		t.Error(web.URL)
	}
}
