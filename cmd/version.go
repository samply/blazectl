// Copyright 2019 - 2026 The Samply Community
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cmd

import (
	"fmt"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
)

// gitDescribe is the output of `git describe --tags --long` for the commit
// blazectl is built from. It's set at build time by the Makefile via
// -ldflags "-X github.com/samply/blazectl/cmd.gitDescribe=...".
var gitDescribe string

// describePattern matches the output of `git describe --tags --long` for a
// release tag.
var describePattern = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+?))?-(\d+)-g([0-9a-f]+)$`)

// versionFromDescribe derives the version of the commit describe is the output
// of `git describe --tags --long` for. It returns false if describe doesn't
// name a release tag.
//
// The version of a commit with a release tag like `v1.9.0-alpha.2` is the tag
// without its leading `v`. Every other commit gets a SemVer pre-release
// version, which orders it after the last release tag of its history and
// before the next one. The number of commits since that tag is the last
// identifier of the pre-release, so the versions of the commits on the main
// branch increase with every commit. The abbreviated commit hash goes into the
// build metadata, which doesn't take part in the ordering:
//
//	| last tag         | commits since | version                    |
//	|------------------|---------------|----------------------------|
//	| `v1.9.0-alpha.1` | 27            | `1.9.0-alpha.1.27+8140f61` |
//	| `v1.8.0`         | 27            | `1.8.1-0.27+8140f61`       |
//
// A release can't be followed by a pre-release of itself, because
// pre-releases order before their release. So such commits get a pre-release
// of the next patch version, whose leading numeric identifier `0` orders
// before any alphanumeric one like `alpha`. Those versions order before the
// next release, regardless of whether it's a patch, minor or major release.
func versionFromDescribe(describe string) (string, bool) {
	match := describePattern.FindStringSubmatch(describe)
	if match == nil {
		return "", false
	}
	major, minor, patch, preRelease, commits, hash := match[1], match[2], match[3], match[4], match[5], match[6]
	release := strings.Join([]string{major, minor, patch}, ".")

	switch {
	case commits == "0" && preRelease == "":
		return release, true
	case commits == "0":
		return release + "-" + preRelease, true
	case preRelease != "":
		return fmt.Sprintf("%s-%s.%s+%s", release, preRelease, commits, hash), true
	default:
		nextPatch, err := strconv.Atoi(patch)
		if err != nil {
			return "", false
		}
		return fmt.Sprintf("%s.%s.%d-0.%s+%s", major, minor, nextPatch+1, commits, hash), true
	}
}

// buildVersion returns the version of blazectl derived from describe, the
// output of `git describe --tags --long`. Builds without it, like the ones of
// `go install`, fall back to the module version Go records in info.
func buildVersion(describe string, info *debug.BuildInfo) string {
	if version, ok := versionFromDescribe(describe); ok {
		return version
	}
	if info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return "unknown"
}

// version returns the version of this build of blazectl.
func version() string {
	info, _ := debug.ReadBuildInfo()
	return buildVersion(gitDescribe, info)
}
