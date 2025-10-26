package main

import (
	"encoding/xml"
	"strings"
)

/*
type XMPMeta struct {
	XMLName xml.Name `xml:"xmpmeta"`
	RDF     RDF      `xml:"RDF"`
}

type RDF struct {
	XMLName      xml.Name      `xml:"RDF"`
	Descriptions []Description `xml:"Description"`
}

type Description struct {
	// --- Dublin Core fields ---
	Title     AltValue `xml:"title>Alt"`
	Creator   SeqValue `xml:"creator>Seq"`
	Publisher BagValue `xml:"publisher>Bag"`
	Format    string   `xml:"format"`
	Language  BagValue `xml:"language>Bag"`

	// --- PDF/XMP fields ---
	PDFProducer  string `xml:"Producer"`
	PDFVersion   string `xml:"PDFVersion"`
	CreateDate   string `xml:"CreateDate"`
	ModifyDate   string `xml:"ModifyDate"`
	MetadataDate string `xml:"MetadataDate"`
	DocumentID   string `xml:"DocumentID"`
	InstanceID   string `xml:"InstanceID"`
}

type AltValue struct {
	Items []LangValue `xml:"li"`
}

type SeqValue struct {
	Items []string `xml:"li"`
}

type BagValue struct {
	Items []string `xml:"li"`
}

type LangValue struct {
	Lang  string `xml:"lang,attr"`
	Value string `xml:",chardata"`
}
*/

// The root XMP container. We largely ignore this and focus on the RDF content.
type XMPMeta struct {
	XMLName xml.Name `xml:"xmpmeta"`
	RDF     RDF      `xml:"RDF"`
}

// The RDF container.
type RDF struct {
	XMLName      xml.Name      `xml:"RDF"`
	Descriptions []Description `xml:"Description"`
}

// Represents an rdf:Description block.
type Description struct {
	XMLName      xml.Name `xml:"Description"`
	About        string   `xml:"rdf:about,attr"`
	Title        *Title   `xml:"http://purl.org/dc/elements/1.1/ title,omitempty"`           // dc:title
	Creators     *Creator `xml:"http://purl.org/dc/elements/1.1/ creator,omitempty"`         // dc:creator
	Publisher    string   `xml:"http://purl.org/dc/elements/1.1/ publisher,attr,omitempty"`  // dc:publisher
	Identifier   string   `xml:"http://purl.org/dc/elements/1.1/ identifier,attr,omitempty"` // dc:identifier
	MetadataDate string   `xml:"http://ns.adobe.com/xap/1.0/ MetadataDate,attr,omitempty"`   // xmp:MetadataDate
	Producer     string   `xml:"http://ns.adobe.com/pdf/1.3/ Producer,attr,omitempty"`       // pdf:Producer
	CreatorTool  string   `xml:"http://ns.adobe.com/xap/1.0/ CreatorTool,attr,omitempty"`    // xmp:CreatorTool
	Rights       *Rights  `xml:"http://purl.org/dc/elements/1.1/ rights,omitempty"`          // dc:rights
	Subject      *Subject `xml:"http://purl.org/dc/elements/1.1/ subject,omitempty"`         // dc:subject
}

// dc:title structure
type Title struct {
	XMLName xml.Name `xml:"title"`
	Alt     Alt      `xml:"Alt"`
}

// rdf:Alt structure
type Alt struct {
	XMLName xml.Name `xml:"Alt"`
	Li      Li       `xml:"li"`
}

// rdf:li structure (for title)
type Li struct {
	XMLName xml.Name `xml:"li"`
	Lang    string   `xml:"xml:lang,attr"`
	Text    string   `xml:",chardata"`
}

// dc:creator structure
type Creator struct {
	XMLName xml.Name `xml:"creator"`
	Seq     Seq      `xml:"Seq"`
}

// rdf:Seq structure (for multiple creators/subjects)
type Seq struct {
	XMLName xml.Name `xml:"Seq"`
	Lis     []Li     `xml:"li"` // Re-uses the Li struct for the creator names
}

// dc:rights structure
type Rights struct {
	XMLName xml.Name `xml:"rights"`
	Alt     Alt      `xml:"Alt"` // Re-uses the Alt structure
}

// dc:subject structure
type Subject struct {
	XMLName xml.Name `xml:"subject"`
	Seq     Seq      `xml:"Seq"` // Re-uses the Seq structure
}

type Metadata struct {
	Title        string
	Creators     []string
	Publisher    string
	Identifier   string
	Rights       string
	Subjects     []string
	MetadataDate string
	CreatorTool  string
	Producer     string
}

// StripXPacket removes the <?xpacket begin="..."> and <?xpacket end="..."> wrappers
// from an XMP metadata packet. It works even if the ID or attributes vary.
func stripXPacket(data string) string {
	// Remove optional BOMs and trim whitespace
	data = strings.TrimSpace(data)

	// Find and remove opening <?xpacket ...?>
	if startIdx := strings.Index(data, "<?xpacket"); startIdx != -1 {
		if endIdx := strings.Index(data[startIdx:], "?>"); endIdx != -1 {
			// Skip past the closing '?>'
			data = data[startIdx+endIdx+2:]
		}
	}

	// Remove trailing <?xpacket end="...">
	if endIdx := strings.LastIndex(data, "<?xpacket end="); endIdx != -1 {
		data = data[:endIdx]
	}

	return strings.TrimSpace(data)
}

func parseMetaInfo(data string) (*XMPMeta, error) {
	// Strip xpacket wrappers (optional)
	data = stripXPacket(data)

	var xmp XMPMeta
	decoder := xml.NewDecoder(strings.NewReader(data))
	decoder.Strict = false // ignore unknown namespaces

	if err := decoder.Decode(&xmp); err != nil {
		return nil, err
	}

	return &xmp, nil
}

// The new method to consolidate the data from multiple Description tags
func (x *XMPMeta) Consolidate() Metadata {
	m := Metadata{
		Creators: []string{},
		Subjects: []string{},
	}

	for _, desc := range x.RDF.Descriptions {
		// Title
		if desc.Title != nil {
			m.Title = desc.Title.Alt.Li.Text
		}

		// Creators (Append all creators found across all tags)
		if desc.Creators != nil {
			for _, li := range desc.Creators.Seq.Lis {
				m.Creators = append(m.Creators, li.Text)
			}
		}

		// Publisher
		if desc.Publisher != "" {
			m.Publisher = desc.Publisher
		}

		// Identifier
		if desc.Identifier != "" {
			m.Identifier = desc.Identifier
		}

		// Rights
		if desc.Rights != nil {
			m.Rights = desc.Rights.Alt.Li.Text
		}

		// Subjects (Append all subjects found)
		if desc.Subject != nil {
			for _, li := range desc.Subject.Seq.Lis {
				m.Subjects = append(m.Subjects, li.Text)
			}
		}

		// XMP/PDF-specific fields
		if desc.MetadataDate != "" {
			m.MetadataDate = desc.MetadataDate
		}
		if desc.CreatorTool != "" {
			m.CreatorTool = desc.CreatorTool
		}
		if desc.Producer != "" {
			m.Producer = desc.Producer
		}
	}

	return m
}
