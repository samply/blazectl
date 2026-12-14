package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	fm "github.com/samply/golang-fhir-models/fhir-models/fhir"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const allCqlBase64 = "bGlicmFyeSAiYWxsIgp1c2luZyBGSElSIHZlcnNpb24gJzQuMC4wJwoKZGVmaW5lIEluSW5pdGlhbFBvcHVsYXRpb246CiAgdHJ1ZQo="

// writeMeasureFile writes a measure file referencing the all.cql library into
// a temporary directory and returns its path.
func writeMeasureFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "measure.yml")
	content := `library: all.cql
group:
- type: Patient
  population:
  - expression: InInitialPopulation
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

// bundleResources decodes the Library and Measure resources of a bundle built
// by buildMeasureBundle, asserting that the entries are POST requests.
func bundleResources(t *testing.T, bundle fm.Bundle) (fm.Library, fm.Measure) {
	t.Helper()
	assert.Equal(t, fm.BundleTypeTransaction, bundle.Type)
	require.Len(t, bundle.Entry, 2)
	assert.Equal(t, fm.HTTPVerbPOST, bundle.Entry[0].Request.Method)
	assert.Equal(t, "Library", bundle.Entry[0].Request.Url)
	assert.Equal(t, fm.HTTPVerbPOST, bundle.Entry[1].Request.Method)
	assert.Equal(t, "Measure", bundle.Entry[1].Request.Url)

	library, err := fm.UnmarshalLibrary(bundle.Entry[0].Resource)
	require.NoError(t, err)
	measure, err := fm.UnmarshalMeasure(bundle.Entry[1].Resource)
	require.NoError(t, err)
	return library, measure
}

func TestBuildMeasureBundle(t *testing.T) {
	t.Run("with given canonical URLs", func(t *testing.T) {
		bundle, err := buildMeasureBundle(writeMeasureFile(t), "https://example.com/Measure/m", "https://example.com/Library/l")
		require.NoError(t, err)

		library, measure := bundleResources(t, bundle)
		assert.Equal(t, "https://example.com/Library/l", *library.Url)
		assert.Equal(t, allCqlBase64, *library.Content[0].Data)
		assert.Equal(t, "https://example.com/Measure/m", *measure.Url)
		assert.Equal(t, []string{"https://example.com/Library/l"}, measure.Library)
		assert.Equal(t, "InInitialPopulation", *measure.Group[0].Population[0].Criteria.Expression)
	})

	t.Run("with random canonical URLs", func(t *testing.T) {
		bundle, err := buildMeasureBundle(writeMeasureFile(t), "", "")
		require.NoError(t, err)

		library, measure := bundleResources(t, bundle)
		assert.True(t, strings.HasPrefix(*library.Url, "urn:uuid:"))
		assert.True(t, strings.HasPrefix(*measure.Url, "urn:uuid:"))
		assert.NotEqual(t, *library.Url, *measure.Url)
		assert.Equal(t, []string{*library.Url}, measure.Library)
	})

	t.Run("missing measure file", func(t *testing.T) {
		_, err := buildMeasureBundle(filepath.Join(t.TempDir(), "missing.yml"), "", "")
		assert.Error(t, err)
	})

	t.Run("missing group", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "measure.yml")
		require.NoError(t, os.WriteFile(path, []byte("library: all.cql\n"), 0o600))

		_, err := buildMeasureBundle(path, "", "")
		assert.EqualError(t, err, "error while reading the measure file: missing group")
	})

	t.Run("missing library file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "measure.yml")
		content := "library: missing.cql\ngroup:\n- type: Patient\n  population:\n  - expression: InInitialPopulation\n"
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

		_, err := buildMeasureBundle(path, "", "")
		assert.EqualError(t, err, "error while reading the CQL library file: open missing.cql: no such file or directory")
	})
}

// executeBuildMeasureSplit executes the build-measure command with the given
// args and returns its stdout and stderr output alongside the error.
func executeBuildMeasureSplit(args ...string) (string, string, error) {
	defer resetFlags(buildMeasureCmd, "measure-url", "library-url")

	return executeCommandSplit("build-measure", args...)
}

func TestBuildMeasureCommand(t *testing.T) {
	t.Run("writes the bundle to stdout without a server", func(t *testing.T) {
		stdout, stderr, err := executeBuildMeasureSplit(writeMeasureFile(t))
		require.NoError(t, err)
		assert.Empty(t, stderr)
		assert.Contains(t, stdout, `"resourceType": "Bundle"`)

		var bundle fm.Bundle
		require.NoError(t, json.Unmarshal([]byte(stdout), &bundle))
		library, measure := bundleResources(t, bundle)
		assert.Equal(t, []string{*library.Url}, measure.Library)
	})

	t.Run("uses the given canonical URLs", func(t *testing.T) {
		stdout, _, err := executeBuildMeasureSplit(
			"--measure-url", "https://example.com/Measure/m",
			"--library-url", "https://example.com/Library/l",
			writeMeasureFile(t))
		require.NoError(t, err)

		var bundle fm.Bundle
		require.NoError(t, json.Unmarshal([]byte(stdout), &bundle))
		library, measure := bundleResources(t, bundle)
		assert.Equal(t, "https://example.com/Library/l", *library.Url)
		assert.Equal(t, "https://example.com/Measure/m", *measure.Url)
	})

	t.Run("requires a measure file argument", func(t *testing.T) {
		_, _, err := executeBuildMeasureSplit()
		assert.EqualError(t, err, "accepts 1 arg(s), received 0")
	})

	t.Run("fails on a missing measure file", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing.yml")
		_, _, err := executeBuildMeasureSplit(missing)
		assert.EqualError(t, err, "measure file `"+missing+"` doesn't exist")
	})

	t.Run("fails on a directory", func(t *testing.T) {
		dir := t.TempDir()
		_, _, err := executeBuildMeasureSplit(dir)
		assert.EqualError(t, err, "`"+dir+"` is a directory")
	})
}
