package main

import (
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
)

type PdfInformationShort struct {
	Title      string            `json:"title,omitempty"`
	Author     string            `json:"author,omitempty"`
	Subject    string            `json:"subject,omitempty"`
	Keywords   []string          `json:"keywords,omitempty"`
	Properties map[string]string `json:"properties,omitempty"`
	Bookmarks  bool              `json:"bookmarks,omitempty"`
	PageCount  int               `json:"pageCount,omitempty"`
}

func ToShort(p *pdfcpu.PDFInfo) *PdfInformationShort {
	return &PdfInformationShort{
		Title:      p.Title,
		Author:     p.Author,
		Subject:    p.Subject,
		Keywords:   p.Keywords,
		Properties: p.Properties,
		PageCount:  p.PageCount,
	}
}

type PdfInformation struct {
	Source           string    `json:"source"`
	Version          string    `json:"version"`
	PageCount        int       `json:"pageCount"`
	Title            string    `json:"title"`
	Author           string    `json:"author"`
	Subject          string    `json:"subject"`
	Producer         string    `json:"producer"`
	Creator          string    `json:"creator"`
	CreationDate     time.Time `json:"creationDate"`
	ModificationDate time.Time `json:"modificationDate"`
	PageMode         string    `json:"pageMode"`
	Keywords         any       `json:"keywords"`
	Properties       struct {
		Doi            string `json:"DOI"`
		License        string `json:"License"`
		PTEXFullbanner string `json:"PTEX.Fullbanner"`
		ArXivID        string `json:"arXivID"`
	} `json:"properties"`
	Tagged             bool   `json:"tagged"`
	Hybrid             bool   `json:"hybrid"`
	Linearized         bool   `json:"linearized"`
	UsingXRefStreams   bool   `json:"usingXRefStreams"`
	UsingObjectStreams bool   `json:"usingObjectStreams"`
	Watermarked        bool   `json:"watermarked"`
	Thumbnails         bool   `json:"thumbnails"`
	Form               bool   `json:"form"`
	Signatures         bool   `json:"signatures"`
	AppendOnly         bool   `json:"appendOnly"`
	Bookmarks          bool   `json:"bookmarks"`
	Names              bool   `json:"names"`
	Encrypted          bool   `json:"encrypted"`
	Permissions        int    `json:"permissions"`
	Unit               string `json:"unit"`
	Fonts              []struct {
		Prefix   string `json:"prefix"`
		Name     string `json:"name"`
		Type     string `json:"type"`
		Encoding string `json:"encoding"`
		Embedded bool   `json:"embedded"`
	} `json:"fonts"`
}
