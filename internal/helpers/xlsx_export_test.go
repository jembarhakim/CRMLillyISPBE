package helpers

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestBuildSimpleXLSXProducesValidZipAndSheet(t *testing.T) {
	data, err := BuildSimpleXLSX(
		"Produktivitas",
		[]string{"Teknisi", "Total WO", "SLA %"},
		[][]string{{"Budi & Rekan", "12", "91.7%"}},
	)
	if err != nil {
		t.Fatalf("BuildSimpleXLSX() error = %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip.NewReader() error = %v", err)
	}

	var sheetXML string
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open sheet1.xml: %v", err)
			}
			raw, _ := io.ReadAll(rc)
			rc.Close()
			sheetXML = string(raw)
		}
	}

	if sheetXML == "" {
		t.Fatalf("xl/worksheets/sheet1.xml missing in generated xlsx")
	}
	if !strings.Contains(sheetXML, "Budi &amp; Rekan") {
		t.Fatalf("expected XML-escaped cell text in sheet1.xml, got: %s", sheetXML)
	}
	if !strings.Contains(sheetXML, `s="1"`) {
		t.Fatalf("expected styled header row in sheet1.xml")
	}
}

