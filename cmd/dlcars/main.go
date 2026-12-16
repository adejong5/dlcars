// Command dlcars runs the Duotronic LCARS server, and the tools for writing a site
// file: check, entities and schema.
package main

import (
	"fmt"
	"os"
	_ "time/tzdata" // charts label times in Home Assistant's zone; the image has no zoneinfo

	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/ha"
)

const usage = `usage: dlcars [command]

Commands:
  serve          run the server (the default)
  check [file]   check a site file, and its entities against Home Assistant
  entities       list Home Assistant's entities, to choose from for a site
  schema         print the site file's JSON Schema

Settings come from the environment and .env: https://lcars.duotronic.dev/getting-started/settings
Run "dlcars <command> -h" for a command's options.
`

func main() {
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "serve":
		serve(config.Load())
	case "check":
		os.Exit(check(config.Load(), args))
	case "entities":
		os.Exit(entities(config.Load(), args))
	case "schema":
		os.Exit(schema(args))
	case "help", "-h", "-help", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "dlcars: unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
}

// haURL is the Home Assistant WebSocket endpoint for the configuration.
func haURL(cfg config.Config) string {
	if cfg.ViaSupervisor() {
		return ha.SupervisorWSURL // reach HA through the Supervisor proxy
	}
	return ha.BuildWSURL(cfg.HAHost, cfg.HASSL)
}

// haWebURL is Home Assistant's web address, where LCARdS's sound files
// are. An app reaches Core directly: the Supervisor's proxy serves only
// its API, and the sound files need no token.
func haWebURL(cfg config.Config) string {
	if cfg.ViaSupervisor() {
		return ha.BuildHTTPURL(config.AddonHAHost, false)
	}
	return ha.BuildHTTPURL(cfg.HAHost, cfg.HASSL)
}

// haConfigured reports whether there is enough configuration to reach Home
// Assistant (independent of MOCK, which only affects the server).
func haConfigured(cfg config.Config) bool {
	return cfg.HAToken != "" && (cfg.Addon || cfg.HAHost != "")
}
