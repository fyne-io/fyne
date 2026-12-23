package binding

import (
	"strconv"
	"strings"
	"unicode"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
)

func formatBool(in bool) (string, error) {
	return strconv.FormatBool(in), nil
}

func formatFloat(in float64) (string, error) {
	return strconv.FormatFloat(in, 'f', 6, 64), nil
}

func formatInt(in int) (string, error) {
	return strconv.FormatInt(int64(in), 10), nil
}

func formatURI(in fyne.URI) (string, error) {
	if in == nil {
		return "", nil
	}

	return in.String(), nil
}

func internalFloatToInt(val float64) (int, error) {
	return int(val), nil
}

func internalIntToFloat(val int) (float64, error) {
	return float64(val), nil
}

func parseBool(in string) (bool, error) {
	return strconv.ParseBool(in)
}

func parseFloat(in string) (float64, error) {
	return strconv.ParseFloat(in, 64)
}

func parseInt(in string) (int, error) {
	out, err := strconv.ParseInt(in, 0, 64)
	return int(out), err
}

func parseURI(in string) (fyne.URI, error) {
	return storage.ParseURI(in)
}

func stripFormatPrecision(in string) string {
	// quick exit if certainly not float
	if !strings.ContainsRune(in, 'f') {
		return in
	}

	start := -1
	end := -1
	runes := []rune(in)
	for i, r := range runes {
		switch {
		case r == '%':
			if i > 0 && start == i-1 { // ignore %%
				start = -1
			} else {
				start = i
			}
		case r == 'f':
			if start == -1 { // not part of format
				continue
			}
			end = i
		case start != -1 && unicode.IsLetter(r):
			start = -1
		}

		if end > -1 {
			break
		}
	}
	if end == -1 || end == start+1 { // no float verb, or no width/precision
		return in
	}

	sizeRunes := runes[start+1 : end]
	if len(sizeRunes) == 1 && sizeRunes[0] == '.' { // %.f fails to parse as float "."
		return string(runes[:start+1]) + string(runes[end:])
	}

	width, err := parseFloat(string(sizeRunes))
	if err != nil {
		return string(runes[:start+1]) + string(runes[end:])
	}

	if sizeRunes[0] == '.' { // formats like %.2f
		return string(runes[:start+1]) + string(runes[end:])
	}
	return string(runes[:start+1]) + strconv.Itoa(int(width)) + string(runes[end:])
}
