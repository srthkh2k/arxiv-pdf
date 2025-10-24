package main

import (
	"encoding/json"
	"encoding/xml"

	"github.com/mmcdole/gofeed"
	"golang.org/x/tools/blog/atom"
)

type ArxivFeed struct {
	atom.Feed

	// Custom fields with full XML path and namespace prefix
	TotalResults int `xml:"http://a9.com/-/spec/opensearch/1.1/ totalResults"`
	StartIndex   int `xml:"http://a9.com/-/spec/opensearch/1.1/ startIndex"`
	ItemsPerPage int `xml:"http://a9.com/-/spec/opensearch/1.1/ itemsPerPage"`

	// Entries with additional Arxiv metadata
	Entries []ArxivEntry `xml:"entry"`
}

type ArxivEntry struct {
	atom.Entry

	Authors         []atom.Person `xml:"author"`
	Categories      []Category    `xml:"category"`
	ArxivComment    string        `xml:"http://arxiv.org/schemas/atom comment"`
	ArxivJournalRef string        `xml:"http://arxiv.org/schemas/atom journal_ref"`
	PrimaryCategory Category      `xml:"http://arxiv.org/schemas/atom primary_category"`
}

type Category struct {
	Term   string `xml:"term,attr"`
	Scheme string `xml:"scheme,attr,omitempty"`
}

func ParseArXivAtomFeed_2(bytes []byte) (*ArxivFeed, error) {
	var feed ArxivFeed
	if err := xml.Unmarshal(bytes, &feed); err != nil {
		return nil, err
	}

	return &feed, nil
}

func MarshalAtomFeed_2(feed *ArxivFeed) (string, error) {
	bytes, err := json.MarshalIndent(feed, "", "\t")
	if err != nil {
		return "", err
	}

	return string(bytes), nil
}

func ParseArXivAtomFeed(text string) (*gofeed.Feed, error) {
	fp := gofeed.NewParser()

	feed, err := fp.ParseString(text)
	if err != nil {
		return nil, err
	}

	return feed, nil
}

func MarshalAtomFeed(feed *gofeed.Feed) (string, error) {
	bytes, err := json.MarshalIndent(feed, "", "\t")
	if err != nil {
		return "", err
	}

	return string(bytes), nil
}
