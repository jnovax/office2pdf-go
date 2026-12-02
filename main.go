package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type options map[string]interface{}
type converter interface {
	Convert(context.Context, string, []byte, options) ([]byte, error)
}
type goEngine struct{}

func (goEngine) Convert(ctx context.Context, name string, data []byte, opt options) ([]byte, error) {
	if !strings.EqualFold(filepath.Ext(name), ".docx") {
		return nil, errors.New("only DOCX is supported")
	}
	doc, err := parseDOCX(data)
	if err != nil {
		return nil, err
	}
	applyPageOptions := func(w, h int) (int, int) {
		if w <= 0 {
			w = 11906
		}
		if h <= 0 {
			h = 16838
		}
		if paper, ok := opt["paper"].(string); ok {
			switch paper {
			case "a4":
				w, h = 11906, 16838
			case "letter":
				w, h = 12240, 15840
			case "legal":
				w, h = 12240, 20160
			}
		}
		if landscape, ok := opt["landscape"].(bool); ok {
			if landscape && w < h || !landscape && w > h {
				w, h = h, w
			}
		}
		return w, h
	}
	doc.PageWidth, doc.PageHeight = applyPageOptions(doc.PageWidth, doc.PageHeight)
	for i := range doc.Sections {
		sec := &doc.Sections[i]
		sec.PageWidth, sec.PageHeight = applyPageOptions(sec.PageWidth, sec.PageHeight)
	}
	return renderDOCX(ctx, doc)
}
func jsonError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
func newServer(c converter, limit int64, jobs int) http.Handler {
	slots := make(chan struct{}, jobs)
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"status":"ok","formats":["docx"]}`)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html lang="vi"><meta charset="utf-8"><title>office2pdf</title><h1>Convert Office sang PDF</h1><form action="/convert" method="post" enctype="multipart/form-data"><input type="file" name="file" accept=".docx" required><button type="submit">Convert</button></form></html>`)
	})
	mux.HandleFunc("/convert", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			w.WriteHeader(405)
			return
		}
		q := r.URL.Query()
		opt := options{}
		for key, values := range q {
			if len(values) != 1 {
				jsonError(w, 400, "Tùy chọn không hợp lệ: "+key)
				return
			}
			value := values[0]
			switch key {
			case "landscape":
				if value != "true" && value != "false" {
					jsonError(w, 400, "Tùy chọn không hợp lệ: "+key)
					return
				}
				opt[key] = value == "true"
			case "pdf_a":
				if value != "false" {
					jsonError(w, 400, "PDF/A chưa được hỗ trợ")
					return
				}
			case "paper":
				if value != "a4" && value != "letter" && value != "legal" {
					jsonError(w, 400, "Khổ giấy không hợp lệ")
					return
				}
				opt[key] = value
			default:
				jsonError(w, 400, "Tùy chọn không hỗ trợ: "+key)
				return
			}
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			jsonError(w, 503, "Máy chủ đang bận, vui lòng thử lại")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		mr, err := r.MultipartReader()
		if err != nil {
			jsonError(w, 400, "Cần multipart form")
			return
		}
		var name string
		var data []byte
		for {
			part, e := mr.NextPart()
			if e == io.EOF {
				break
			}
			if e != nil {
				var tooLarge *http.MaxBytesError
				if errors.As(e, &tooLarge) {
					jsonError(w, 413, "Request quá lớn")
				} else {
					jsonError(w, 400, "Multipart không hợp lệ")
				}
				return
			}
			if part.FormName() == "file" && name == "" {
				name = part.FileName()
				ext := strings.ToLower(filepath.Ext(name))
				if ext != ".docx" {
					jsonError(w, 415, "Chỉ hỗ trợ .docx")
					return
				}
				data, e = io.ReadAll(part)
				if e != nil {
					var tooLarge *http.MaxBytesError
					if errors.As(e, &tooLarge) {
						jsonError(w, 413, "Request quá lớn")
					} else {
						jsonError(w, 400, "Không đọc được file")
					}
					return
				}
			}
			if e = part.Close(); e != nil {
				jsonError(w, 400, "Multipart không hợp lệ")
				return
			}
		}
		if name == "" || len(data) == 0 {
			jsonError(w, 400, "Thiếu file hoặc file rỗng")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
		defer cancel()
		pdf, err := c.Convert(ctx, name, data, opt)
		if err != nil {
			log.Printf("convert: %v", err)
			jsonError(w, 422, "Convert thất bại: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": strings.TrimSuffix(name, filepath.Ext(name)) + ".pdf"}))
		w.Write(pdf)
	})
	return mux
}
func main() {
	limit := int64(10)
	if s := os.Getenv("MAX_UPLOAD_MIB"); s != "" {
		v, e := strconv.ParseInt(s, 10, 32)
		if e != nil || v <= 0 {
			log.Fatal("MAX_UPLOAD_MIB phải là số nguyên dương")
		}
		limit = v
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	jobs := runtime.NumCPU()
	if jobs > 4 {
		jobs = 4
	}
	srv := &http.Server{Addr: ":" + port, Handler: newServer(goEngine{}, limit*1024*1024, jobs), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 150 * time.Second}
	log.Printf("office2pdf listening on :%s", port)
	log.Fatal(srv.ListenAndServe())
}
