package main

import (
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// backend is a package manager archmage can sit in front of.
type backend struct {
	name string
	opts options
	sudo bool // we elevate root operations ourselves; AUR helpers do that on their own
	aur  bool // an AUR helper: it builds and asks too, and works without an operation
}

var backends = []backend{
	{name: "pacman", opts: pacmanOptions, sudo: true},
	{name: "yay", opts: yayOptions, aur: true},
}

// pickBackend returns the backend named by ARCHMAGE_BACKEND, pacman by default.
func pickBackend() (backend, error) {
	name := cmp.Or(os.Getenv("ARCHMAGE_BACKEND"), "pacman")
	for _, b := range backends {
		if b.name == name {
			return b, nil
		}
	}
	return backend{}, fmt.Errorf("unknown backend %q (ARCHMAGE_BACKEND is one of pacman, yay)", name)
}

// live reports whether in changes something or asks: it runs in a pty then, and
// is painted as it goes.
func (b backend) live(in invocation) bool {
	if !in.ok || in.has("h") || in.has("V") {
		return false
	}
	if b.aur {
		switch in.op {
		case 0, 'B', 'Y':
			return true
		case 'G':
			return !in.has("p")
		}
	}
	return in.needsRoot()
}

// command builds the real command line, with sudo only when pacman needs root.
func (b backend) command(args []string, root bool) *exec.Cmd {
	argv := []string{b.name}
	if root && b.sudo && os.Geteuid() != 0 {
		argv = []string{"sudo", b.name}
	}
	// ARCHMAGE_CMD lets you wrap something else for testing, e.g. "fakeroot pacman".
	if override := strings.Fields(os.Getenv("ARCHMAGE_CMD")); len(override) > 0 {
		argv = override
	}
	return exec.Command(argv[0], append(argv[1:], args...)...)
}
