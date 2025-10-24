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
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"golang.org/x/tools/blog/atom"

	"github.com/orijtech/arxiv/v1"
	arxiv_forked "github.com/srthk29/arxiv/v1"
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

	// Read file content
	f, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, "Could not read uploaded file", http.StatusInternalServerError)
		return
	}

	// Print summary to server console
	fmt.Printf("Received PDF: %s (%d bytes)\n", header.Filename, len(f))

	w.Write([]byte("INFO:\n"))
	if pdfinfo, err := api.PDFInfo(bytes.NewReader(f), header.Filename, []string{"1"}, true, nil); err == nil {
		info := ToShort(pdfinfo)
		if arXivURL, ok := info.Properties["arXivID"]; ok {
			w.Write([]byte("arXivURL found in PDFInfo: " + arXivURL + "\n\n"))

			if arXivId, err := arXivIdentifer_NewerIdFormat(arXivURL); err == nil {
				w.Write([]byte("arXivID: " + arXivId + "\n\n"))

				id, _ := SplitArxivIDVersion(arXivId)
				if entry, err := simpleSearch(context.Background(), id); err == nil {
					w.Write([]byte("\n\n"))
					_ = json.NewEncoder(w).Encode(entry)
					w.Write([]byte("\n\n"))
				} else {
					fmt.Printf("ERROR: %v\n", err)
				}

				if entry, err := simpleSearch_Forked(context.Background(), id); err == nil {
					w.Write([]byte("\n\n"))
					_ = json.NewEncoder(w).Encode(entry)
					w.Write([]byte("\n\n"))
				} else {
					fmt.Printf("ERROR: %v\n", err)
				}

				if req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://export.arxiv.org/api/query?id_list="+id, nil); err == nil {
					client := http.Client{}

					resp, err := client.Do(req)
					if err != nil {
						fmt.Printf("ERROR: %v\n", err)
					} else {
						if bytes, err := io.ReadAll(resp.Body); err == nil {
							feed := new(atom.Feed)
							if err := xml.Unmarshal(bytes, feed); err == nil {
								if data, err := xml.Marshal(feed); err == nil {
									w.Write([]byte("\n\n"))
									w.Write(data)
									w.Write([]byte("\n\n"))
								}
							} else {
								fmt.Printf("ERROR: %v\n", err)
							}

							/*
								if _, err = io.Copy(w, resp.Body); err != nil {
									fmt.Printf("ERROR: %v\n", err)
								}
							*/
						}
						resp.Body.Close()
					}
				}
			}
		}
		bytes, _ := json.MarshalIndent((info), "", "\t")
		w.Write(bytes)
	}

	/*
		w.Write([]byte("\n\nBOOKMARKS:\n"))
		if bookmarks, err := api.Bookmarks(bytes.NewReader(f), nil); err == nil {
			bytes, _ := json.MarshalIndent(bookmarks, "", "\t")
			w.Write(bytes)
		}
	*/

	w.Write([]byte("\n\nANNOTATIONS:\n"))
	if annotations, err := api.Annotations(bytes.NewReader(f), []string{"1"}, nil); err == nil && len(annotations) > 0 {
		//bytes, _ := json.MarshalIndent(annotations, "", "\t")
		//w.Write(bytes)
		for _, pgAnnots := range annotations {
			for annotType, annot := range pgAnnots {
				if annotType == model.AnnLink {
					for _, renderer := range annot.Map {
						if an, ok := renderer.(model.LinkAnnotation); ok {
							URI := strings.TrimSpace(an.URI)
							if URI != "" {
								w.Write([]byte(an.URI))
								w.Write([]byte("\n"))
							}
						}
					}
				}
			}
		}
	}

	// fileNameWithoutExt := strings.TrimSuffix(header.Filename, filepath.Ext(header.Filename))

	/*
		if err := api.ExtractMetadata(bytes.NewReader(f), "META/", header.Filename, nil); err == nil {
			fs, err := os.ReadDir("META/")
			if err != nil {
				fmt.Printf("ERROR: %v\n", err)
				//return nil, err
			}

			for _, f := range fs {
				if !f.IsDir() && strings.HasPrefix(f.Name(), fileNameWithoutExt) {
					if bytes, err := os.ReadFile("META/" + f.Name()); err == nil {
						w.Write(bytes)
					} else {
						fmt.Printf("ERROR: %v\n", err)
					}
					break
				}
			}
		}
	*/
	if metadata, err := ExtractMetadata(bytes.NewReader(f), header.Filename); err == nil {
		w.Write([]byte("\n\n"))
		if _, err := io.Copy(w, metadata); err != nil {
			fmt.Printf("ERROR: %v\n", err)
		}
		w.Write([]byte("\n\n"))
	}
	/*
		if err := api.ExtractContent(bytes.NewReader(f), "CONTENT/", header.Filename, []string{"1"}, nil); err == nil {
			if bytes, err := os.ReadFile("CONTENT/" + fileNameWithoutExt + "_Content_page_1.txt"); err == nil {
				w.Write(bytes)
				w.Write([]byte("\n\n"))
				w.Write([]byte(parseContentStream(string(bytes))))
				w.Write([]byte("\n\n"))
			} else {
				fmt.Printf("ERROR: %v\n", err)
			}
		}
	*/

	if content, err := ExtractContent_Page1(bytes.NewReader(f), header.Filename); err != nil {
		fmt.Printf("ERROR: %v\n", err)
	} else {
		/*
			w.Write([]byte("\n\n"))
			if _, err := io.Copy(w, content); err != nil {
				fmt.Printf("ERROR: %v\n", err)
			}
			w.Write([]byte("\n\n"))
		*/

		if bytes, err := io.ReadAll(content); err == nil {
			if arXivId, err := parseContentStreamForArXivId(string(bytes)); err == nil {
				w.Write([]byte("\n\n"))
				w.Write([]byte(arXivId))
				w.Write([]byte("\n\n"))
			} else {
				fmt.Printf("ERROR: %v\n", err)
			}
		}
	}

	if bytes, err := os.ReadFile("sample_arXiv_atom_feed.xml"); err == nil {
		if feed, err := ParseArXivAtomFeed(string(bytes)); err == nil {
			if feedString, err := MarshalAtomFeed(feed); err == nil {
				w.Write([]byte("\n\n"))
				w.Write([]byte(feedString))
				w.Write([]byte("\n\n"))
			}
		}
	} else {
		fmt.Printf("ERROR: %v\n", err)
	}

	if bytes, err := os.ReadFile("sample_arXiv_atom_feed.xml"); err == nil {
		if feed, err := ParseArXivAtomFeed_2(bytes); err == nil {
			if feedString, err := MarshalAtomFeed_2(feed); err == nil {
				w.Write([]byte("\n\n"))
				w.Write([]byte(feedString))
				w.Write([]byte("\n\n"))
			}
		}
	} else {
		fmt.Printf("ERROR: %v\n", err)
	}
}

