package sync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// repo is the local clone of a wiki: a cache that is reset to the remote on
// every sync.
type repo struct {
	dir string
	url string
	id  []string // -c options with the author of the commits
}

// gitError is a git command that failed.
type gitError struct {
	op     string
	output string
}

func (e *gitError) Error() string { return "git " + e.op + ": " + e.output }

// runGit runs git with args in dir. No repository is taken from the
// environment.
func runGit(ctx context.Context, dir, op string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.Contains([]string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
			"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_COMMON_DIR", "GIT_NAMESPACE", "GIT_PREFIX"}, strings.ToUpper(name)) {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("git was not found in the PATH: it is needed to sync with GitHub")
	}
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		out := strings.TrimSpace(stderr.String())
		if out == "" {
			out = err.Error()
		}
		return "", &gitError{op, out}
	}
	return stdout.String(), nil
}

// git runs a command on the clone. The repository is always explicit: the
// clone is inside the user's, which git would use if it did not find it.
func (g *repo) git(ctx context.Context, args ...string) (string, error) {
	full := append([]string{"--git-dir=" + filepath.Join(g.dir, ".git"), "--work-tree=" + g.dir,
		"-c", "core.autocrlf=false", "-c", "core.longpaths=true"}, g.id...)
	return runGit(ctx, g.dir, args[0], append(full, args...)...)
}

// openRepo prepares the clone at dir. Commits are made with the identity
// that git has in root.
func openRepo(ctx context.Context, dir, url, root string) (*repo, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	g := &repo{dir: dir, url: url}
	for _, key := range []string{"user.name", "user.email"} {
		if v, err := runGit(ctx, root, "config", "config", "--get", key); err == nil {
			g.id = append(g.id, "-c", key+"="+strings.TrimSpace(v))
		}
	}
	return g, g.init(ctx)
}

func (g *repo) init(ctx context.Context) error {
	if err := os.MkdirAll(g.dir, 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(g.dir, ".git", "HEAD")); err == nil {
		return nil
	}
	_, err := runGit(ctx, g.dir, "init", "init", "-q", g.dir)
	return err
}

// errNoBranch is returned by head for a repository without commits.
var errNoBranch = errors.New("the repository has no commits")

// head returns the default branch of the remote, as a full ref name.
func (g *repo) head(ctx context.Context) (string, error) {
	out, err := g.git(ctx, "ls-remote", "--symref", "--", g.url, "HEAD")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(line, "ref: "); ok {
			if ref, _, ok := strings.Cut(rest, "\t"); ok && strings.Contains(out, "\tHEAD\n") {
				return ref, nil
			}
		}
	}
	return "", errNoBranch
}

// pull makes the clone equal to a branch of the remote and returns its
// commit. A clone that git cannot use is made again.
func (g *repo) pull(ctx context.Context, branch string) (string, error) {
	sha, err := g.reset(ctx, branch)
	if err == nil || ctx.Err() != nil {
		return sha, err
	}
	if err := os.RemoveAll(g.dir); err != nil {
		return "", err
	}
	if err := g.init(ctx); err != nil {
		return "", err
	}
	return g.reset(ctx, branch)
}

func (g *repo) reset(ctx context.Context, branch string) (string, error) {
	const remote = "refs/remotes/wiki/head"
	if _, err := g.git(ctx, "fetch", "-q", "--no-tags", "--", g.url, "+"+branch+":"+remote); err != nil {
		return "", err
	}
	for _, args := range [][]string{
		{"checkout", "-q", "--force", "--detach", remote},
		{"reset", "-q", "--hard", remote},
		{"clean", "-q", "-ffdx"},
	} {
		if _, err := g.git(ctx, args...); err != nil {
			return "", err
		}
	}
	return g.commitID(ctx)
}

func (g *repo) commitID(ctx context.Context) (string, error) {
	out, err := g.git(ctx, "rev-parse", "HEAD")
	return strings.TrimSpace(out), err
}

// contains reports whether the commit old is in the history of HEAD.
func (g *repo) contains(ctx context.Context, old string) bool {
	_, err := g.git(ctx, "merge-base", "--is-ancestor", old, "HEAD")
	return err == nil
}

// commit commits every change of the clone, and reports whether there was
// any.
func (g *repo) commit(ctx context.Context, message string) (bool, error) {
	// -f: the user's global ignore file is not about the wiki.
	if _, err := g.git(ctx, "add", "-A", "-f", "."); err != nil {
		return false, err
	}
	out, err := g.git(ctx, "diff", "--cached", "--name-only")
	if err != nil || out == "" {
		return false, err
	}
	_, err = g.git(ctx, "commit", "-q", "-m", message)
	return err == nil, err
}

func (g *repo) push(ctx context.Context, branch string) error {
	_, err := g.git(ctx, "push", "-q", "--", g.url, "HEAD:"+branch)
	return err
}

// outdated reports whether a push failed because the remote has moved.
func outdated(err error) bool {
	var ge *gitError
	return errors.As(err, &ge) && containsAny(ge.output, "fetch first", "non-fast-forward", "cannot lock ref", "incorrect old value")
}

func containsAny(s string, subs ...string) bool {
	return slices.ContainsFunc(subs, func(sub string) bool { return strings.Contains(s, sub) })
}

// explain adds to an error of the remote what to do about it.
func explain(err error, wikiURL string) error {
	shown, web := publicURL(wikiURL), wikiWebURL(wikiURL)
	create := "create its first page"
	if web != "" {
		create += " at " + web
	}
	var ge *gitError
	switch {
	case errors.Is(err, errNoBranch):
		return fmt.Errorf("the wiki %s is empty: %s and sync again", shown, create)
	case !errors.As(err, &ge):
		return err
	case containsAny(ge.output, "Authentication failed", "could not read Username", "could not read Password",
		"terminal prompts disabled", "Permission denied", "Permission to", "error: 403"):
		return fmt.Errorf("git has no access to %s: sign in with git (for example with `gh auth setup-git`) or, "+
			"if you use SSH, set wiki_url = \"git@github.com:<owner>/<repo>.wiki.git\" under [github] in .menwik/config.toml\n%w", shown, err)
	case containsAny(ge.output, "Repository not found", "not found", "does not exist", "does not appear to be a git repository"):
		return fmt.Errorf("the wiki %s was not found: if it has no pages yet, %s; "+
			"if it has, check that git is signed in with an account that can see it\n%w", shown, create, err)
	}
	return err
}

// publicURL returns a remote URL without credentials.
func publicURL(remote string) string {
	u, err := url.Parse(remote)
	if err != nil || u.User == nil || u.Scheme != "http" && u.Scheme != "https" {
		return remote
	}
	u.User = nil
	return u.String()
}

// wikiWebURL returns the address of the pages of a wiki from its clone URL,
// or "" if it is not on a web server.
func wikiWebURL(remote string) string {
	var host, p string
	if u, err := url.Parse(remote); err == nil && u.Host != "" {
		switch u.Scheme {
		case "http", "https", "ssh":
			host, p = u.Hostname(), u.Path
			if u.Scheme != "ssh" {
				host = u.Host
			}
		}
	} else if at, rest, ok := strings.Cut(remote, ":"); ok && strings.HasPrefix(at, "git@") {
		host, p = strings.TrimPrefix(at, "git@"), rest
	}
	p, ok := strings.CutSuffix(strings.Trim(p, "/"), ".wiki.git")
	if host == "" || !ok {
		return ""
	}
	return "https://" + host + "/" + p + "/wiki"
}
