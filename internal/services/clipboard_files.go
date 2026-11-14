package services

import (
	"fmt"
	"net/url"
	"strings"
)

// ClipboardFileRecords expands URI lists to one file per native UDMF record.
// Alternatives remain on the first record; no borrowed input is modified.
func ClipboardFileRecords(records []Record) ([]Record, error) {
	var result []Record
	for _, record := range records {
		var primary Record
		var extra []Record
		for _, rep := range record {
			if rep.Format != "text/uri-list" {
				primary = append(primary, rep)
				continue
			}
			count := 0
			for raw := range strings.SplitSeq(string(rep.Bytes), "\n") {
				line := strings.TrimSpace(raw)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				u, err := url.Parse(line)
				if err != nil || u.Scheme != "file" || u.Path == "" || strings.ContainsRune(line, 0) || strings.ContainsRune(line, '\r') {
					return nil, fmt.Errorf("ability: invalid clipboard file URI")
				}
				item := Representation{Format: rep.Format, Bytes: []byte(line)}
				if count == 0 {
					primary = append(primary, item)
				} else {
					extra = append(extra, Record{item})
				}
				count++
				if count > 512 {
					return nil, fmt.Errorf("ability: too many clipboard files")
				}
			}
			if count == 0 {
				return nil, fmt.Errorf("ability: empty clipboard file list")
			}
		}
		result = append(result, primary)
		result = append(result, extra...)
		if len(result) > 512 {
			return nil, fmt.Errorf("ability: too many clipboard records")
		}
	}
	return result, nil
}
