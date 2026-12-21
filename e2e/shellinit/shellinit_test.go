//go:build !windows

// Package shellinit tests the shell integration emitted by
// `uc completion bash|zsh` against real local shells: a freshly built uc
// binary, a sandboxed $HOME/$UC_HOME/$XDG_CONFIG_HOME, and `bash -c` /
// `zsh -f -c` sessions that eval the integration and then run uc through
// the wrapper. Runs under plain `go test` (no Docker); each shell's tests
// skip if that shell isn't installed.
package shellinit

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var ucBin string

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	dir, err := os.MkdirTemp("", "uc-shellinit-bin")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	ucBin = filepath.Join(dir, "uc")
	out, err := exec.Command("go", "build", "-o", ucBin, "github.com/eftakhairul/uc/cmd/uc").CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "build uc: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

// env is an isolated uc installation plus a target directory for the
// aliases to cd into.
type env struct {
	vars   []string
	root   string // resolved (symlink-free) sandbox root
	start  string // where each shell session starts
	target string // where `uc codes` should take it
}

func sandbox(t *testing.T) *env {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := &env{root: root, start: filepath.Join(root, "start"), target: filepath.Join(root, "target dir")}
	for _, d := range []string{e.start, e.target} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e.vars = []string{
		"HOME=" + root,
		"UC_HOME=" + filepath.Join(root, "uc-home"),
		"XDG_CONFIG_HOME=" + filepath.Join(root, "config"),
		"TMPDIR=" + root,
		"PATH=" + filepath.Dir(ucBin) + ":/usr/bin:/bin:/usr/sbin:/sbin",
		"TERM=dumb",
	}
	return e
}

// uc runs the binary directly (no wrapper) to register entries.
func (e *env) uc(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command(ucBin, args...)
	cmd.Env = e.vars
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("uc %q: %v\n%s", args, err, out)
	}
}

func (e *env) write(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(e.root, name)
	if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// shells maps each shell under test to the argv prefix for running a
// command string in a clean, non-interactive session.
var shells = map[string][]string{
	"bash": {"bash", "--norc", "--noprofile", "-c"},
	"zsh":  {"zsh", "-f", "-c"},
}

// session evals the shell integration, cds to e.start, runs body, and
// returns combined output.
func (e *env) session(t *testing.T, shell, body string) string {
	t.Helper()
	argv := shells[shell]
	if _, err := exec.LookPath(argv[0]); err != nil {
		t.Skipf("%s not installed", argv[0])
	}
	script := fmt.Sprintf("eval \"$(uc completion %s)\"\ncd %q || exit 99\n%s", shell, e.start, body)
	cmd := exec.Command(argv[0], append(argv[1:], script)...)
	cmd.Env = e.vars
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s session failed: %v\nscript:\n%s\noutput:\n%s", shell, err, script, out)
	}
	return string(out)
}

// field returns the value of the "key=value" line in out.
func field(t *testing.T, out, key string) string {
	t.Helper()
	for line := range strings.SplitSeq(out, "\n") {
		if v, ok := strings.CutPrefix(line, key+"="); ok {
			return v
		}
	}
	t.Fatalf("no %s= line in output:\n%s", key, out)
	return ""
}

func forEachShell(t *testing.T, fn func(t *testing.T, shell string)) {
	for _, shell := range []string{"bash", "zsh"} {
		t.Run(shell, func(t *testing.T) { fn(t, shell) })
	}
}

// The reported bug: `uc alias add codes "cd ..."; uc codes` left the
// shell where it was.
func TestAliasCDMovesShell(t *testing.T) {
	forEachShell(t, func(t *testing.T, shell string) {
		e := sandbox(t)
		e.uc(t, "alias", "add", "codes", fmt.Sprintf("cd %q", e.target))
		out := e.session(t, shell, "uc codes\necho \"rc=$?\"\necho \"pwd=$(pwd -P)\"\necho \"old=$OLDPWD\"")
		if got := field(t, out, "pwd"); got != e.target {
			t.Errorf("pwd = %q, want %q\n%s", got, e.target, out)
		}
		if got := field(t, out, "rc"); got != "0" {
			t.Errorf("rc = %s, want 0", got)
		}
		if got := field(t, out, "old"); got != e.start {
			t.Errorf("OLDPWD = %q, want %q (so `cd -` returns)", got, e.start)
		}
	})
}

