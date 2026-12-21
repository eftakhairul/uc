// Package completion implements `uc completion <shell>` (emitting thin
// shell scripts) and the ranked-candidate logic behind `uc __complete`
// (architecture §9.1).
package completion

import (
	"fmt"
	"strings"
	"time"

	"github.com/eftakhairul/uc/internal/history"
	"github.com/eftakhairul/uc/internal/ranker"
	"github.com/eftakhairul/uc/internal/registry"
	"github.com/eftakhairul/uc/internal/reserved"
)

// Pair is a completion candidate together with its description, for shells
// whose completion menu renders one.
type Pair struct {
	Name string
	Desc string
}

// Candidates returns registered script/alias/function names + non-hidden
// reserved subcommand names, filtered to those with the given prefix and
// ranked by frecency descending (then alphabetically), per architecture
// §9.1.
func Candidates(reg *registry.Registry, entries []history.Entry, weights ranker.Weights, prefix string) ([]string, error) {
	pairs, err := DescribedCandidates(reg, entries, weights, prefix)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(pairs))
	for i, p := range pairs {
		out[i] = p.Name
	}
	return out, nil
}

// DescribedCandidates is Candidates plus each candidate's description, for
// shells whose completion menu renders one (fish). Reserved subcommand names
// carry no description: their help text is multi-line prose, not a one-liner.
func DescribedCandidates(reg *registry.Registry, entries []history.Entry, weights ranker.Weights, prefix string) ([]Pair, error) {
	items, err := reg.List()
	if err != nil {
		return nil, err
	}

	all := make([]string, 0, len(items)+len(reserved.Names))
	descs := make(map[string]string, len(items))
	for _, it := range items {
		all = append(all, it.Name)
		descs[it.Name] = it.Desc
	}
	for _, n := range reserved.Names {
		if reserved.Hidden[n] {
			continue
		}
		all = append(all, n)
	}

	filtered := make([]string, 0, len(all))
	for _, name := range all {
		if strings.HasPrefix(name, prefix) {
			filtered = append(filtered, name)
		}
	}

	ranked := ranker.Rank(filtered, entries, time.Now(), weights)
	out := make([]Pair, len(ranked))
	for i, r := range ranked {
		out[i] = Pair{Name: r.Name, Desc: descs[r.Name]}
	}
	return out, nil
}

// Script returns the shell integration for the given shell: a uc()
// wrapper (see posixWrapper / fishScript) plus thin completion glue. The
// completion callbacks call back into `command uc __complete`
// (architecture §9.1) — `command` bypasses the wrapper, so Tab never
// creates a temp file — and forward the result to the shell's native
// completion machinery.
func Script(shell string) (string, error) {
	switch shell {
	case "bash":
		return bashScript, nil
	case "zsh":
		return zshScript, nil
	case "fish":
		return fishScript, nil
	default:
		return "", fmt.Errorf("unsupported shell %q (want bash, zsh or fish)", shell)
	}
}

// posixWrapper is the uc() shell function shared by bash and zsh (it must
// run on macOS's bash 3.2). It hands uc a fresh temp file via UC_CD_FILE;
// an alias or function writes its final $PWD there on exit (see
// executor.CDFileEnv), and the wrapper cd's this shell to it — so `cd` in
// an alias/function moves the caller, as a real shell alias/function
// would. Scripts never write it. uc's exit status is preserved. It is
// defined before the completion registration so it exists even when that
// fails (e.g. zsh without compinit). PWD is always absolute, so `--` is
// belt-and-braces.
const posixWrapper = `uc() {
    local __uc_cd_file __uc_rc __uc_dir
    __uc_cd_file=$(mktemp "${TMPDIR:-/tmp}/uc-cd.XXXXXX") || { command uc "$@"; return; }
    UC_CD_FILE=$__uc_cd_file command uc "$@"
    __uc_rc=$?
    if [ -s "$__uc_cd_file" ]; then
        __uc_dir=$(cat "$__uc_cd_file")
        if [ "$__uc_dir" != "$PWD" ]; then
            builtin cd -- "$__uc_dir"
        fi
    fi
    rm -f "$__uc_cd_file"
    return $__uc_rc
}
`

const bashScript = `# uc bash integration: completion, plus a uc() wrapper so 'cd' in an
# alias or function changes this shell's directory.
` + posixWrapper + `_uc_complete() {
    local cur
    cur="${COMP_WORDS[COMP_CWORD]}"
    if [ "$COMP_CWORD" -eq 1 ]; then
        COMPREPLY=( $(command uc __complete "$cur") )
    fi
}
complete -F _uc_complete uc
`

const zshScript = `# uc zsh integration: completion, plus a uc() wrapper so 'cd' in an
# alias or function changes this shell's directory.
` + posixWrapper + `_uc_complete() {
    local -a candidates
    if [ "$CURRENT" -eq 2 ]; then
        candidates=(${(f)"$(command uc __complete "${words[2]}")"})
        compadd -a candidates
    fi
}
compdef _uc_complete uc
`

// fishScript is meant to be sourced at startup
// (` + "`uc completion fish | source`" + ` in ~/.config/fish/config.fish) so the uc
// wrapper function exists before the first run. Written to
// ~/.config/fish/completions/uc.fish instead, fish autoloads it lazily on
// the first Tab — completion works, but plain ` + "`uc <alias>`" + ` before
// any Tab bypasses the wrapper and its cd.
//
// The wrapper mirrors posixWrapper; it uses fish's cd function (not
// builtin cd) so prevd/cd - history stay correct, and set -lx scopes
// UC_CD_FILE to the function (works on fish 3.0+, unlike the VAR=val
// prefix). In the completion: -f suppresses fish's default filename
// completion, the -n guard completes only the first argument (args after
// ` + "`uc <name>`" + ` belong to the entry being run), and -k preserves
// emission order so the frecency ranking survives fish's
// otherwise-alphabetical sort. Candidate lines are "name<TAB>description";
// fish renders the part after the tab as the pager description.
//
// ` + "`commandline -o`" + ` (--tokenize) is deprecated in fish 4 in favour of
// --tokens-expanded, but kept here: --tokens-expanded only exists from fish
// 3.7, and the deprecated flag still works in every release in the wild
// (including Debian stable's fish 3.6).
const fishScript = `# uc fish integration: completion, plus a uc wrapper function so 'cd' in
# an alias or function changes this shell's directory.
function uc
    set -l __uc_tmp /tmp
    if set -q TMPDIR; and test -n "$TMPDIR"
        set __uc_tmp $TMPDIR
    end
    set -l __uc_cd_file (mktemp "$__uc_tmp/uc-cd.XXXXXX")
    or begin
        command uc $argv
        return $status
    end
    set -lx UC_CD_FILE $__uc_cd_file
    command uc $argv
    set -l __uc_rc $status
    set -e UC_CD_FILE
    if test -s $__uc_cd_file
        set -l __uc_dir (cat $__uc_cd_file)
        if test "$__uc_dir" != "$PWD"
            cd $__uc_dir
        end
    end
    rm -f $__uc_cd_file
    return $__uc_rc
end
complete -c uc -f -n "test (count (commandline -opc)) -eq 1" \
    -k -a "(command uc __complete --describe (commandline -ct))"
`
