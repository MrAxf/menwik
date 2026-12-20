// Package buildinfo exposes the version metadata of the menwik binary.
package buildinfo

import (
	"fmt"
	"runtime"
	"runtime/debug"
)

// Set at build time with -ldflags "-X github.com/MrAxf/menwik/internal/buildinfo.Version=...".
var (
	Version = ""
	Commit  = ""
	Date    = ""
)

// Info describes the running binary.
type Info struct {
	Version string
	Commit  string
	Date    string
	OS      string
	Arch    string
}

// Get returns the build info, falling back to the module data embedded by
// the Go toolchain (useful for `go install`) when ldflags were not set.
func Get() Info {
	info := Info{Version: Version, Commit: Commit, Date: Date, OS: runtime.GOOS, Arch: runtime.GOARCH}
	if bi, ok := debug.ReadBuildInfo(); ok {
		if info.Version == "" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			info.Version = bi.Main.Version
		}
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				if info.Commit == "" {
					info.Commit = s.Value
					if len(info.Commit) > 7 {
						info.Commit = info.Commit[:7]
					}
				}
			case "vcs.time":
				if info.Date == "" {
					info.Date = s.Value
				}
			}
		}
	}
	if info.Version == "" {
		info.Version = "dev"
	}
	if info.Commit == "" {
		info.Commit = "unknown"
	}
	if info.Date == "" {
		info.Date = "unknown"
	}
	return info
}

// String formats the info as "menwik <version> (<commit>, <date>) <os>/<arch>".
func (i Info) String() string {
	return fmt.Sprintf("menwik %s (%s, %s) %s/%s", i.Version, i.Commit, i.Date, i.OS, i.Arch)
}
