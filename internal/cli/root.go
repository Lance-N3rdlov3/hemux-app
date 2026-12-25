// Package cli is hemux's command dispatcher: one flag.FlagSet per subcommand, no framework.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"
)

const Version = "v2.0.0-dev"

// Context is what a subcommand gets: its own args and the output streams.
type Context struct {
	Args           []string
	Stdout, Stderr io.Writer
}

type command struct {
	usage string // arguments, two spaces, one-line summary
	run   func(Context) int
}

var commands = map[string]command{}

// Register adds a subcommand; called from init() in each command's file.
func Register(name, usage string, run func(Context) int) { commands[name] = command{usage, run} }

func isHelp(arg string) bool { return arg == "-h" || arg == "--help" || arg == "-help" }

// Execute runs hemux with args (without the program name) and returns the exit code.
func Execute(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || isHelp(args[0]) || args[0] == "help" {
		usage(stdout)
		return 0
	}
	if args[0] == "--version" || args[0] == "version" {
		fmt.Fprintln(stdout, "hemux "+Version)
		return 0
	}
	cmd, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "hemux: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
	return cmd.run(Context{Args: args[1:], Stdout: stdout, Stderr: stderr})
}

func usage(w io.Writer) {
	fmt.Fprint(w, "usage: hemux <command> [args]\n\n")
	for _, n := range slices.Sorted(maps.Keys(commands)) {
		fmt.Fprintf(w, "  %s %s\n", n, commands[n].usage)
	}
	fmt.Fprint(w, "\n  hemux --version\n")
}

// parse parses c.Args and allows at most maxArgs positionals. When done is true, return code right away.
// Flags after a positional are an error: flag stops there, and ignoring them silently would mislead.
func parse(c Context, fs *flag.FlagSet, usage string, maxArgs int) (code int, done bool) {
	w := c.Stderr
	if slices.ContainsFunc(c.Args, isHelp) {
		w = c.Stdout
	}
	fs.SetOutput(w)
	fs.Usage = func() { fmt.Fprintln(w, "usage: "+usage); fs.PrintDefaults() }
	switch err := fs.Parse(c.Args); {
	case errors.Is(err, flag.ErrHelp):
		return 0, true
	case err != nil:
		return 2, true
	case fs.NArg() > maxArgs:
		fs.Usage()
		return 2, true
	}
	return 0, false
}
