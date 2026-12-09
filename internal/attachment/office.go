package attachment

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	officeOLE          = "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"
	officeZIP          = "PK\x03\x04"
	officeParserConfig = `<?xml version="1.0" encoding="UTF-8"?>
<properties>
  <parsers>
    <parser class="org.apache.tika.parser.microsoft.OfficeParser"/>
    <parser class="org.apache.tika.parser.microsoft.ooxml.OOXMLParser"/>
  </parsers>
</properties>
`
)

type officeFormat struct {
	ext, mediaType, signature string
}

var officeFormats = map[string]officeFormat{
	"data:application/msword;base64": {".doc", "application/msword", officeOLE},
	"data:application/vnd.openxmlformats-officedocument.wordprocessingml.document;base64": {".docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", officeZIP},
	"data:application/vnd.ms-excel;base64":                                                {".xls", "application/vnd.ms-excel", officeOLE},
	"data:application/vnd.openxmlformats-officedocument.spreadsheetml.sheet;base64":       {".xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", officeZIP},
}

func (e *Extractor) office(data []byte, format officeFormat) (string, Cause) {
	if !bytes.HasPrefix(data, []byte(format.signature)) {
		return "", Invalid
	}
	remaining := maxText - e.text
	if remaining <= 0 {
		return "", Limit
	}
	tempRoot, err := filepath.Abs(os.TempDir())
	if err != nil {
		return "", Failed
	}
	dir, err := os.MkdirTemp(tempRoot, "cui-attachment-")
	if err != nil {
		return "", Failed
	}
	defer os.RemoveAll(dir)
	document := filepath.Join(dir, "input"+format.ext)
	config := filepath.Join(dir, "tika-config.xml")
	if os.WriteFile(document, data, 0600) != nil || os.WriteFile(config, []byte(officeParserConfig), 0600) != nil {
		return "", Failed
	}

	// Recursive JSON exposes document type and parser failures separately
	// from text, so neither metadata nor partial parser output is forwarded.
	out, why := e.runIn(dir, "tika", nil, 4<<20, "--config="+config, "-J", "-t", "-eUTF-8", document)
	if why != success {
		return "", why
	}
	if !utf8.Valid(out) {
		return "", Invalid
	}
	var entries []map[string]json.RawMessage
	if json.Unmarshal(out, &entries) != nil || len(entries) == 0 {
		return "", Failed
	}
	var mediaType string
	if json.Unmarshal(entries[0]["Content-Type"], &mediaType) != nil || mediaType != format.mediaType {
		return "", Invalid
	}

	var result strings.Builder
	for _, entry := range entries {
		for name := range entry {
			if strings.HasPrefix(strings.ToLower(name), "x-tika:exception:") {
				return "", Failed
			}
		}
		content, present := entry["X-TIKA:content"]
		if !present {
			continue
		}
		var text string
		if json.Unmarshal(content, &text) != nil {
			return "", Failed
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if result.Len() != 0 {
			result.WriteByte('\n')
		}
		if len(text) > remaining-result.Len() {
			return "", Limit
		}
		result.WriteString(text)
	}
	return result.String(), success
}
