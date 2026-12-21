package main

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAddress(t *testing.T) {
	for _, s := range []string{"http://127.0.0.1:49736", "http://127.0.0.1:1"} {
		if !validLocalAddress(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"http://example.com:123", "http://127.0.0.1:123@evil.com", "http://127.0.0.1:123/a", "http://127.0.0.1:123?x=1", "http://127.0.0.1", "https://127.0.0.1:123"} {
		if validLocalAddress(s) {
			t.Fatal(s)
		}
	}
	r := &readyOutput{ready: make(chan string, 1)}
	r.Write([]byte("startup\nHODA_RE"))
	r.Write([]byte("ADY http://127.0.0.1:9876\r\n"))
	select {
	case u := <-r.ready:
		if !validLocalAddress(u) {
			t.Fatal(u)
		}
	default:
		t.Fatal("ready marker not read")
	}
}
func TestEngineProcess(t *testing.T) {
	exe := os.Getenv("HODA_TEST_ENGINE")
	if exe == "" {
		t.Skip("no test engine specified")
	}
	t.Setenv("HODA_PORT", "0")
	home := t.TempDir()
	p, url, err := startEngine(exe, home, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(url, "http://127.0.0.1:") {
		t.Fatal(url)
	}
	start := time.Now()
	if err = p.stop(); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("slow shutdown")
	}
}
