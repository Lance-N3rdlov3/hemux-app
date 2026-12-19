package legacy

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

//go:embed SOURCE_SHA256
var recorded string

func TestEmbeddedMatchesSourceSha(t *testing.T) {
	sum := sha256.Sum256(Plugin())
	if got, want := hex.EncodeToString(sum[:]), strings.Fields(recorded)[0]; got != want {
		t.Fatalf("embedded plugin sha256 %s, recorded %s", got, want)
	}
	if len(Manpage()) == 0 {
		t.Fatal("manpage not embedded")
	}
}

func TestPluginSyntax(t *testing.T) {
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh not installed")
	}
	f := filepath.Join(t.TempDir(), "p.zsh")
	if err := os.WriteFile(f, Plugin(), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("zsh", "-n", f).CombinedOutput(); err != nil {
		t.Fatalf("zsh -n: %v\n%s", err, out)
	}
}
