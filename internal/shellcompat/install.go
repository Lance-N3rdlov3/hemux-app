// Package shellcompat installs the embedded hermes-tmux zsh plugin, user-scoped, the same way hemux v0.1.0's install.sh did.
package shellcompat

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Lance-N3rdlov3/hemux-app/legacy"
)

const (
	LoaderBegin = "# >>> hermes-tmux loader >>>"
	LoaderEnd   = "# <<< hermes-tmux loader <<<"
)

// loaderBlock is the plugin README's "Method 4" block, verbatim.
const loaderBlock = LoaderBegin + `
_hermes_plugin="${ZSH_CUSTOM:-${ZDOTDIR:-${XDG_CONFIG_HOME:-$HOME/.config}/zsh}}/plugins/hermes-tmux/hermes-tmux.plugin.zsh"
[[ -f "$_hermes_plugin" ]] && source "$_hermes_plugin"
unset _hermes_plugin
` + LoaderEnd + "\n"

// OMZPlugin is where Oh My Zsh users put it; OMZ doesn't export ZSH_CUSTOM, so hemux can't see their setting.
// OptOut is left by Uninstall, so open's silent install doesn't bring back what the user removed.
type Paths struct{ ZshBase, PluginFile, ManFile, RCFile, OMZPlugin, OptOut string }

func or(v, def string) string {
	if v != "" {
		return v
	}
	return def
}

// Resolve follows the plugin's precedence: $ZSH_CUSTOM, $ZDOTDIR, ${XDG_CONFIG_HOME:-~/.config}/zsh.
func Resolve(env func(string) string, home string) Paths {
	base := or(env("ZSH_CUSTOM"), or(env("ZDOTDIR"), filepath.Join(or(env("XDG_CONFIG_HOME"), filepath.Join(home, ".config")), "zsh")))
	return Paths{
		ZshBase:    base,
		PluginFile: filepath.Join(base, "plugins", "hermes-tmux", "hermes-tmux.plugin.zsh"),
		ManFile:    filepath.Join(or(env("XDG_DATA_HOME"), filepath.Join(home, ".local", "share")), "man", "man1", "hermes-tmux.1"),
		RCFile:     filepath.Join(or(env("ZDOTDIR"), home), ".zshrc"),
		OMZPlugin:  filepath.Join(or(env("ZSH"), filepath.Join(home, ".oh-my-zsh")), "custom", "plugins", "hermes-tmux"),
		OptOut:     filepath.Join(or(env("XDG_STATE_HOME"), filepath.Join(home, ".local", "state")), "hemux", "no-shell-plugin"),
	}
}

// Default resolves Paths from the real environment.
func Default() (Paths, error) {
	home, err := os.UserHomeDir()
	return Resolve(os.Getenv, home), err
}

func pluginDirIsSymlink(p Paths) bool {
	fi, err := os.Lstat(filepath.Dir(p.PluginFile))
	return err == nil && fi.Mode()&os.ModeSymlink != 0
}

// write never follows a symlink: a linked file belongs to the user's checkout.
func write(path string, b []byte) error {
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// Install writes the plugin, its manpage and the ~/.zshrc loader block. Idempotent.
// A plugin dir that is a symlink (the README's live-dev install) is left untouched.
func Install(p Paths) error {
	if err := os.Remove(p.OptOut); err != nil && !os.IsNotExist(err) {
		return err
	}
	if !pluginDirIsSymlink(p) {
		dir := filepath.Dir(p.PluginFile)
		if err := write(p.PluginFile, legacy.Plugin()); err != nil {
			return err
		}
		// hsync ships this copy to remote hosts.
		if err := write(filepath.Join(dir, "man", "man1", "hermes-tmux.1"), legacy.Manpage()); err != nil {
			return err
		}
	}
	if err := write(p.ManFile, legacy.Manpage()); err != nil {
		return err
	}
	rc, err := os.ReadFile(p.RCFile)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	// Any mention counts: our loader, plugins=(hermes-tmux), zinit/antidote lines...
	if bytes.Contains(rc, []byte("hermes-tmux")) {
		return nil
	}
	f, err := os.OpenFile(p.RCFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString("\n" + loaderBlock)
	return err
}

// Present reports whether the plugin is installed or loaded any known way; open's silent install skips if so.
func Present(p Paths) bool {
	rc, _ := os.ReadFile(p.RCFile)
	_, errPlugin := os.Stat(p.PluginFile)
	_, errOMZ := os.Stat(p.OMZPlugin)
	return bytes.Contains(rc, []byte("hermes-tmux")) || errPlugin == nil || errOMZ == nil
}

// OptedOut reports whether the user ran `hemux shell uninstall` since the last install.
func OptedOut(p Paths) bool { _, err := os.Stat(p.OptOut); return err == nil }

// Status reports whether the plugin is installed and identical to the embedded copy.
func Status(p Paths) (installed, upToDate bool) {
	b, err := os.ReadFile(p.PluginFile)
	return err == nil, err == nil && bytes.Equal(b, legacy.Plugin())
}

// Uninstall removes the plugin (only the link, if the dir is a symlink), the manpage and hemux's rc blocks.
func Uninstall(p Paths) error {
	if err := write(p.OptOut, []byte("hemux shell uninstall was run; hemux shell install undoes this\n")); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Dir(p.PluginFile)); err != nil {
		return err
	}
	if err := os.Remove(p.ManFile); err != nil && !os.IsNotExist(err) {
		return err
	}
	rc, err := os.ReadFile(p.RCFile)
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	kept, err := dropBlocks(string(rc), "loader", "aliases", "remote helpers")
	if err != nil {
		return fmt.Errorf("%s left unchanged: %w", p.RCFile, err)
	}
	return replaceFile(p.RCFile, []byte(kept))
}

// replaceFile swaps in new content atomically, writing to the link target if path is a symlink (e.g. stow).
func replaceFile(path string, b []byte) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".zshrc.hemux-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), fi.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func dropBlocks(s string, names ...string) (string, error) {
	var out []string
	skip := ""
	for _, line := range strings.SplitAfter(s, "\n") {
		t := strings.TrimSpace(line)
		if skip == "" {
			for _, n := range names {
				if t == "# >>> hermes-tmux "+n+" >>>" {
					skip = "# <<< hermes-tmux " + n + " <<<"
				}
			}
			if skip == "" {
				out = append(out, line)
			}
		} else if t == skip {
			skip = ""
		}
	}
	if skip != "" {
		return "", fmt.Errorf("no %q line closes its block", skip)
	}
	return strings.Join(out, ""), nil
}
