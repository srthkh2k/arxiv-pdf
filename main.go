package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"golang.org/x/tools/blog/atom"

	"github.com/srthk29/arxiv/v1"
	"github.com/unidoc/unipdf/v4/contentstream"
)

func uploadFormHandler(w http.ResponseWriter, r *http.Request) {
	tmpl, err := template.ParseFiles("template/upload.html")
	if err != nil {
		http.Error(w, "Unable to load template", http.StatusInternalServerError)
		return
	}
	tmpl.Execute(w, nil)
}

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

// (Keep the XMPMeta, RDF, and all helper structs as defined previously)
// ...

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

func pdfInfo(f []byte, header *multipart.FileHeader) (string, error) {
	pdfinfo, err := api.PDFInfo(
		bytes.NewReader(f),
		header.Filename,
		[]string{"1"},
		true,
		nil,
	)
	if err != nil {
		return "", err
	}

	//info := ToShort(pdfinfo)

	arXivURL, ok := pdfinfo.Properties["arXivID"]
	if !ok {
		return "", errors.New("arXivID not found")
	}

	// w.Write([]byte("arXivURL found in PDFInfo: " + arXivURL + "\n\n"))

	arXivId, err := arXivIdentifer_NewerIdFormat(arXivURL)
	if err != nil {
		return "", errors.New("error parsing arXivURL")
	}

	return arXivId, nil

	// w.Write([]byte("arXivID: " + arXivId + "\n\n"))

	// id, _ := SplitArxivIDVersion(arXivId)

	// bytes, _ := json.MarshalIndent((info), "", "\t")
	// w.Write(bytes)
}

func annotations(f []byte, _ *multipart.FileHeader) ([]string, error) {
	annotations, err := api.Annotations(
		bytes.NewReader(f),
		[]string{"1"},
		nil,
	)
	if err != nil {
		return nil, err
	}
	if len(annotations) == 0 {
		return nil, errors.New("no annotations")
	}

	//bytes, _ := json.MarshalIndent(annotations, "", "\t")
	//w.Write(bytes)

	var annots []string
	for _, pgAnnots := range annotations {
		for annotType, annot := range pgAnnots {
			if annotType == model.AnnLink {
				for _, renderer := range annot.Map {
					if an, ok := renderer.(model.LinkAnnotation); ok {
						URI := strings.TrimSpace(an.URI)
						if URI != "" {
							annots = append(annots, URI)
						}
					}
				}
			}
		}
	}

	if len(annots) == 0 {
		return nil, errors.New("no annotations")
	}

	return annots, nil
}

func uploadFileHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	file, header, err := r.FormFile("pdf")
	if err != nil {
		http.Error(w, "Could not get uploaded file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	// Check extension (simple validation)
	if filepath.Ext(header.Filename) != ".pdf" {
		http.Error(w, "Only PDF files are allowed", http.StatusBadRequest)
		return
	}
	// fileNameWithoutExt := strings.TrimSuffix(header.Filename, filepath.Ext(header.Filename))

	// Read file content
	f, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, "Could not read uploaded file", http.StatusInternalServerError)
		return
	}

	// Print summary to server console
	fmt.Printf("Received PDF: %s (%d bytes)\n", header.Filename, len(f))

	/*
		w.Write([]byte("\n\nBOOKMARKS:\n"))
		if bookmarks, err := api.Bookmarks(bytes.NewReader(f), nil); err == nil {
			bytes, _ := json.MarshalIndent(bookmarks, "", "\t")
			w.Write(bytes)
		}
	*/

	// w.Write([]byte("INFO:\n"))

	/*
		Check for ArxivId
		1. PdfInfo
		2. Annotations
		3. MetaData
		4. Page 1's Content
	*/

	if arXivId, err := pdfInfo(f, header); err != nil {
		fmt.Printf("ERROR PDFINFO: %v\n", err)
	} else {
		fmt.Printf("ARXIV ID --PDFINFO-- : %s\n", arXivId)
	}

	if annots, err := annotations(f, header); err != nil {
		fmt.Printf("ERROR ANNOTATIONS: %v\n", err)
	} else {
		for _, annot := range annots {
			arXivId, err := arXivIdentifer_NewerIdFormat(annot)
			if err == nil {
				fmt.Printf("ARXIV ID --ANNOTATIONS-- : %s\n", arXivId)
				break
			}
		}
	}

	if metadata, err := ExtractMetadata(bytes.NewReader(f), header.Filename); err != nil {
		fmt.Printf("ERROR: %v\n", err)
	} else {
		bytes, err := io.ReadAll(metadata)
		if err != nil {
			fmt.Printf("ERROR: %v\n", err)
		} else {
			xmp, err := parseMetaInfo(string(bytes))
			if err != nil {
				fmt.Printf("ERROR: %v\n", err)
			} else {
				bytes, _ := json.MarshalIndent(xmp, "", "\t")
				w.Write([]byte("\n\n"))
				w.Write(bytes)
				w.Write([]byte("\n\n"))

				bytes2, _ := json.MarshalIndent(xmp.Consolidate(), "", "\t")
				w.Write([]byte("\n\n"))
				w.Write(bytes2)
				w.Write([]byte("\n\n"))
			}
		}
	}

	content, err := ExtractContent_Page1(bytes.NewReader(f), header.Filename)
	if err != nil {
		fmt.Printf("ERROR EXTRACT CONTENT PAGE 1: %v\n", err)
	} else {
		arXivId, err := parseContentStreamForArXivId(string(content))
		if err != nil {
			fmt.Printf("ERROR: %v\n", err)
		} else {
			fmt.Printf("ARXIV ID --EXTRACT CONTENT PAGE 1-- : %s\n", arXivId)

			if arXivInfo, err := ParseArxivLine(arXivId); err != nil {
				fmt.Printf("ERROR: %v\n", err)
			} else {
				fmt.Printf("arXiv: %#v\n", arXivInfo)
			}
		}
	}

	// entry, err := simpleSearch(context.Background(), arXivId)
	// _ = xml.NewEncoder(w).Encode(entry)

	if jsonFeed, err := parseArXivAtomFeed("sample_arXiv_atom_feed.xml"); err == nil {
		w.Write([]byte("\n\n"))
		w.Write([]byte(jsonFeed))
		w.Write([]byte("\n\n"))

	} else {
		fmt.Printf("ERROR: %v\n", err)
	}

	if jsonFeed, err := parseArXivAtomFeed_2("sample_arXiv_atom_feed.xml"); err == nil {
		w.Write([]byte("\n\n"))
		w.Write([]byte(jsonFeed))
		w.Write([]byte("\n\n"))

	} else {
		fmt.Printf("ERROR: %v\n", err)
	}
}

func parseArXivAtomFeed(fileName string) (string, error) {
	bytes, err := os.ReadFile(fileName)
	if err != nil {
		return "", err
	}

	feed, err := ParseArXivAtomFeed(string(bytes))
	if err != nil {
		return "", err
	}

	feedString, err := MarshalAtomFeed(feed)
	if err != nil {
		return "", err
	}

	return feedString, nil
}

func parseArXivAtomFeed_2(fileName string) (string, error) {
	bytes, err := os.ReadFile(fileName)
	if err != nil {
		return "", err
	}

	feed, err := ParseArXivAtomFeed_2(bytes)
	if err != nil {
		return "", err
	}

	feedString, err := MarshalAtomFeed_2(feed)
	if err != nil {
		return "", err
	}

	return feedString, nil
}

func parseContentStreamForArXivId(content string) (string, error) {
	parser := contentstream.NewContentStreamParser(content)

	ops, err := parser.Parse()
	if err != nil {
		return "", err
	}

	for i := len(*ops) - 1; i >= 0; i -= 1 {
		op := (*ops)[i]
		if op.Operand == "TJ" || op.Operand == "Tj" {
			for _, param := range op.Params {
				paramS := strings.TrimSpace(param.String())
				if strings.HasPrefix(paramS, "[arXiv:") || strings.HasPrefix(paramS, "arXiv:") {
					return paramS, nil
				}
			}
		}
	}

	return "", errors.New("arxiv id not found")
}

