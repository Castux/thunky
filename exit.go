package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
)

// repoURL is where a user is sent to report a compiler bug. Shared by the native
// and browser entry points.
const repoURL = "https://github.com/Castux/thunky"

// version is the release this binary was built from. A release build stamps the
// tag over it:
//
//	go build -trimpath -ldflags "-X main.version=v1.0.0" .
//
// Left as "dev", versionString falls back to what the Go toolchain records: the
// module version (`go install github.com/Castux/thunky/v2@v2.0.0`, or the
// pseudo-version of a checkout build), else the VCS commit of a working tree.
var version = "dev"

func versionString() string {
	v := version
	if v == "dev" {
		if mv := moduleVersion(); mv != "" {
			v = mv
		} else if revision, modified := vcsStamp(); revision != "" {
			v = "dev-" + revision
			if modified {
				v += "-dirty"
			}
		}
	}
	return fmt.Sprintf("thunky %s (%s/%s, %s)", v, runtime.GOOS, runtime.GOARCH, runtime.Version())
}

// moduleVersion is the main module version the toolchain embeds: a tag when
// installed with `go install pkg@version`, a pseudo-version for checkout builds
// (Go 1.24+). Empty when unknown or "(devel)".
func moduleVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return ""
}

// vcsStamp reads the commit the Go toolchain embeds when building from a
// checkout. Absent when building from a module cache or with -buildvcs=false.
func vcsStamp() (revision string, modified bool) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "", false
	}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			if len(setting.Value) > 12 {
				revision = setting.Value[:12]
			} else {
				revision = setting.Value
			}
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	return revision, modified
}

// Exit codes. Everything the user can provoke is exitError (a lexing, parsing,
// resolution or runtime error, all reported as positioned diagnostics) or
// exitUsage (a bad command line); exitInternal is reserved for a failed
// assertion inside the compiler. A script can therefore tell "the program is
// wrong" from "the compiler is broken" without parsing output.
const (
	exitError    = 1
	exitUsage    = 2
	exitInternal = 70
)

// catchInternalError turns an unhandled panic into a bug report rather than a
// bare Go stack dump. Every error a program can cause is reported as a
// diagnostic long before this point (source.Log for the front end,
// backend.RunSafe for the machine), so reaching here means an assertion inside
// the compiler failed: a bug in Thunky, never in the program being compiled.
//
// Deferred from both entry points. It cannot catch a stack overflow, which is
// fatal and unrecoverable in Go — the recursive builtins and the
// recursive-descent parser can still be crashed by pathologically deep input.
func catchInternalError() {
	r := recover()
	if r == nil {
		return
	}
	fmt.Fprintf(os.Stderr,
		"internal compiler error: %v\n\n"+
			"This is a bug in Thunky, not in the program being compiled.\n"+
			"Please report it at %s/issues, with the program that triggered it\n"+
			"and the trace below.\n\n%s\n",
		r, repoURL, debug.Stack())
	os.Exit(exitInternal)
}

// reportErrorCount prints how many errors a stage found, before the compiler
// gives up on the program.
func reportErrorCount(stage string, n int) {
	if n == 1 {
		fmt.Fprintf(os.Stderr, "%s found 1 error\n", stage)
	} else {
		fmt.Fprintf(os.Stderr, "%s found %d errors\n", stage, n)
	}
}
