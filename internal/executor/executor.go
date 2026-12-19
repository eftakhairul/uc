// Package executor runs resolved scripts via process replacement
// (syscall.Exec) so the invoked script inherits the terminal exactly as if
// it had been run directly (architecture §3.3). Windows has no process
// replacement — there, exec1 falls back to spawning the child with inherited
// stdio and mirroring its exit code (see exec_windows.go).
//
// Running is split in two: Prepare* resolves the interpreter or bash and
// builds argv, and Plan.Exec hands over. Callers record history between the
// two, so a run that could never start isn't recorded.
package executor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// interpreters maps a script extension to the interpreter binaries that
// can run it, tried in order on $PATH at runtime (architecture §3.3).
// Multiple candidates exist where installations disagree on the binary
// name: python.org and Microsoft Store installs expose "python", while
// unix distributions expose "python3".
var interpreters = map[string][]string{
	".sh": {"bash"},
	".py": {"python3", "python"},
	".js": {"node"},
	".rb": {"ruby"},
	".pl": {"perl"},
}

// lookupInterpreter returns the resolved binary path and the argv[0] name
// for ext, trying each candidate on $PATH in order, and whether ext has a
// registered interpreter at all.
func lookupInterpreter(ext string) (bin, name string, err error) {
	candidates, ok := interpreters[ext]
	if !ok {
		return "", "", errNoInterpreter
	}
	for _, c := range candidates {
		if found, lookErr := exec.LookPath(c); lookErr == nil {
			return found, c, nil
		}
	}
	return "", "", fmt.Errorf("%s not found on PATH", strings.Join(candidates, " or "))
}

// errNoInterpreter signals that an extension has no registered
// interpreter, so the script must be executed directly via its shebang.
var errNoInterpreter = errors.New("no interpreter registered for extension")

// CDFileEnv names the env var the shell integration (the uc() wrapper
// emitted by `uc completion bash|zsh|fish`) sets to a fresh temp file
// before running uc. An alias or function writes its final working
// directory there on exit, and the wrapper cd's the interactive shell to
// it — so `cd` in an alias/function moves the caller, as a real shell
// alias/function would. Scripts never do: like a real script, they run in
// a child process whose cwd is its own.
const CDFileEnv = "UC_CD_FILE"

// cdPrelude is prepended (not appended) to alias/function bash text when
// CDFileEnv is set, so trailing comments, operators and heredocs in the
// user's text can't swallow it, and the EXIT trap still fires on `exit N`
// and keeps the user's exit status. The path is read from the environment
// at run time, never spliced into the script, and CDFileEnv is unset
// before the user's text runs so a nested `uc <alias>` can't overwrite the
// capture. A user `trap ... EXIT` replaces this one (no cd capture then).
// `>|` so an exported SHELLOPTS with noclobber can't block overwriting
// the file the wrapper already created.
const cdPrelude = `__uc_cd_file=$UC_CD_FILE; unset UC_CD_FILE; trap 'printf "%s" "$PWD" >| "$__uc_cd_file"' EXIT`

// cdFile is CDFileEnv's value as uc was started with, set by ClaimCDFile.
var cdFile string

// ClaimCDFile moves CDFileEnv out of the environment into cdFile. main
// calls it first thing, so nothing uc spawns and waits for (the editor in
// `uc alias edit`, git in `uc sync`) or execs other than an alias/function
// plan (scripts, `uc edit`'s $EDITOR) inherits it — an inner
// `uc <alias>` there would otherwise move the caller's shell. Only an
// alias/function plan's Exec puts it back, for its bash prelude to read.
func ClaimCDFile() {
	cdFile = os.Getenv(CDFileEnv)
	_ = os.Unsetenv(CDFileEnv)
}

// execFn is exec1, swappable in tests (exec1 replaces the test process).
var execFn = exec1

// Plan is a ready-to-exec invocation.
type Plan struct {
	Bin  string   // resolved binary
	Argv []string // argv, argv[0] included
	// Path is the script file for a script plan ("" for alias/function),
	// used to explain exec failures in terms of the file the user owns.
	Path string
	// keepCDFile is set on alias/function plans, whose bash prelude
	// consumes CDFileEnv; Exec restores it (see ClaimCDFile) only for them.
	keepCDFile bool
}

