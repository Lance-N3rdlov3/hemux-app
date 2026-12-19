// Package cli is hemux's command dispatcher: one flag.FlagSet per subcommand, no framework.
package cli

import (
	"fmt"
	"io"
	"sort"
)

const Version = "v2.0.0-dev"

// Context is what a subcommand gets: its own args and the output streams.
type Context struct {
	Args           []string
	Stdout, Stderr io.Writer
}

var commands = map[string]func(Context) int{}

// Register adds a subcommand; called from init() in each command's file.
func Register(name string, run func(Context) int) { commands[name] = run }

// Execute runs hemux with args (without the program name) and returns the exit code.
func Execute(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		usage(stdout)
		return 0
	}
	if args[0] == "--version" || args[0] == "version" {
		fmt.Fprintln(stdout, "hemux "+Version)
		return 0
	}
	run, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "hemux: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
	return run(Context{Args: args[1:], Stdout: stdout, Stderr: stderr})
}

func usage(w io.Writer) {
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Fprintf(w, "usage: hemux <command> [args]\ncommands: %v\n       hemux --version\n", names)
}
