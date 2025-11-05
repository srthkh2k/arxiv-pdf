package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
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

var ErrArxivIdNotFound = errors.New("arXivId not found")
var ErrNoAnnotations = errors.New("no annotations found")

func GetArxivIdFromPdfInfo(fileBytes []byte, fileName string) (string, error) {
	pdfinfo, err := api.PDFInfo(
		bytes.NewReader(fileBytes),
		fileName,
		[]string{"1"},
		true,
		nil,
	)
	if err != nil {
		return "", err
	}

	arXivURL, ok := pdfinfo.Properties["arXivID"]
	if !ok {
		return "", ErrArxivIdNotFound
	}

	arXivId, err := arXivIdentifer_NewerIdFormat(arXivURL)
	if err != nil {
		return "", ErrArxivIdNotFound
	}

	return arXivId, nil
}

func GetArxivIdFromAnnotations(fileBytes []byte, _ string) (string, error) {
	annots, err := LinkAnnotationsForPageNums(fileBytes, []string{"1"})
	if err != nil {
		return "", err
	}

	for _, annot := range annots {
		if arXivId, err := arXivIdentifer_NewerIdFormat(annot); err == nil {
			return arXivId, nil
		}
	}

	return "", ErrArxivIdNotFound
}

func LinkAnnotationsForPageNums(fileBytes []byte, pageNums []string) ([]string, error) {
	annotations, err := api.Annotations(
		bytes.NewReader(fileBytes),
		pageNums,
		nil,
	)
	if err != nil {
		return nil, err
	}

	if len(annotations) == 0 {
		return nil, ErrNoAnnotations
	}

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
		return nil, ErrNoAnnotations
	}

	return annots, nil
}

func GetArxivIdFromMetadata(fileBytes []byte, fileName string) (string, error) {
	metadata, err := ExtractMetadata(bytes.NewReader(fileBytes), fileName)
	if err != nil {
		return "", err
	}

	bytes, err := io.ReadAll(metadata)
	if err != nil {
		return "", err
	}

	xmp, err := parseMetaInfo(string(bytes))
	if err != nil {
		return "", err
	}

	consolidatedMetadata := xmp.Consolidate()

	arXivURL := strings.TrimSpace(consolidatedMetadata.Identifier)
	if arXivURL == "" {
		return "", ErrArxivIdNotFound
	}

	arXivId, err := arXivIdentifer_NewerIdFormat(arXivURL)
	if err != nil {
		return "", ErrArxivIdNotFound
	}

	return arXivId, nil
}

func GetArxivIdFromPage1Content(fileBytes []byte, fileName string) (string, error) {
	content, err := ExtractContent_Page1(bytes.NewReader(fileBytes), fileName)
	if err != nil {
		return "", err
	}

	arXivInfoLine, err := parseContentStreamForArXivId(string(content))
	if err != nil {
		return "", ErrArxivIdNotFound
	}

	arXivInfo, err := ParseArxivLine(arXivInfoLine)
	if err != nil {
		return "", ErrArxivIdNotFound
	}

	return arXivInfo.IDVersion(), nil
}

func GetArXivId(f []byte, fileName string) (string, error) {
	if arXivId, err := GetArxivIdFromPdfInfo(f, fileName); err == nil {
		return arXivId, nil
	}

	if arXivId, err := GetArxivIdFromAnnotations(f, fileName); err == nil {
		return arXivId, nil

	}

	if arXivId, err := GetArxivIdFromMetadata(f, fileName); err == nil {
		return arXivId, nil
	}

	if arXivId, err := GetArxivIdFromPage1Content(f, fileName); err == nil {
		return arXivId, nil
	}

	return "", ErrArxivIdNotFound
}

func GetArXivId_2(f []byte, fileName string) (string, error) {
	extractors := []func([]byte, string) (string, error){
		GetArxivIdFromPdfInfo,
		GetArxivIdFromAnnotations,
		GetArxivIdFromMetadata,
		GetArxivIdFromPage1Content,
	}

	for _, extractor := range extractors {
		if arXivId, err := extractor(f, fileName); err == nil {
			return arXivId, nil
		}
	}

	return "", ErrArxivIdNotFound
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

	arXivId, err := GetArXivId_2(f, header.Filename)
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
		fmt.Fprintf(w, "ERROR: %v\n", err)
	} else {
		fmt.Printf("ARXIV ID: %s\n", arXivId)
		fmt.Fprintf(w, "ARXIV ID: %s\n", arXivId)
	}

	q := &arxiv.Query{
		ArticleIDs: []string{arXivId},
	}
	bytes, err := arxiv.Search(context.Background(), q)
	if err != nil {
		fmt.Printf("ERROR ARXIV DETAILS: %v\n", err)
		fmt.Fprintf(w, "ERROR ARXIV DETAILS: %v\n", err)
	} else {
		if feed, err := ParseArXivAtomFeed(string(bytes)); err == nil {
			feedStr, _ := MarshalAtomFeed(feed)
			w.Write([]byte("\n\n"))
			w.Write([]byte(feedStr))
			w.Write([]byte("\n\n"))
		}
	}

	// entry, err := simpleSearch(context.Background(), arXivId)
	// _ = xml.NewEncoder(w).Encode(entry)

	/*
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

		if jsonFeed, err := parseArXivAtomFeed("sample_search_query_atom_feed.xml"); err == nil {
			w.Write([]byte("\n\n"))
			w.Write([]byte(jsonFeed))
			w.Write([]byte("\n\n"))

		} else {
			fmt.Printf("ERROR: %v\n", err)
		}
	*/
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

func simpleSearchAsync(ctx context.Context, arXivId string) (*atom.Entry, error) {
	resChan, cancel, err := arxiv.SearchAsync(ctx, &arxiv.Query{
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
