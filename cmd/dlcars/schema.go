package main

import (
	"fmt"
	"os"

	"github.com/adejong5/dlcars/internal/site"
)

// schema prints the site file's JSON Schema.
func schema(args []string) int {
	if len(args) > 0 {
		fmt.Fprintln(os.Stderr, "usage: dlcars schema > site.schema.json")
		return 2
	}
	os.Stdout.Write(site.SchemaJSON())
	return 0
}
