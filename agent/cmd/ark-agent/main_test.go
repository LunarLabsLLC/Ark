package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/LunarLabsLLC/Ark/packages/engine"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "isolation" {
		if err := run(os.Args[1:], engine.New([]engine.Approval{{Platform: engine.Platform(), Digest: engine.Digest}})); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}