// A function that cds then exits nonzero moves the shell and keeps the
// exit status; one that doesn't cd leaves the shell alone.
func TestFunctionCDAndExitStatus(t *testing.T) {
	forEachShell(t, func(t *testing.T, shell string) {
		e := sandbox(t)
		e.uc(t, "function", "add", "goto", `cd "$1" || exit 1`+"\nexit 7")
		e.uc(t, "function", "add", "stay", "exit 4")
		out := e.session(t, shell, fmt.Sprintf("uc goto %q\necho \"rc1=$?\"\necho \"pwd1=$(pwd -P)\"\ncd %q\nuc stay\necho \"rc2=$?\"\necho \"pwd2=$(pwd -P)\"", e.target, e.start))
		if got := field(t, out, "pwd1"); got != e.target {
			t.Errorf("pwd1 = %q, want %q\n%s", got, e.target, out)
		}
		if got := field(t, out, "rc1"); got != "7" {
			t.Errorf("rc1 = %s, want 7", got)
		}
		if got := field(t, out, "pwd2"); got != e.start {
			t.Errorf("pwd2 = %q, want %q", got, e.start)
		}
		if got := field(t, out, "rc2"); got != "4" {
			t.Errorf("rc2 = %s, want 4", got)
		}
	})
}

// Scripts run in a child process, like real scripts: their cd never
// moves the shell — not directly, and not via an inner `uc <alias>`.
func TestScriptsDoNotMoveShell(t *testing.T) {
	forEachShell(t, func(t *testing.T, shell string) {
		e := sandbox(t)
		e.uc(t, "alias", "add", "codes", fmt.Sprintf("cd %q", e.target))
		e.uc(t, "add", e.write(t, "cdscript.sh", fmt.Sprintf("#!/usr/bin/env bash\ncd %q\nexit 5\n", e.target)), "cdscript")
		e.uc(t, "add", e.write(t, "nested.sh", "#!/usr/bin/env bash\nuc codes\necho \"inner=$?\"\n"), "nested")
		out := e.session(t, shell, "uc cdscript\necho \"rc1=$?\"\necho \"pwd1=$(pwd -P)\"\nuc nested\necho \"rc2=$?\"\necho \"pwd2=$(pwd -P)\"")
		for _, k := range []string{"pwd1", "pwd2"} {
			if got := field(t, out, k); got != e.start {
				t.Errorf("%s = %q, want unchanged %q\n%s", k, got, e.start, out)
			}
		}
		if got := field(t, out, "rc1"); got != "5" {
			t.Errorf("rc1 = %s, want 5", got)
		}
		if got := field(t, out, "rc2"); got != "0" {
			t.Errorf("rc2 = %s, want 0", got)
		}
		if got := field(t, out, "inner"); got != "0" {
			t.Errorf("inner uc codes rc = %s, want 0", got)
		}
	})
}

// The wrapper cleans up its temp file and passes non-run commands
// through untouched.
func TestWrapperCleansUpAndPassesThrough(t *testing.T) {
	forEachShell(t, func(t *testing.T, shell string) {
		e := sandbox(t)
		e.uc(t, "alias", "add", "codes", fmt.Sprintf("cd %q", e.target))
		out := e.session(t, shell, "uc nosuchthing >/dev/null 2>&1\necho \"rc=$?\"\nuc which codes\nuc codes\nls \"$TMPDIR\" | grep -c uc-cd. ; true")
		if got := field(t, out, "rc"); got != "127" {
			t.Errorf("unknown name rc = %s, want 127\n%s", got, out)
		}
		if !strings.Contains(out, "alias") {
			t.Errorf("`uc which codes` output missing through the wrapper:\n%s", out)
		}
		if !strings.HasSuffix(strings.TrimSpace(out), "0") {
			t.Errorf("temp cd files left behind in TMPDIR:\n%s", out)
		}
	})
}

