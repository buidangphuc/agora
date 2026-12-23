package baseline

import (
	"os/exec"
	"testing"
)

func repository(t *testing.T, branches ...string) {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, args := range append([][]string{
		{"init", "-q", "-b", "work"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "base"},
	}, updateRefs(branches)...) {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil { //nolint:gosec // fixed git commands
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func updateRefs(refs []string) [][]string {
	var out [][]string
	for _, ref := range refs {
		out = append(out, []string{"update-ref", ref, "HEAD"})
	}
	return out
}

func TestMainRef(t *testing.T) {
	const local, remote = "refs/heads/main", "refs/remotes/origin/main"
	for name, tc := range map[string]struct {
		refs []string
		want string
	}{
		"local branch":            {[]string{local, remote}, local},
		"only the remote branch":  {[]string{remote}, remote},
		"neither branch, no base": {nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			repository(t, tc.refs...)
			got, err := MainRef()
			if got != tc.want || (err == nil) != (tc.want != "") {
				t.Fatalf("MainRef() = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
