package main

import (
	"context"
	"testing"
	"time"
)

func TestHTTPSURL(t *testing.T) {
	cases := []struct{ host, tlsAddr, want string }{
		{"example.org", ":443", "https://example.org/a?b=1"},
		{"example.org:80", ":443", "https://example.org/a?b=1"},
		{"example.org:3000", "", "https://example.org/a?b=1"},
		{"127.0.0.1:3023", "127.0.0.1:3443", "https://127.0.0.1:3443/a?b=1"},
		{"example.org", ":8443", "https://example.org:8443/a?b=1"},
		{"[::1]:3023", ":8443", "https://[::1]:8443/a?b=1"},
		{"[::1]:3023", ":443", "https://[::1]/a?b=1"},
		{"[::1]", ":443", "https://[::1]/a?b=1"},
	}
	for _, c := range cases {
		if got := httpsURL(c.host, c.tlsAddr, "/a?b=1"); got != c.want {
			t.Errorf("httpsURL(%q, %q) = %q, want %q", c.host, c.tlsAddr, got, c.want)
		}
	}
}

func TestStopOnCancelsWhenStopping(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	stopping := make(chan struct{})
	go stopOn(ctx, stopping, stop)
	close(stopping)
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("closing stopping did not cancel the run")
	}
}

func TestStopOnReturnsWhenRunEnds(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	returned := make(chan struct{})
	go func() { stopOn(ctx, make(chan struct{}), stop); close(returned) }()
	stop()
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("stopOn kept running after the run ended")
	}
}
