// Package baseline finds the contract at an older commit, where it can be in another directory.
package baseline

import (
	"fmt"
	"os/exec"
	"path"
	"strings"
)

func git(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output() //nolint:gosec // fixed git commands of tests
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

// MainRef returns the main branch: the local one, or the one of origin where no local branch exists.
func MainRef() (string, error) {
	const local, remote = "refs/heads/main", "refs/remotes/origin/main"
	if _, err := git("rev-parse", "--verify", "--quiet", local); err == nil {
		return local, nil
	}
	if _, err := git("rev-parse", "--verify", "--quiet", remote); err != nil {
		return "", fmt.Errorf("neither %s nor %s exists: %w", local, remote, err)
	}
	return remote, nil
}

// Dir returns the directory of buf.yaml at ref, from the repository root.
func Dir(ref string) (string, error) {
	files, err := git("ls-tree", "-r", "--full-tree", "--name-only", ref)
	if err != nil {
		return "", err
	}
	for _, f := range strings.Split(files, "\n") {
		if path.Base(f) == "buf.yaml" {
			return path.Dir(f), nil
		}
	}
	return "", fmt.Errorf("%s has no buf.yaml", ref)
}

// ArchiveCommand returns the command that writes the contract at ref as a tar stream.
func ArchiveCommand(ref string) (*exec.Cmd, error) {
	dir, err := Dir(ref)
	if err != nil {
		return nil, err
	}
	root, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	return exec.Command("git", "-C", root, "archive", "--format=tar", ref+":"+dir), nil //nolint:gosec // fixed git command of tests
}
