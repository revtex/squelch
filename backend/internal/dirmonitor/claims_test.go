package dirmonitor

import (
	"testing"
	"time"
)

func TestClaims_ARecordingIsClaimedOnce(t *testing.T) {
	var c claims
	pair := []string{"/w/call.m4a", "/w/call.json"}
	if !c.claim(1, pair) {
		t.Fatal("first claim refused")
	}
	if c.claim(1, []string{"/w/call.json", "/w/call.m4a"}) {
		t.Error("the same recording was claimed twice")
	}
	if !c.taken(1, "/w/call.json") {
		t.Error("the sidecar of a claimed recording is not taken")
	}
	if !c.claim(2, pair) {
		t.Error("another monitor's file of the same name was refused")
	}
}

func TestClaims_APairStaysClaimedAfterItsHandling(t *testing.T) {
	var c claims
	pair := []string{"/w/call.m4a", "/w/call.json"}
	c.claim(1, pair)
	c.release(1, pair, true)
	if !c.taken(1, "/w/call.json") {
		t.Fatal("a handled pair's other file is free at once")
	}
	for k := range c.until {
		c.until[k] = time.Now().Add(-time.Second)
	}
	if c.taken(1, "/w/call.json") || len(c.until) != 0 {
		t.Errorf("a pair whose memory ran out is still claimed: %v", c.until)
	}
}

func TestClaims_ALoneFileIsFreeOnceHandled(t *testing.T) {
	var c claims
	file := []string{"/w/latest.wav"}
	c.claim(1, file)
	c.release(1, file, false)
	if c.taken(1, "/w/latest.wav") || !c.claim(1, file) {
		t.Error("a file without a sidecar stays claimed, so writing it again would be ignored")
	}
}
