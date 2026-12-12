package main

import (
	"testing"

	"laundry/internal/config"
)

func TestPreviewIsolation(t *testing.T) {
	demo, err := config.Load("../../configs/demo")
	if err != nil {
		t.Fatal(err)
	}
	real, err := config.Load("../../configs/schools")
	if err != nil {
		t.Fatal(err)
	}
	if checkDemo(":memory:", demo) != nil || checkDemo("data.db", demo) == nil || checkDemo(":memory:", append(demo, real...)) == nil {
		t.Fatal("demo history must be isolated from real sources and files")
	}
}
