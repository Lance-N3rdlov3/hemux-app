package cli

import (
	"fmt"

	"github.com/Lance-N3rdlov3/hemux-app/internal/shellcompat"
)

func init() {
	Register("shell", "<install|uninstall|status>  manage the hw/hssh/hd/hk/hsync zsh commands", runShell)
}

func runShell(c Context) int {
	if len(c.Args) == 1 && isHelp(c.Args[0]) {
		fmt.Fprintln(c.Stdout, "usage: hemux shell <install|uninstall|status>")
		return 0
	}
	p, err := shellcompat.Default()
	if err != nil {
		fmt.Fprintln(c.Stderr, "hemux shell:", err)
		return 1
	}
	if len(c.Args) != 1 {
		fmt.Fprintln(c.Stderr, "usage: hemux shell <install|uninstall|status>")
		return 2
	}
	switch c.Args[0] {
	case "install":
		err = shellcompat.Install(p)
	case "uninstall":
		err = shellcompat.Uninstall(p)
	case "status":
		installed, upToDate := shellcompat.Status(p)
		fmt.Fprintf(c.Stdout, "plugin: %s\ninstalled: %v\nup to date: %v\n", p.PluginFile, installed, upToDate)
	default:
		fmt.Fprintln(c.Stderr, "usage: hemux shell <install|uninstall|status>")
		return 2
	}
	if err != nil {
		fmt.Fprintln(c.Stderr, "hemux shell:", err)
		return 1
	}
	return 0
}
