package resolver

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func zipWithManifest(t *testing.T, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("manifest.json")
	require.NoError(t, err)
	_, err = w.Write([]byte(content))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func TestExtractManifestFromZip(t *testing.T) {
	r := &ServerPackResolver{}

	m, err := r.extractManifestFromZip(zipWithManifest(t, `{"name":"pack","version":"1.0"}`))
	require.NoError(t, err)
	require.Equal(t, "pack", m.Name)

	_, err = r.extractManifestFromZip(zipWithManifest(t, strings.Repeat(" ", maxManifestSize+1)))
	require.ErrorContains(t, err, "larger than")
}
