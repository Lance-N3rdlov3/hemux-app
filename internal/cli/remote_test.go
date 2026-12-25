package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSSHHosts(t *testing.T) {
	f := filepath.Join(t.TempDir(), "config")
	os.WriteFile(f, []byte("Host dev box\n  HostName 10.0.0.1\nhost=pi\nHost *.corp !x ?y\nHost dev\n"), 0o644)
	if got := sshHosts(f); !slices.Equal(got, []string{"dev", "box", "pi"}) {
		t.Fatalf("%q", got)
	}
}

func TestParseTailscale(t *testing.T) {
	got := parseTailscale([]byte(`{"Peer":{"k1":{"DNSName":"web.tail1.ts.net."},"k2":{"DNSName":"db.tail1.ts.net."},"k3":{"DNSName":""}}}`))
	if !slices.Equal(got, []string{"db", "web"}) {
		t.Fatalf("%q", got)
	}
}

func TestRemoteRejectsOptionAsHost(t *testing.T) {
	fails(t, 1, "remote", "--", "-oProxyCommand=touch /tmp/x")
}

// A stand-in ssh runs the remote command locally, as sshd would: through the user's shell.
func TestRemoteOpensDirectory(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(home, "my 'app' $x"), 0o755)
	write := func(name, body string) { os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755) }
	write("ssh", `[ "$1 $2 $3" = "-t -- me@host" ] || exit 9; exec sh -c "$4"`)
	log := filepath.Join(home, "log")
	write("hemux", `echo "$PWD|$*" >> `+log)
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	run(t, "remote", "me@host", "~/my 'app' $x")
	run(t, "remote", "me@host")
	fails(t, 1, "remote", "me@host", "/no/such/dir")
	b, _ := os.ReadFile(log)
	if want := home + "/my 'app' $x|open .\n" + home + "|open .\n"; string(b) != want {
		t.Fatalf("got %q want %q", b, want)
	}
}

func TestRemoteScriptIsValidSh(t *testing.T) {
	if out, err := exec.Command("sh", "-n", "-c", remoteScript("~/a'b")).CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "" {
		t.Fatalf("%v %s", err, out)
	}
}
