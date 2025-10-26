package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"

	"github.com/mmcdole/gofeed"
	"github.com/mmcdole/gofeed/atom"
	xatom "golang.org/x/tools/blog/atom"
)

type ArxivFeed struct {
	xatom.Feed

	// Custom fields with full XML path and namespace prefix
	TotalResults int `xml:"http://a9.com/-/spec/opensearch/1.1/ totalResults"`
	StartIndex   int `xml:"http://a9.com/-/spec/opensearch/1.1/ startIndex"`
	ItemsPerPage int `xml:"http://a9.com/-/spec/opensearch/1.1/ itemsPerPage"`

	// Entries with additional Arxiv metadata
	Entries []ArxivEntry `xml:"entry"`
}

type ArxivEntry struct {
	xatom.Entry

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

type MyCustomAtomTranslator struct {
	defaultTranslator *gofeed.DefaultAtomTranslator
}

func NewMyCustomAtomTranslator() *MyCustomAtomTranslator {
	t := &MyCustomAtomTranslator{}
	t.defaultTranslator = &gofeed.DefaultAtomTranslator{}
	return t
}

func (ct *MyCustomAtomTranslator) Translate(feed any) (*gofeed.Feed, error) {
	atom, found := feed.(*atom.Feed)
	if !found {
		return nil, fmt.Errorf("Feed did not match expected type of *rss.Feed")
	}

	f, err := ct.defaultTranslator.Translate(atom)
	if err != nil {
		return nil, err
	}
	f.Links = ct.translateFeedLinks(atom)

	guidLinks := make(map[string][]string, len(atom.Entries))
	for _, entry := range atom.Entries {
		guidLinks[entry.ID] = ct.translateItemLinks(entry)
	}

	for _, item := range f.Items {
		if links, ok := guidLinks[item.GUID]; ok {
			item.Links = links
		}
	}

	return f, nil
}

func (ct *MyCustomAtomTranslator) translateFeedLinks(atom *atom.Feed) (links []string) {
	for _, l := range atom.Links {
		if l.Rel == "" || l.Rel == "alternate" || l.Rel == "self" || l.Rel == "related" {
			links = append(links, l.Href)
		}
	}
	return
}

func (ct *MyCustomAtomTranslator) translateItemLinks(entry *atom.Entry) (links []string) {
	for _, l := range entry.Links {
		if l.Rel == "" || l.Rel == "alternate" || l.Rel == "self" || l.Rel == "related" {
			links = append(links, l.Href)
		}
	}
	return
}

func ParseArXivAtomFeed(text string) (*gofeed.Feed, error) {
	fp := gofeed.NewParser()
	fp.AtomTranslator = NewMyCustomAtomTranslator()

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
