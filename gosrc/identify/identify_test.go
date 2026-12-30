package identify

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

const ZERO_BYTE_SHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

//go:embed identify_test.yaml
var raw_test_data []byte

func loadCartFile(t *testing.T, sha256 string) []byte {
	data, err := fileManager.DownloadFileBytes(sha256)
	if err != nil {
		t.Fatalf("FileManager could not download the hash %s with error %v", sha256, err)
	}
	return data
}

func dbgMismatch(t *testing.T, got, expected string, identified Identified) {
	t.Errorf("incorrect format, expected '%v' but got '%v'", expected, got)
	for _, magic := range identified.Magics {
		t.Errorf("magic: %v", magic)
	}
	for _, mime := range identified.Mimes {
		t.Errorf("mime: %v", mime)
	}
}

func testMatches(t *testing.T, sha256, exp_id, exp_ext, exp_magic, exp_mime string) {
	var data []byte
	switch sha256 {
	case ZERO_BYTE_SHA256:
		data = []byte{}
	case "":
		t.Fatalf("Provided an empty sha256, other values were exp_id: %s, exp_ext: %s, exp_magic: %s, exp_mime: %s", exp_id, exp_ext, exp_magic, exp_mime)
	default:
		data = loadCartFile(t, sha256)
	}

	uncartedTempFile, err := os.CreateTemp("", sha256)
	if err != nil {
		t.Fatalf("Failed to create the temporary file %s with error %s", sha256, err.Error())
	}
	defer uncartedTempFile.Close()
	defer os.Remove(uncartedTempFile.Name())
	if err != nil {
		t.Fatalf("Unable to open file with sha256 %s", sha256)
	}
	_, err = uncartedTempFile.Write(data)
	if err != nil {
		t.Fatalf("Unable to write bytes to the temp file for path %s", uncartedTempFile.Name())
	}

	id, err := cfg.Find(uncartedTempFile.Name())
	if err != nil {
		t.Fatalf("For file '%v' -%v-%v error - %v", sha256, exp_id, exp_ext, err)
	}
	if id.FileFormat != exp_id {
		dbgMismatch(t, id.FileFormat, exp_id, id)
	}
	if id.FileExtension != exp_ext {
		t.Errorf("bad extension: %v vs %v", id.FileExtension, exp_ext)
	}
	if exp_magic != "" && id.Magic != exp_magic {
		t.Errorf("bad magic: %v vs %v", id.Magic, exp_magic)
	}
	if exp_mime != "" && id.Mime != exp_mime {
		t.Errorf("bad mime: %v vs %v", id.Mime, exp_mime)
	}
}

type IdentifyTestData struct {
	Identify_Tests []struct {
		Sha256             string
		File_Format        string
		File_Format_Legacy string
		File_Extension     string
		Magic              string
		Mime               string
	}
}

func TestIdentifyAllFiles(t *testing.T) {
	test_data := IdentifyTestData{}
	err := yaml.Unmarshal(raw_test_data, &test_data)
	if err != nil {
		t.Fatalf("Failed to parse test data with error '%v'.", err)
	}

	for _, tc := range test_data.Identify_Tests {
		t.Logf("Testing file '%v'", tc.Sha256)
		testMatches(t, tc.Sha256, tc.File_Format, tc.File_Extension, tc.Magic, tc.Mime)
	}
}

// writeZip creates a zip file with the given entries, in order.
func writeZip(t *testing.T, entries [][2]string) string {
	path := filepath.Join(t.TempDir(), "test.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for _, e := range entries {
		// Store uncompressed so tests can corrupt entry data in place.
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e[0], Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestZipIdentEpub(t *testing.T) {
	epub := writeZip(t, [][2]string{
		{"mimetype", "application/epub+zip"},
		{"META-INF/container.xml", "<container/>"},
		{"OEBPS/content.opf", "<package/>"},
	})
	if got := zipIdent(nil, epub, "", "", "archive/zip", "archive/zip"); got != "document/epub" {
		t.Errorf("epub identified as %q, want document/epub", got)
	}
	if _, ok := cfg.Id_Mappings_Map["document/epub"]; !ok {
		t.Errorf("document/epub has no id mapping")
	}

	// A jar with a mimetype entry that is not EPUB must stay a jar.
	jar := writeZip(t, [][2]string{
		{"mimetype", "application/java-archive"},
		{"META-INF/MANIFEST.MF", "Manifest-Version: 1.0\n"},
	})
	if got := zipIdent(nil, jar, "", "", "archive/zip", "archive/zip"); got != "java/jar" {
		t.Errorf("jar identified as %q, want java/jar", got)
	}

	// An unreadable (bad checksum) mimetype entry must not change the result.
	corrupt := writeZip(t, [][2]string{
		{"mimetype", "application/epub+zip"},
		{"META-INF/MANIFEST.MF", "Manifest-Version: 1.0\n"},
	})
	data, err := os.ReadFile(corrupt)
	if err != nil {
		t.Fatal(err)
	}
	// Keep the content valid but break every stored copy of its CRC-32.
	crc := make([]byte, 4)
	binary.LittleEndian.PutUint32(crc, crc32.ChecksumIEEE([]byte("application/epub+zip")))
	data = bytes.ReplaceAll(data, crc, []byte{0, 0, 0, 0})
	if err := os.WriteFile(corrupt, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := zipIdent(nil, corrupt, "", "", "archive/zip", "archive/zip"); got != "java/jar" {
		t.Errorf("jar with corrupt mimetype identified as %q, want java/jar", got)
	}
}

func TestZipIdentOdf(t *testing.T) {
	// ODF containers contain META-INF/manifest.xml but must not be
	// identified as jars; the "mimetype" entry declares the real type.
	cases := []struct {
		mimetype string
		want     string
	}{
		{"application/vnd.oasis.opendocument.text", "document/odt/text"},
		{"application/vnd.oasis.opendocument.spreadsheet", "document/odt/spreadsheet"},
		{"application/vnd.oasis.opendocument.presentation", "document/odt/presentation"},
		{"application/vnd.oasis.opendocument.graphics", "document/odt/graphics"},
		{"application/vnd.oasis.opendocument.text-template", "document/odt/text"},
	}
	for _, tc := range cases {
		odf := writeZip(t, [][2]string{
			{"mimetype", tc.mimetype},
			{"META-INF/manifest.xml", "<manifest/>"},
			{"content.xml", "<document/>"},
		})
		if got := zipIdent(nil, odf, "", "", "archive/zip", "archive/zip"); got != tc.want {
			t.Errorf("odf %q identified as %q, want %q", tc.mimetype, got, tc.want)
		}
		if _, ok := cfg.Id_Mappings_Map[tc.want]; !ok {
			t.Errorf("%s has no id mapping", tc.want)
		}
	}
}
