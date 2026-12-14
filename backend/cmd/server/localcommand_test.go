package main

import "testing"

func TestLocalCommand(t *testing.T) {
	local := [][]string{
		{"help"}, {"help", "setup"}, {"setup", "--force"}, {"upgrade"},
		{"config", "validate"}, {"service", "doctor"},
	}
	server := [][]string{
		nil, {"--listen", ":9000"}, {"config"}, {"service"}, {"config", "show"}, {"login"},
	}
	for _, args := range local {
		if localCommand(args) == nil {
			t.Errorf("%q: no local command, want one", args)
		}
	}
	for _, args := range server {
		if localCommand(args) != nil {
			t.Errorf("%q: a local command, want the server", args)
		}
	}
}
