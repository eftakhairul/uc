//go:build !windows

package executor

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The cd-capture prelude must only appear when the shell integration set
// UC_CD_FILE; otherwise argv is byte-identical to the plain invocation.
// setCDFile simulates uc starting with CDFileEnv=v (main's ClaimCDFile).
func setCDFile(t *testing.T, v string) {
	t.Helper()
	t.Setenv(CDFileEnv, v)
	ClaimCDFile()
	t.Cleanup(func() { cdFile = "" })
}

func TestPrepareBashCDPreludeOnlyWhenEnvSet(t *testing.T) {
	setCDFile(t, "")
	p, err := PrepareAlias("cd /tmp", "c", nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.Argv[2] != `cd /tmp "$@"` {
		t.Errorf("unset: script = %q, want unchanged", p.Argv[2])
	}

	setCDFile(t, "/some/file")
	p, err = PrepareAlias("cd /tmp", "c", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := cdPrelude + "\n" + `cd /tmp "$@"`
	if p.Argv[2] != want {
		t.Errorf("set: script = %q, want %q", p.Argv[2], want)
	}
	if strings.Contains(p.Argv[2], "/some/file") {
		t.Error("the cd file path must never be spliced into script text")
	}

	p, err = PrepareFunction("echo $1", "f", []string{"x"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.Argv, "|") != "bash|-c|"+cdPrelude+"\necho $1|uc:f|x" {
		t.Errorf("function argv = %q", p.Argv)
	}
}

// Script plans never get the prelude (they aren't bash -c plans).
func TestPrepareScriptIgnoresCDFile(t *testing.T) {
	dir := t.TempDir()
	stubInterpreter(t, dir, "bash")
	t.Setenv("PATH", dir)
	setCDFile(t, "/some/file")
	p, err := Prepare("/x/deploy.sh", []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.Argv, " ") != "bash /x/deploy.sh a" {
		t.Errorf("argv = %q", p.Argv)
	}
}

// runPlan runs a plan's argv as a child (instead of exec'ing) in dir with
// UC_CD_FILE pointing at a fresh file, returning the file content, the
// combined output and the exit code.
func runPlan(t *testing.T, mk func() (*Plan, error), dir string) (cdFile, out string, code int) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "cd")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	setCDFile(t, file)
	p, err := mk()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(p.Bin, p.Argv[1:]...)
	cmd.Env = append(os.Environ(), CDFileEnv+"="+file) // as Exec restores it
	cmd.Dir = dir
	b, err := cmd.CombinedOutput()
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(got), string(b), code
}

func realpath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCDCaptureRuns(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed")
	}
	start := realpath(t, t.TempDir())
	target := realpath(t, t.TempDir())
	if err := os.Mkdir(filepath.Join(target, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		mk       func() (*Plan, error)
		wantDir  string
		wantCode int
	}{
		{"alias cd", func() (*Plan, error) { return PrepareAlias("cd "+target, "a", nil) }, target, 0},
		{"alias cd with args", func() (*Plan, error) { return PrepareAlias("cd", "a", []string{target}) }, target, 0},
		{"alias trailing comment", func() (*Plan, error) { return PrepareAlias("cd "+target+" # go there", "a", nil) }, target, 0},
		{"alias no cd", func() (*Plan, error) { return PrepareAlias("true", "a", nil) }, start, 0},
		{"function cd or exit", func() (*Plan, error) {
			return PrepareFunction("cd "+target+"/sub || exit 1\ntrue", "f", nil)
		}, target + "/sub", 0},
		{"function cd fails", func() (*Plan, error) {
			return PrepareFunction("cd "+target+"/missing 2>/dev/null || exit 1", "f", nil)
		}, start, 1},
		{"function exit 3 after cd", func() (*Plan, error) {
			return PrepareFunction("cd "+target+"\nexit 3", "f", nil)
		}, target, 3},
		{"function uses args", func() (*Plan, error) {
			return PrepareFunction(`cd "$1"`, "f", []string{target})
		}, target, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, out, code := runPlan(t, tc.mk, start)
			if code != tc.wantCode {
				t.Errorf("exit = %d, want %d (output %q)", code, tc.wantCode, out)
			}
			if got != tc.wantDir {
				t.Errorf("cd file = %q, want %q (output %q)", got, tc.wantDir, out)
			}
		})
	}
}

// A nested uc call inside the alias must not see UC_CD_FILE, or it would
// overwrite the outer capture.
func TestCDCaptureHidesEnvFromUserCommand(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed")
	}
	start := realpath(t, t.TempDir())
	_, out, code := runPlan(t, func() (*Plan, error) {
		return PrepareAlias(`echo "[${UC_CD_FILE-unset}]"`, "a", nil)
	}, start)
	if code != 0 || strings.TrimSpace(out) != "[unset]" {
		t.Errorf("output = %q (exit %d), want [unset]", out, code)
	}
}

// ClaimCDFile takes UC_CD_FILE out of the environment (so children uc
// waits on, like the alias-edit editor, never see it), and Exec restores it
// only for alias/function plans, so a script (or `uc edit`'s editor) that
// runs `uc <alias>` internally can't move the caller's shell.
func TestExecDropsCDFileForNonBashPlans(t *testing.T) {
	var seen string
	var seenSet bool
	orig := execFn
	execFn = func(string, []string) error {
		seen, seenSet = os.LookupEnv(CDFileEnv)
		return errors.New("stub")
	}
	t.Cleanup(func() { execFn = orig })

	dir := t.TempDir()
	stubInterpreter(t, dir, "bash")
	t.Setenv("PATH", dir)

	setCDFile(t, "/f")
	if v, ok := os.LookupEnv(CDFileEnv); ok {
		t.Errorf("after ClaimCDFile, env still has %s=%q", CDFileEnv, v)
	}
	p, err := Prepare("/x/deploy.sh", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = p.Exec()
	if seenSet {
		t.Errorf("script exec saw %s=%q, want it unset", CDFileEnv, seen)
	}

	_ = ExecReplace([]string{"bash"})
	if seenSet {
		t.Errorf("ExecReplace saw %s=%q, want it unset", CDFileEnv, seen)
	}

	p, err = PrepareAlias("cd /tmp", "a", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = p.Exec()
	if !seenSet || seen != "/f" {
		t.Errorf("alias exec saw %s=%q (set=%v), want /f for the prelude to read", CDFileEnv, seen, seenSet)
	}
}

// An exported SHELLOPTS with noclobber reaches the bash -c child; the
// trap must still overwrite the (already created) cd file.
func TestCDCaptureSurvivesNoclobber(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not installed")
	}
	start := realpath(t, t.TempDir())
	target := realpath(t, t.TempDir())
	t.Setenv("SHELLOPTS", "noclobber")
	got, out, code := runPlan(t, func() (*Plan, error) { return PrepareAlias("cd "+target, "a", nil) }, start)
	if code != 0 || got != target {
		t.Errorf("cd file = %q (exit %d, output %q), want %q", got, code, out, target)
	}
}
