package main

import (
	"fmt"
	"io"

	"github.com/1solomonwakhungu/kfleet/internal/version"
)

const usage = `kfleet hub serves the web UI, REST API, and agent endpoints.

Usage:
  hub            Start the hub. All settings are KFLEET_* environment variables.
  hub mcp        Run the read-only MCP server over stdio.
  hub version    Print the version.
  hub help       Print this help.

Settings: https://github.com/1solomonwakhungu/kfleet/blob/main/docs/operations.md
`

// handleArguments answers arguments that must not start the server. It reports
// false when the hub should start or run the MCP server.
func handleArguments(args []string, stdout, stderr io.Writer) (exitCode int, handled bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch args[0] {
	case "mcp":
		return 0, false
	case "version", "--version", "-v":
		_, _ = fmt.Fprintf(stdout, "kfleet hub %s\n", version.String())
		return 0, true
	case "help", "--help", "-h":
		_, _ = fmt.Fprint(stdout, usage)
		return 0, true
	default:
		_, _ = fmt.Fprintf(stderr, "unknown argument %q\n\n%s", args[0], usage)
		return 2, true
	}
}
