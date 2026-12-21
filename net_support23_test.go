package main

import "testing"

func TestSupport23WireOnlyIDsAndTarget(t *testing.T) {
	ok := wireCommand{Op: "support", IDs: []int{12, 13}, Target: 81}
	if c, err := gameCommand(ok); err != nil || c.Op != "support" || c.Target != 81 || len(c.IDs) != 2 {
		t.Fatalf("valid support mapping: %+v %v", c, err)
	}
	for name, edit := range map[string]func(*wireCommand){
		"no worker":   func(c *wireCommand) { c.IDs = nil },
		"no target":   func(c *wireCommand) { c.Target = 0 },
		"queue":       func(c *wireCommand) { c.Append = true },
		"coordinates": func(c *wireCommand) { x := 5.; c.X = &x },
		"kind":        func(c *wireCommand) { c.Kind = "guard" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := ok
			edit(&bad)
			if _, err := gameCommand(bad); err == nil {
				t.Fatal("illegal support command accepted")
			}
		})
	}
}
