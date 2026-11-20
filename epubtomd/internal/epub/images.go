package epub

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

type containerXML struct {
	XMLName   xml.Name   `xml:"container"`
	RootFiles []rootFile `xml:"rootfiles>rootfile"`
}

type rootFile struct {
	FullPath string `xml:"full-path,attr"`
}

type opfPackage struct {
	XMLName   xml.Name     `xml:"package"`
	Manifest  opfManifest  `xml:"manifest"`
}

type opfManifest struct {
	Items []opfItem `xml:"item"`
}

type opfItem struct {
	ID        string `xml:"id,attr"`
	Href      string `xml:"href,attr"`
	MediaType string `xml:"media-type,attr"`
}

func parseManifest(zr *zip.ReadCloser) (string, map[string]manifestItem, error) {
	// Find container.xml
	var container *zip.File
	for _, f := range zr.File {
		if f.Name == "META-INF/container.xml" {
			container = f
			break
		}
	}
	if container == nil {
		return "", nil, fmt.Errorf("META-INF/container.xml not found")
	}

	cdata, err := readZipFile(container)
	if err != nil {
		return "", nil, err
	}

	var c containerXML
	if err := xml.Unmarshal(cdata, &c); err != nil {
		return "", nil, fmt.Errorf("failed to parse container.xml: %w", err)
	}
	if len(c.RootFiles) == 0 {
		return "", nil, fmt.Errorf("no rootfile found")
	}

	opfPath := c.RootFiles[0].FullPath
	manifestDir := ""
	if idx := strings.LastIndex(opfPath, "/"); idx >= 0 {
		manifestDir = opfPath[:idx]
	}

	// Find and parse OPF
	var opfFile *zip.File
	for _, f := range zr.File {
		if f.Name == opfPath {
			opfFile = f
			break
		}
	}
	if opfFile == nil {
		return "", nil, fmt.Errorf("opf file not found: %s", opfPath)
	}

	opfData, err := readZipFile(opfFile)
	if err != nil {
		return "", nil, err
	}

	var pkg opfPackage
	if err := xml.Unmarshal(opfData, &pkg); err != nil {
		return "", nil, fmt.Errorf("failed to parse opf: %w", err)
	}

	m := make(map[string]manifestItem, len(pkg.Manifest.Items))
	for _, item := range pkg.Manifest.Items {
		zipPath := item.Href
		if manifestDir != "" {
			zipPath = manifestDir + "/" + item.Href
		}
		m[item.Href] = manifestItem{
			ID:        item.ID,
			Href:      item.Href,
			MediaType: item.MediaType,
			ZipPath:   zipPath,
		}
	}

	return manifestDir, m, nil
}

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}
