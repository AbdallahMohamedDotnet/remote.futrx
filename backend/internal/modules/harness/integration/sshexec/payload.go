package sshexec

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
)

// envNamePattern is the shape of an environment variable name.
var envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// encodePayload returns the bytes the remote launcher reads: NUL-terminated
// fields, namely the number of environment entries, the entries, the
// directory, the binary, and the arguments. No value is ever quoted, so
// nothing a caller passes can be read as shell syntax. It returns
// ErrInvalidCommand for a value the remote shell cannot carry faithfully.
func encodePayload(spec harnessruntime.RemoteCommandSpec) ([]byte, error) {
	invalid := func(what string) ([]byte, error) {
		return nil, fmt.Errorf("%w: %s", ErrInvalidCommand, what)
	}
	if spec.Binary == "" {
		return invalid("no binary")
	}
	if len(spec.Env) > maxPayloadEntries || len(spec.Arguments) > maxPayloadEntries {
		return invalid("too many values")
	}
	fields := append([]string{spec.Dir, spec.Binary}, spec.Arguments...)
	for _, entry := range spec.Env {
		name, _, ok := strings.Cut(entry, "=")
		if !ok || !envNamePattern.MatchString(name) || strings.HasPrefix(name, scriptPrefix) || unexportable(name) {
			return invalid("an environment entry is not NAME=value with a usable name")
		}
		fields = append(fields, entry)
	}
	for _, field := range fields {
		if strings.ContainsRune(field, 0) {
			return invalid("a value contains a NUL byte")
		}
	}
	var out bytes.Buffer
	out.WriteString(strconv.Itoa(len(spec.Env)))
	out.WriteByte(0)
	for _, entry := range spec.Env {
		out.WriteString(entry)
		out.WriteByte(0)
	}
	for _, field := range append([]string{spec.Dir, spec.Binary}, spec.Arguments...) {
		out.WriteString(field)
		out.WriteByte(0)
	}
	return out.Bytes(), nil
}

// unexportable reports whether bash cannot set name faithfully in a
// command's environment: it is read-only, computed by the shell, or
// rewritten by it for every command.
func unexportable(name string) bool {
	switch name {
	case "UID", "EUID", "PPID", "BASHOPTS", "SHELLOPTS", "BASHPID", "BASH_VERSINFO", "GROUPS",
		"FUNCNAME", "BASH_SOURCE", "BASH_LINENO", "BASH_ARGC", "BASH_ARGV", "BASH_REMATCH",
		"BASH_COMMAND", "BASH_SUBSHELL", "BASH_ARGV0", "DIRSTACK", "PIPESTATUS", "COMP_WORDS", "COMP_CWORD",
		"RANDOM", "SRANDOM", "SECONDS", "LINENO", "EPOCHSECONDS", "EPOCHREALTIME", "_":
		return true
	}
	return false
}
