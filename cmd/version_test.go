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
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/assert"
	"golang.org/x/mod/semver"
)

func TestVersionFromDescribe(t *testing.T) {
	t.Run("tagged commit", func(t *testing.T) {
		t.Run("release", func(t *testing.T) {
			version, ok := versionFromDescribe("v1.8.0-0-gb14d033")

			assert.True(t, ok)
			assert.Equal(t, "1.8.0", version)
		})

		t.Run("pre-release", func(t *testing.T) {
			version, ok := versionFromDescribe("v1.9.0-alpha.2-0-g0ee6432")

			assert.True(t, ok)
			assert.Equal(t, "1.9.0-alpha.2", version)
		})
	})

	t.Run("commit after a pre-release", func(t *testing.T) {
		t.Run("appends the number of commits to the pre-release", func(t *testing.T) {
			version, ok := versionFromDescribe("v1.9.0-alpha.1-27-g8140f61")

			assert.True(t, ok)
			assert.Equal(t, "1.9.0-alpha.1.27+8140f61", version)
		})

		t.Run("pre-release containing hyphens", func(t *testing.T) {
			version, ok := versionFromDescribe("v1.9.0-rc-1-3-g8140f61")

			assert.True(t, ok)
			assert.Equal(t, "1.9.0-rc-1.3+8140f61", version)
		})
	})

	t.Run("commit after a release is a pre-release of the next patch version", func(t *testing.T) {
		version, ok := versionFromDescribe("v1.8.0-27-g8140f61")

		assert.True(t, ok)
		assert.Equal(t, "1.8.1-0.27+8140f61", version)
	})

	t.Run("unknown output", func(t *testing.T) {
		for _, describe := range []string{"", "8140f61", "foo-1-g8140f61", "v1.8-1-g8140f61"} {
			_, ok := versionFromDescribe(describe)

			assert.False(t, ok, describe)
		}
	})

	t.Run("versions follow SemVer precedence", func(t *testing.T) {
		describes := []string{
			"v1.8.0-0-gb14d033",
			"v1.8.0-3-gb4cf982",
			"v1.8.0-27-g8140f61",
			"v1.9.0-alpha.1-0-g0ee6432",
			"v1.9.0-alpha.1-27-g8140f61",
			"v1.9.0-alpha.2-0-g0ee6432",
			"v1.9.0-0-g0ee6432",
		}

		for i := 1; i < len(describes); i++ {
			lower, _ := versionFromDescribe(describes[i-1])
			higher, _ := versionFromDescribe(describes[i])

			assert.Equal(t, -1, semver.Compare("v"+lower, "v"+higher), "%s < %s", lower, higher)
		}
	})
}

func TestBuildVersion(t *testing.T) {
	t.Run("from git describe", func(t *testing.T) {
		info := &debug.BuildInfo{Main: debug.Module{Version: "v1.8.0"}}

		assert.Equal(t, "1.8.1-0.3+b4cf982", buildVersion("v1.8.0-3-gb4cf982", info))
	})

	t.Run("from the module version of the build info", func(t *testing.T) {
		info := &debug.BuildInfo{Main: debug.Module{Version: "v1.8.0"}}

		assert.Equal(t, "1.8.0", buildVersion("", info))
	})

	t.Run("unknown", func(t *testing.T) {
		t.Run("without build info", func(t *testing.T) {
			assert.Equal(t, "unknown", buildVersion("", nil))
		})

		t.Run("with development module version", func(t *testing.T) {
			info := &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}

			assert.Equal(t, "unknown", buildVersion("", info))
		})

		t.Run("with empty module version", func(t *testing.T) {
			assert.Equal(t, "unknown", buildVersion("", &debug.BuildInfo{}))
		})
	})
}