func parseContentStreamForArXivId(content string) (string, error) {
	parser := contentstream.NewContentStreamParser(content)

	ops, err := parser.Parse()
	if err != nil {
		fmt.Printf("ERROR: %v\n", err)
		return "", err
	}

	var texts []string
outer:
	for i := len(*ops) - 1; i >= 0; i -= 1 {
		op := (*ops)[i]
		if op.Operand == "TJ" || op.Operand == "Tj" {
			for _, param := range op.Params {
				paramS := param.String()
				if strings.HasPrefix(paramS, "[arXiv:") || strings.HasPrefix(paramS, "arXiv:") {
					fmt.Println(paramS)
					if arXivInfo, err := ParseArxivLine(paramS); err != nil {
						fmt.Printf("ERROR: %v\n", err)
					} else {
						fmt.Printf("arXiv: %#v", arXivInfo)
					}
					break outer
				}

				texts = append(texts, param.String())
			}
		}
	}
	/*
		for _, op := range *ops {
			if op.Operand == "TJ" || op.Operand == "Tj" {
				for _, param := range op.Params {
					fmt.Println(param.String())
					texts = append(texts, param.String())
				}
			}
			//fmt.Printf("Operator: %s, Args: %v, Num Args: %v\n", op.Operand, op.Params, len(op.Params))
		}
	*/

	return strings.Join(texts, "\n"), nil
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

func ExtractContent_Page1(rs io.ReadSeeker, fileName string) (io.Reader, error) {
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

		fmt.Printf("#%d\n", resPage.PageNumber)
		feed := resPage.Feed
		fmt.Printf("\tTitle: %s\n\tID: %s\n\tAuthor: %#v\n\tUpdated: %#v\n", feed.Title, feed.ID, feed.Author, feed.Updated)
		for i, entry := range feed.Entry {
			fmt.Printf("\n\t\tEntry: #%d Title: %s ID: %s\n\t\tSummary: %s\n\t\tContent: %#v\n\t\tUpdated: %#v\n\t\tLinks: %#v\n",
				i, entry.Title, entry.ID, entry.Summary.Body, entry.Content, entry.Updated, entry.Link,
			)
			return entry, nil
		}
		if resPage.PageNumber >= 2 {
			cancel()
		}
	}

	return nil, nil
}

func simpleSearch_Forked(ctx context.Context, arXivId string) (*atom.Entry, error) {
	resChan, cancel, err := arxiv_forked.Search(ctx, &arxiv_forked.Query{
		ArticleIDs: []string{arXivId},
	})
	if err != nil {
		return nil, err
	}

	for resPage := range resChan {
		if err := resPage.Err; err != nil {
			return nil, err
		}

		fmt.Printf("#%d\n", resPage.PageNumber)
		feed := resPage.Feed
		fmt.Printf("\tTitle: %s\n\tID: %s\n\tAuthor: %#v\n\tUpdated: %#v\n", feed.Title, feed.ID, feed.Author, feed.Updated)
		for i, entry := range feed.Entry {
			fmt.Printf("\n\t\tEntry: #%d Title: %s ID: %s\n\t\tSummary: %s\n\t\tContent: %#v\n\t\tUpdated: %#v\n\t\tLinks: %#v\n",
				i, entry.Title, entry.ID, entry.Summary.Body, entry.Content, entry.Updated, entry.Link,
			)
			return entry, nil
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
