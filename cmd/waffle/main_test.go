package main

import (
	"slices"
	"testing"
)

func TestBareResumeOpensThePicker(t *testing.T) {
	cases := []struct {
		in   []string
		out  []string
		pick bool
	}{
		{[]string{"-r"}, []string{}, true},
		{[]string{"-r", "-plan"}, []string{"-plan"}, true},
		{[]string{"-r", "20261226-221541-b1f977"}, []string{"-r", "20261226-221541-b1f977"}, false},
		{[]string{"-r=last"}, []string{"-r=last"}, false},
		{[]string{"-p", "x", "--", "-r"}, []string{"-p", "x", "--", "-r"}, false},
	}
	for _, c := range cases {
		out, pick := bareResume(c.in)
		if pick != c.pick || !slices.Equal(out, c.out) {
			t.Errorf("bareResume(%q) = %q, %v; want %q, %v", c.in, out, pick, c.out, c.pick)
		}
	}
}