func parseContentStream(content string) string {
	parser := contentstream.NewContentStreamParser(content)

	ops, err := parser.Parse()
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return ""
	}

	var texts []string
	for _, op := range *ops {
		if op.Operand == "TJ" {
			for _, param := range op.Params {
				texts = append(texts, param.String())
			}
		}
		//fmt.Printf("Operator: %s, Args: %v, Num Args: %v\n", op.Operand, op.Params, len(op.Params))
	}

	return strings.Join(texts, "\n")
}

func ExtractContent_Page1(rs io.ReadSeeker, fileName string) ([]byte, error) {
	readers, err := ExtractContent(rs, fileName, []string{"1"})
	if err != nil {
		return nil, err
	}

	if len(readers) == 0 {
		return nil, errors.New("no reader found")
	}

	return io.ReadAll(readers[0])
}

func ExtractContent_Page1_Reader(rs io.ReadSeeker, fileName string) (io.Reader, error) {
	readers, err := ExtractContent(rs, fileName, []string{"1"})
	if err != nil {
		return nil, err
	}

	if len(readers) == 0 {
		return nil, errors.New("no reader found")
	}

	return readers[0], nil
}

func ExtractContent(rs io.ReadSeeker, fileName string, selectedPages []string) ([]io.Reader, error) {
	if rs == nil {
		return nil, errors.New("pdfcpu: ExtractContent: missing rs")
	}

	conf := model.NewDefaultConfiguration()
	conf.Cmd = model.EXTRACTCONTENT

	ctx, err := api.ReadValidateAndOptimize(rs, conf)
	if err != nil {
		return nil, err
	}

	pages, err := api.PagesForPageSelection(ctx.PageCount, selectedPages, true, true)
	if err != nil {
		return nil, err
	}

	fileName = strings.TrimSuffix(filepath.Base(fileName), ".pdf")

	var readers []io.Reader
	for p, v := range pages {
		if !v {
			continue
		}

		r, err := pdfcpu.ExtractPageContent(ctx, p)
		if err != nil {
			return nil, err
		}
		if r == nil {
			continue
		}

		readers = append(readers, r)
	}

	return readers, nil
}

func ExtractMetadata(rs io.ReadSeeker, fileName string) (io.Reader, error) {
	if rs == nil {
		return nil, errors.New("pdfcpu: ExtractMetadata: missing rs")
	}

	conf := model.NewDefaultConfiguration()
	conf.Cmd = model.EXTRACTMETADATA

	ctx, err := api.ReadValidateAndOptimize(rs, conf)
	if err != nil {
		return nil, err
	}

	mm, err := pdfcpu.ExtractMetadata(ctx)
	if err != nil {
		return nil, err
	}

	var readers []io.Reader
	if len(mm) > 0 {
		for _, m := range mm {
			readers = append(readers, m.Reader)
		}
	}

	return io.MultiReader(readers...), nil
}

func simpleSearch(ctx context.Context, arXivId string) (*atom.Entry, error) {
	resChan, cancel, err := arxiv.Search(ctx, &arxiv.Query{
		ArticleIDs: []string{arXivId},
	})
	if err != nil {
		return nil, err
	}

	for resPage := range resChan {
		if err := resPage.Err; err != nil {
			return nil, err
		}

		feed := resPage.Feed

		if len(feed.Entry) > 0 {
			return feed.Entry[0], nil
		}

		if resPage.PageNumber >= 2 {
			cancel()
		}
	}

	return nil, nil
}

func main() {
	http.HandleFunc("/", uploadFormHandler)
	http.HandleFunc("/upload", uploadFileHandler)

	fmt.Println("Server started at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
