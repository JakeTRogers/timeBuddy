package cmd

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Test_NewRootCmd_versionMatchesModulePath catches a major release that forgot to rename the
// module. Go ignores a tag whose major version differs from the module path's, so "go install"
// would keep installing the previous major release. A path ahead of the version passes: the rename
// lands before the bump.
func Test_NewRootCmd_versionMatchesModulePath(t *testing.T) {
	t.Parallel()

	goMod, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatalf("reading go.mod: %v", err)
	}
	module := regexp.MustCompile(`(?m)^module (\S+?)(?:/v(\d+))?$`).FindSubmatch(goMod)
	if module == nil {
		t.Fatal("go.mod has no module line")
	}

	// A path without a suffix covers v0 and v1.
	pathMajor := 1
	if suffix := string(module[2]); suffix != "" {
		if pathMajor, err = strconv.Atoi(suffix); err != nil {
			t.Fatalf("parsing the module path's major version: %v", err)
		}
	}

	version := strings.TrimPrefix(NewRootCmd().Version, "v")
	major, _, _ := strings.Cut(version, ".")
	versionMajor, err := strconv.Atoi(major)
	if err != nil {
		t.Fatalf("parsing the major version of %q: %v", version, err)
	}

	if versionMajor > pathMajor {
		t.Errorf("version %s needs a module path ending in /v%d: rename the module to %s/v%d in go.mod and every import",
			version, versionMajor, module[1], versionMajor)
	}
}