// Prepare resolves how to run the script at path: via its interpreter for
// known extensions, or directly for extensionless scripts (which must have
// their own shebang and exec bit).
func Prepare(path string, args []string) (*Plan, error) {
	bin, interp, err := lookupInterpreter(filepath.Ext(path))
	switch {
	case err == nil:
		return &Plan{Bin: bin, Argv: append([]string{interp, path}, args...), Path: path}, nil
	case errors.Is(err, errNoInterpreter):
		found, lookErr := exec.LookPath(path)
		if lookErr != nil {
			return nil, notExecutable(path)
		}
		return &Plan{Bin: found, Argv: append([]string{path}, args...), Path: path}, nil
	default:
		return nil, fmt.Errorf("cannot run '%s': %v", filepath.Base(path), err)
	}
}

func notExecutable(path string) error {
	return fmt.Errorf("cannot run '%s': it is not executable — run chmod +x on it, or add it again", path)
}

func noShebang(path string) error {
	return fmt.Errorf("cannot run '%s': it has no shebang line (for example #!/usr/bin/env bash)", path)
}

// PrepareFunction builds a bash invocation of body, placing "uc:<name>" as
// bash's $0 so user args land at $1/$2/$@ as expected (architecture §3.2c)
// — bash -c treats its next argument as $0, not $1.
func PrepareFunction(body, name string, args []string) (*Plan, error) {
	return prepareBash(body, body, name, args)
}

// PrepareAlias builds a bash invocation of command with the user's
// invocation args appended at the end via "$@" — the same behavior as
// bash's own alias expansion (e.g. `alias gs='git status'` then `gs -s`
// runs `git status -s`), so unlike a function body, command doesn't need
// to reference $1/$@ itself (architecture §3.2b).
func PrepareAlias(command, name string, args []string) (*Plan, error) {
	return prepareBash(command, command+` "$@"`, name, args)
}

// prepareBash refuses blank text: an empty alias plus the appended "$@"
// would run the user's arguments as a command.
func prepareBash(text, script, name string, args []string) (*Plan, error) {
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("'%s' has an empty command — fix it with 'uc edit %s'", name, name)
	}
	bin, err := exec.LookPath("bash")
	if err != nil {
		return nil, fmt.Errorf("cannot run '%s': bash not found on PATH", name)
	}
	if cdFile != "" {
		script = cdPrelude + "\n" + script
	}
	return &Plan{Bin: bin, Argv: append([]string{"bash", "-c", script, "uc:" + name}, args...), keepCDFile: true}, nil
}

// Exec replaces the current process with the plan. It does not return on
// success.
func (p *Plan) Exec() error {
	if p.keepCDFile && cdFile != "" {
		// exec1 passes os.Environ() on both unix and windows.
		_ = os.Setenv(CDFileEnv, cdFile)
	}
	err := execFn(p.Bin, p.Argv)
	if err == nil || p.Path == "" {
		return err
	}
	return explainExecError(p.Path, err)
}

// Run prepares and execs the script at path. It does not return on
// success.
func Run(path string, args []string) error {
	p, err := Prepare(path, args)
	if err != nil {
		return err
	}
	return p.Exec()
}

// RunFunction prepares and execs a function body. It does not return on
// success.
func RunFunction(body, name string, args []string) error {
	p, err := PrepareFunction(body, name, args)
	if err != nil {
		return err
	}
	return p.Exec()
}

// RunAlias prepares and execs an alias command. It does not return on
// success.
func RunAlias(command, name string, args []string) error {
	p, err := PrepareAlias(command, name, args)
	if err != nil {
		return err
	}
	return p.Exec()
}

// ExecReplace replaces the current process image with argv[0], looked up
// on $PATH, passing argv and the inherited environment. Used for commands
// like `uc edit`, which need process replacement but aren't a registered
// script. argv must be non-empty.
func ExecReplace(argv []string) error {
	bin, err := exec.LookPath(argv[0])
	if err != nil {
		return fmt.Errorf("%s not found on PATH", argv[0])
	}
	return execFn(bin, argv)
}
