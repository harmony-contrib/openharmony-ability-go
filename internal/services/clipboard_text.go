package services

import "strings"

func ClipboardText(c Clipboard) (string, error) {
	records, err := c.ReadClipboard([]string{"text/plain"})
	if err != nil {
		return "", err
	}
	var values []string
	for _, r := range records {
		for _, v := range r {
			if v.Format == "text/plain" {
				values = append(values, string(v.Bytes))
				break
			}
		}
	}
	return strings.Join(values, "\n"), nil
}
func ClipboardImage(c Clipboard) ([]byte, error) {
	records, err := c.ReadClipboard([]string{"image/png"})
	if err != nil {
		return nil, err
	}
	for _, r := range records {
		for _, v := range r {
			if v.Format == "image/png" {
				return v.Bytes, nil
			}
		}
	}
	return nil, nil
}
