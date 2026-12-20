package project

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
)

// DetectGitHubWiki reads the origin remote from the git repository in root
// and, if it points to GitHub, returns the clone URL of its wiki.
func DetectGitHubWiki(root string) (string, bool) {
	cfgPath, ok := gitConfigPath(root)
	if !ok {
		return "", false
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return "", false
	}
	remote, ok := originURL(data)
	if !ok {
		return "", false
	}
	return githubWikiURL(remote)
}

// gitConfigPath returns the path of the git config of the repository in root.
// .git may be a directory or, in worktrees and submodules, a file holding
// "gitdir: <path>".
func gitConfigPath(root string) (string, bool) {
	gitPath := filepath.Join(root, ".git")
	fi, err := os.Stat(gitPath)
	if err != nil {
		return "", false
	}
	if fi.IsDir() {
		return filepath.Join(gitPath, "config"), true
	}
	data, err := os.ReadFile(gitPath)
	if err != nil {
		return "", false
	}
	line := strings.TrimSpace(string(data))
	gitdir, ok := strings.CutPrefix(line, "gitdir:")
	if !ok {
		return "", false
	}
	gitdir = strings.TrimSpace(gitdir)
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(root, gitdir)
	}
	// A worktree's gitdir has a "commondir" file pointing at the shared
	// repository, which holds the config.
	if common, err := os.ReadFile(filepath.Join(gitdir, "commondir")); err == nil {
		dir := strings.TrimSpace(string(common))
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(gitdir, dir)
		}
		gitdir = dir
	}
	return filepath.Join(gitdir, "config"), true
}

// originURL extracts the url of [remote "origin"] from a git config file.
func originURL(data []byte) (string, bool) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	inOrigin := false
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if line[0] == '[' {
			inOrigin = strings.EqualFold(strings.Join(strings.Fields(line), " "), `[remote "origin"]`)
			continue
		}
		if !inOrigin {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), "url") {
			return strings.Trim(strings.TrimSpace(value), `"`), true
		}
	}
	return "", false
}

// githubWikiURL turns a GitHub remote URL into the clone URL of its wiki.
func githubWikiURL(remote string) (string, bool) {
	remote = strings.TrimSpace(remote)
	var path string
	switch {
	case strings.HasPrefix(remote, "git@github.com:"):
		path = strings.TrimPrefix(remote, "git@github.com:")
	default:
		for _, prefix := range []string{
			"https://github.com/", "http://github.com/",
			"ssh://git@github.com/", "git://github.com/",
		} {
			if p, ok := strings.CutPrefix(remote, prefix); ok {
				path = p
				break
			}
		}
		if path == "" {
			// https://user@github.com/o/r
			if rest, ok := strings.CutPrefix(remote, "https://"); ok {
				if at := strings.Index(rest, "@github.com/"); at >= 0 {
					path = rest[at+len("@github.com/"):]
				}
			}
		}
	}
	path = strings.TrimSuffix(strings.TrimSuffix(path, "/"), ".git")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", false
	}
	return "https://github.com/" + parts[0] + "/" + parts[1] + ".wiki.git", true
}
