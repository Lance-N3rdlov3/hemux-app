package shellcompat

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Lance-N3rdlov3/hemux-app/legacy"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestResolvePrecedence(t *testing.T) {
	h := "/h"
	cases := []struct {
		env  map[string]string
		base string
		rc   string
	}{
		{map[string]string{"ZSH_CUSTOM": "/omz", "ZDOTDIR": "/zd", "XDG_CONFIG_HOME": "/x"}, "/omz", "/zd/.zshrc"},
		{map[string]string{"ZDOTDIR": "/zd", "XDG_CONFIG_HOME": "/x"}, "/zd", "/zd/.zshrc"},
		{map[string]string{"XDG_CONFIG_HOME": "/x"}, "/x/zsh", "/h/.zshrc"},
		{map[string]string{}, "/h/.config/zsh", "/h/.zshrc"},
	}
	for _, c := range cases {
		p := Resolve(envOf(c.env), h)
		if p.ZshBase != c.base || p.RCFile != c.rc {
			t.Errorf("%v: got base %q rc %q", c.env, p.ZshBase, p.RCFile)
		}
		if p.PluginFile != filepath.Join(c.base, "plugins/hermes-tmux/hermes-tmux.plugin.zsh") {
			t.Errorf("plugin file %q", p.PluginFile)
		}
	}
	if p := Resolve(envOf(map[string]string{"XDG_DATA_HOME": "/d"}), h); p.ManFile != "/d/man/man1/hermes-tmux.1" {
		t.Errorf("man file %q", p.ManFile)
	}
}

func tempPaths(t *testing.T) Paths {
	h := t.TempDir()
	return Resolve(envOf(map[string]string{}), h)
}

func count(t *testing.T, file, s string) int {
	b, _ := os.ReadFile(file)
	return strings.Count(string(b), s)
}

func TestInstallIdempotent(t *testing.T) {
	p := tempPaths(t)
	for range 2 {
		if err := Install(p); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, p.RCFile, LoaderBegin); n != 1 {
		t.Fatalf("loader block %d times", n)
	}
	b, _ := os.ReadFile(p.PluginFile)
	if !bytes.Equal(b, legacy.Plugin()) {
		t.Fatal("plugin bytes differ from embedded copy")
	}
	if installed, upToDate := Status(p); !installed || !upToDate {
		t.Fatalf("status %v %v", installed, upToDate)
	}
}

func TestInstallOverV01(t *testing.T) {
	p := tempPaths(t)
	old := "export FOO=1\n\n" + loaderBlock + "\n# >>> hermes-tmux aliases >>>\nalias hw='hermes-watch'\n# <<< hermes-tmux aliases <<<\n"
	if err := os.WriteFile(p.RCFile, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Install(p); err != nil {
		t.Fatal(err)
	}
	if n := count(t, p.RCFile, LoaderBegin); n != 1 {
		t.Fatalf("loader block %d times", n)
	}
	if n := count(t, p.RCFile, "export FOO=1"); n != 1 {
		t.Fatal("user rc content lost")
	}
}

func TestInstallLeavesSymlinkedDevCheckout(t *testing.T) {
	p := tempPaths(t)
	dev := t.TempDir()
	devFile := filepath.Join(dev, "hermes-tmux.plugin.zsh")
	os.WriteFile(devFile, []byte("# dev copy\n"), 0o644)
	os.MkdirAll(filepath.Dir(filepath.Dir(p.PluginFile)), 0o755)
	if err := os.Symlink(dev, filepath.Dir(p.PluginFile)); err != nil {
		t.Fatal(err)
	}
	if err := Install(p); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(devFile); string(b) != "# dev copy\n" {
		t.Fatal("install overwrote a symlinked dev checkout")
	}
}

func TestUninstallRemovesBlocks(t *testing.T) {
	p := tempPaths(t)
	if err := Install(p); err != nil {
		t.Fatal(err)
	}
	rc, _ := os.ReadFile(p.RCFile)
	os.WriteFile(p.RCFile, append(rc, []byte("\n# >>> hermes-tmux aliases >>>\nalias hw=x\n# <<< hermes-tmux aliases <<<\nexport KEEP=1\n")...), 0o644)
	if err := Uninstall(p); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p.RCFile)
	s := string(b)
	if strings.Contains(s, "hermes-tmux") || !strings.Contains(s, "export KEEP=1") {
		t.Fatalf("rc after uninstall:\n%s", s)
	}
	for _, f := range []string{p.PluginFile, p.ManFile} {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Fatalf("%s still exists", f)
		}
	}
}

// Oh My Zsh / plugin-manager installs don't name the plugin file in .zshrc, and OMZ doesn't export ZSH_CUSTOM.
func TestPresentDetectsOtherInstalls(t *testing.T) {
	p := tempPaths(t)
	if Present(p) {
		t.Fatal("fresh home reported as installed")
	}
	os.WriteFile(p.RCFile, []byte("plugins=(git hermes-tmux)\nsource $ZSH/oh-my-zsh.sh\n"), 0o644)
	if !Present(p) {
		t.Fatal("plugins=(hermes-tmux) not detected")
	}
	if err := Install(p); err != nil {
		t.Fatal(err)
	}
	if n := count(t, p.RCFile, LoaderBegin); n != 0 {
		t.Fatal("added a second loader for an oh-my-zsh user")
	}

	q := tempPaths(t)
	os.MkdirAll(q.OMZPlugin, 0o755)
	if !Present(q) {
		t.Fatal("oh-my-zsh custom plugin dir not detected")
	}
}

func TestUninstallKeepsRCWithUnclosedBlock(t *testing.T) {
	p := tempPaths(t)
	orig := "export A=1\n" + LoaderBegin + "\nsource x\nexport B=2\n"
	os.WriteFile(p.RCFile, []byte(orig), 0o644)
	if err := Uninstall(p); err == nil {
		t.Fatal("expected an error for a block with no end marker")
	}
	if b, _ := os.ReadFile(p.RCFile); string(b) != orig {
		t.Fatalf("rc changed:\n%s", b)
	}
}

func TestInstallSkipsSymlinkedPluginFile(t *testing.T) {
	p := tempPaths(t)
	dev := filepath.Join(t.TempDir(), "checkout.zsh")
	os.WriteFile(dev, []byte("# dev\n"), 0o644)
	os.MkdirAll(filepath.Dir(p.PluginFile), 0o755)
	os.Symlink(dev, p.PluginFile)
	if err := Install(p); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dev); string(b) != "# dev\n" {
		t.Fatal("install wrote through a symlinked plugin file")
	}
}

func TestUninstallOptsOutUntilInstall(t *testing.T) {
	p := tempPaths(t)
	if OptedOut(p) {
		t.Fatal("fresh home opted out")
	}
	if err := Uninstall(p); err != nil || !OptedOut(p) {
		t.Fatalf("not opted out after uninstall: %v", err)
	}
	if err := Install(p); err != nil || OptedOut(p) {
		t.Fatalf("still opted out after install: %v", err)
	}
}
