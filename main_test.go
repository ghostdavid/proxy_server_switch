package main

import "testing"

func TestAutoStartRequested(t *testing.T) {
	for _, test := range []struct {
		args []string
		want bool
	}{
		{args: nil, want: false},
		{args: []string{"--other"}, want: false},
		{args: []string{"--other", "--autostart"}, want: true},
	} {
		if got := autoStartRequested(test.args); got != test.want {
			t.Errorf("autoStartRequested(%q) = %v, want %v", test.args, got, test.want)
		}
	}
}
