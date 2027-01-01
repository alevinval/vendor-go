package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/alevinval/vendor-go/pkg/vending"
	"github.com/stretchr/testify/require"
)

type filterPreset struct {
	vending.DefaultPreset
	file  string
	force bool
}

func (p filterPreset) GetSpecFilename() string { return p.file }
func (p filterPreset) ForceFilters() bool      { return p.force }
func (p filterPreset) GetFilters() *vending.Filters {
	return vending.NewFilters().AddExtension("proto")
}

func runFilters(p vending.Preset, args ...string) (string, error) {
	cmd := NewCobraCommand(WithCommandName("vending"), WithPreset(p))
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(append([]string{"filters"}, args...))
	err := cmd.Execute()
	return out.String(), err
}

func TestGlobalFilters(t *testing.T) {
	p := &filterPreset{file: filepath.Join(t.TempDir(), "custom.yml")}
	const spec = `version: v0.4.5
preset: custom
vendor_dir: lib/
# Keep project metadata
project: example
targets: [src]
deps:
  - url: example.org/lib
    branch: main
    pinned: true
    extensions: [go]
    ignores: [test]
`
	require.NoError(t, os.WriteFile(p.file, []byte(spec), 0600))
	read := func() string {
		data, err := os.ReadFile(p.file)
		require.NoError(t, err)
		return string(data)
	}

	out, err := runFilters(p, "list")
	require.NoError(t, err)
	require.YAMLEq(t, "extensions: [proto]\ntargets: [src]", out)
	require.Equal(t, spec, read())

	args := []string{"add", "-e", "go", "--ext", "go", "-t", "pkg", "--ignores", "test"}
	_, err = runFilters(p, args...)
	require.NoError(t, err)
	edited := read()
	require.Contains(t, edited, "# Keep project metadata")
	out, err = runFilters(p, "list")
	require.NoError(t, err)
	require.YAMLEq(t, "extensions: [go, proto]\ntargets: [pkg, src]\nignores: [test]", out)
	_, err = runFilters(p, args...)
	require.NoError(t, err)
	require.Equal(t, edited, read())

	_, err = runFilters(p, "remove", "--ext", "go", "--targets", "pkg", "-i", "test")
	require.NoError(t, err)
	require.YAMLEq(t, spec, read())
	_, err = runFilters(p, "remove", "-t", "missing")
	require.NoError(t, err)
	require.YAMLEq(t, spec, read())
}

func TestInvalidFilterEditsLeaveSpecUntouched(t *testing.T) {
	p := &filterPreset{file: filepath.Join(t.TempDir(), "custom.yml")}
	_, err := runFilters(p, "add", "-e", "go")
	require.Error(t, err)
	require.NoFileExists(t, p.file)

	for _, tc := range []struct {
		spec  string
		args  []string
		force bool
	}{
		{"deps: []", []string{"add"}, false},
		{"deps: []", []string{"remove", "-i", ""}, false},
		{"deps: []", []string{"add", "-t", "src", "extra"}, false},
		{"deps: []", []string{"remove", "-e", "proto"}, false},
		{"deps: []", []string{"add", "-e", "go"}, true},
		{"targets: [", []string{"add", "-e", "go"}, false},
		{"deps: [null]", []string{"add", "-e", "go"}, false},
		{"deps: [null]", []string{"list"}, false},
		{"extensions: &shared [go]\ndeps: [{url: example.org/a, extensions: *shared}]", []string{"add", "-e", "txt"}, false},
		{"deps: []", []string{"remove", "-t", "src", "-i", " "}, false},
		{"deps: []\n---\ndeps: []", []string{"add", "-e", "go"}, false},
	} {
		p.force = tc.force
		require.NoError(t, os.WriteFile(p.file, []byte(tc.spec), 0600))
		_, err := runFilters(p, tc.args...)
		require.Error(t, err, "%v", tc.args)
		data, err := os.ReadFile(p.file)
		require.NoError(t, err)
		require.Equal(t, tc.spec, string(data))
	}
}

func TestFiltersListForcedPreset(t *testing.T) {
	p := &filterPreset{file: filepath.Join(t.TempDir(), "custom.yml"), force: true}
	const spec = "extensions: [go]\ndeps: []\n"
	require.NoError(t, os.WriteFile(p.file, []byte(spec), 0600))
	out, err := runFilters(p, "list")
	require.NoError(t, err)
	require.YAMLEq(t, "extensions: [proto]", out)
	data, err := os.ReadFile(p.file)
	require.NoError(t, err)
	require.Equal(t, spec, string(data))
}

func TestUnsafeGlobalFilterKeys(t *testing.T) {
	for name, spec := range map[string]string{
		"complex key":  "[extensions]: [go]\ndeps: []\n",
		"anchored key": "&extkey extensions: [go]\ncustom: *extkey\ndeps: []\n",
		"alias key":    "metadata: &extensions project\n*extensions: [go]\ndeps: []\n",
		"tagged key":   "!custom extensions: [go]\ndeps: []\n",
		"merge key":    "<<: {extensions: [go]}\ndeps: []\n",
	} {
		t.Run(name, func(t *testing.T) {
			p := &filterPreset{file: filepath.Join(t.TempDir(), "custom.yml")}
			for _, args := range [][]string{{"remove", "-e", "go"}, {"add", "-e", "txt"}} {
				require.NoError(t, os.WriteFile(p.file, []byte(spec), 0600))
				_, editErr := runFilters(p, args...)
				data, err := os.ReadFile(p.file)
				require.NoError(t, err)
				require.Equal(t, spec, string(data))
				require.Error(t, editErr)
			}
		})
	}
}
