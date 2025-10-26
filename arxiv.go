package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
)

var (
	NEWER_FORMAT_REGEXP = regexp.MustCompile(`https?://arxiv\.org/abs/(\d{4}\.\d{5}(v\d+)?)`)
	OLDER_FORMAT_REGEXP = regexp.MustCompile(`https?://arxiv\.org/abs/([a-z\-]+(?:\.[A-Z]{2})?/\d{7}(?:v\d+)?)`)
	BOTH_FORMAT_REGEXP  = regexp.MustCompile(`https?://arxiv\.org/abs/((?:\d{4}\.\d{5}|[a-z\-]+(?:\.[A-Z]{2})?/\d{7})(?:v\d+)?)`)
)

func arXivIdentifer_NewerIdFormat(text string) (string, error) {
	match := NEWER_FORMAT_REGEXP.FindStringSubmatch(text)

	if len(match) > 1 {
		return match[1], nil
	}

	return "", errors.New("No arXiv ID found")
}

func arXivIdentifer_OlderIdFormat(text string) (string, error) {
	match := OLDER_FORMAT_REGEXP.FindStringSubmatch(text)

	if len(match) > 1 {
		return match[1], nil
	}

	return "", errors.New("No arXiv ID found")
}

func arXivIdentifer(text string) (string, error) {
	match := BOTH_FORMAT_REGEXP.FindStringSubmatch(text)
	if len(match) > 1 {
		return match[1], nil
	}

	return "", errors.New("No arXiv ID found")
}

func SplitArxivIDVersion(arxivID string) (id string, version string) {
	// Find the last 'v' and check if it's a version suffix
	lastV := -1
	for i := len(arxivID) - 1; i >= 0; i-- {
		if arxivID[i] == 'v' {
			lastV = i
			break
		}
	}

	if lastV != -1 && lastV < len(arxivID)-1 {
		// Check if all characters after 'v' are digits
		isDigits := true
		for _, r := range arxivID[lastV+1:] {
			if !unicode.IsDigit(r) {
				isDigits = false
				break
			}
		}
		if isDigits {
			id = arxivID[:lastV]
			version = arxivID[lastV:]
			return
		}
	}

	// No valid version suffix
	return arxivID, ""
}

func SplitArxivIDVersion_2(arxivID string) (id string, version string) {
	re := regexp.MustCompile(`^(.*?)(v\d+)?$`)
	match := re.FindStringSubmatch(arxivID)

	if len(match) >= 2 {
		id = match[1]
	}
	if len(match) == 3 {
		version = match[2] // may be empty
	}
	return
}

type ArxivInfo struct {
	ID        string
	Version   string
	Category  string
	Published time.Time
}

func (a *ArxivInfo) IDVersion() string {
	return a.ID + a.Version
}

func ParseArxivLine(line string) (*ArxivInfo, error) {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "[")
	line = strings.TrimSuffix(line, "]")

	// Strip "arXiv:" prefix if present
	line = strings.TrimPrefix(line, "arXiv:")

	// Split around the square brackets to isolate the category
	startBracket := strings.Index(line, "[")
	endBracket := strings.Index(line, "]")
	if startBracket == -1 || endBracket == -1 || endBracket < startBracket {
		return nil, fmt.Errorf("category brackets not found")
	}

	idAndVersion := strings.TrimSpace(line[:startBracket])
	category := strings.TrimSpace(line[startBracket+1 : endBracket])
	dateStr := strings.TrimSpace(line[endBracket+1:])

	// Split ID and version
	var id, version string
	if vIdx := strings.Index(idAndVersion, "v"); vIdx != -1 {
		id = idAndVersion[:vIdx]
		version = idAndVersion[vIdx:]
	} else {
		id = idAndVersion
	}

	// Parse date
	published, err := time.Parse("2 Jan 2006", dateStr)
	if err != nil {
		return nil, fmt.Errorf("failed to parse date %q: %w", dateStr, err)
	}

	return &ArxivInfo{
		ID:        id,
		Version:   version,
		Category:  category,
		Published: published,
	}, nil
}
