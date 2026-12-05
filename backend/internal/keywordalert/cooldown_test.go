package keywordalert

import (
	"testing"
	"time"
)

func TestCooldownSetZeroIsNoop(t *testing.T) {
	c := newCooldown()
	key := cooldownKey(1, 2)
	c.Set(key, 0)
	if c.Active(key) {
		t.Fatal("zero duration must not start a cooldown")
	}
	c.Set(key, 50*time.Millisecond)
	if !c.Active(key) {
		t.Fatal("positive duration should be active")
	}
}