// Tab completion still works and bypasses the wrapper.
func TestCompletionStillRegistered(t *testing.T) {
	t.Run("bash", func(t *testing.T) {
		e := sandbox(t)
		e.uc(t, "alias", "add", "codes", "cd /")
		out := e.session(t, "bash", "complete -p uc\nCOMP_WORDS=(uc cod); COMP_CWORD=1; _uc_complete; echo \"reply=${COMPREPLY[*]}\"\necho \"type=$(type -t uc)\"")
		if !strings.Contains(out, "complete -F _uc_complete uc") {
			t.Errorf("completion not registered:\n%s", out)
		}
		if got := field(t, out, "reply"); got != "codes" {
			t.Errorf("COMPREPLY = %q, want codes", got)
		}
		if got := field(t, out, "type"); got != "function" {
			t.Errorf("type uc = %q, want function", got)
		}
	})
	t.Run("zsh with compinit", func(t *testing.T) {
		e := sandbox(t)
		e.uc(t, "alias", "add", "codes", fmt.Sprintf("cd %q", e.target))
		if _, err := exec.LookPath("zsh"); err != nil {
			t.Skip("zsh not installed")
		}
		// compinit must run before the eval for compdef to exist.
		cmd := exec.Command("zsh", "-f", "-c", fmt.Sprintf("autoload -Uz compinit && compinit -u -D\neval \"$(uc completion zsh)\"\necho \"comp=${_comps[uc]}\"\ncd %q\nuc codes\necho \"pwd=$(pwd -P)\"", e.start))
		cmd.Env = e.vars
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("zsh: %v\n%s", err, b)
		}
		if got := field(t, string(b), "comp"); got != "_uc_complete" {
			t.Errorf("_comps[uc] = %q, want _uc_complete\n%s", got, b)
		}
		if got := field(t, string(b), "pwd"); got != e.target {
			t.Errorf("pwd = %q, want %q", got, e.target)
		}
	})
	t.Run("zsh without compinit", func(t *testing.T) {
		// compdef is missing, so registration fails — the wrapper must
		// still be defined and work.
		e := sandbox(t)
		e.uc(t, "alias", "add", "codes", fmt.Sprintf("cd %q", e.target))
		out := e.session(t, "zsh", "echo \"type=$(whence -w uc)\"\nuc codes\necho \"pwd=$(pwd -P)\"")
		if got := field(t, out, "type"); got != "uc: function" {
			t.Errorf("whence -w uc = %q, want function", got)
		}
		if got := field(t, out, "pwd"); got != e.target {
			t.Errorf("pwd = %q, want %q", got, e.target)
		}
	})
}

// Children uc runs and waits for — the editor in `uc alias edit` /
// `uc function edit`, git in `uc sync` — must not inherit UC_CD_FILE:
// an inner `uc <alias>` there would move the caller's shell.
func TestEditorChildDoesNotMoveShell(t *testing.T) {
	forEachShell(t, func(t *testing.T, shell string) {
		e := sandbox(t)
		e.uc(t, "alias", "add", "codes", fmt.Sprintf("cd %q", e.target))
		e.uc(t, "function", "add", "fn", "true")
		ed := e.write(t, "editor.sh", "#!/bin/sh\nuc codes\necho \"edcd=${UC_CD_FILE-unset}\"\nexit 1\n")
		out := e.session(t, shell, fmt.Sprintf("EDITOR=%q uc alias edit codes\nEDITOR=%q uc function edit fn\necho \"pwd=$(pwd -P)\"", ed, ed))
		if got := field(t, out, "pwd"); got != e.start {
			t.Errorf("pwd = %q, want unchanged %q\n%s", got, e.start, out)
		}
		if got := field(t, out, "edcd"); got != "unset" {
			t.Errorf("editor saw UC_CD_FILE=%q, want unset\n%s", got, out)
		}
	})
}
