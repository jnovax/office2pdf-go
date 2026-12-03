package main

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

type fakeConverter struct{}

func (fakeConverter) Convert(_ context.Context, _ string, data []byte, _ options) ([]byte, error) {
	return append([]byte("%PDF-"), data...), nil
}
func TestHTTP(t *testing.T) {
	s := newServer(fakeConverter{}, 1024, 1)
	t.Run("health", func(t *testing.T) {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", "/health", nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), "docx") {
			t.Fatal(w.Code, w.Body.String())
		}
	})
	for _, tc := range []struct {
		name, query string
		content     []byte
		status      int
	}{{"test.docx", "", []byte("abc"), 200}, {"test.pdf", "", []byte("abc"), 415}, {"test.docx", "", nil, 400}, {"test.docx", "?paper=invalid", []byte("abc"), 400}, {"test.docx", "?slides=1-2", []byte("abc"), 400}, {"test.xlsx", "", []byte("abc"), 415}, {"test.docx", "?pdf_a=true", []byte("abc"), 400}} {
		t.Run(tc.name+tc.query, func(t *testing.T) {
			var b bytes.Buffer
			m := multipart.NewWriter(&b)
			f, _ := m.CreateFormFile("file", tc.name)
			f.Write(tc.content)
			m.Close()
			r := httptest.NewRequest(http.MethodPost, "/convert"+tc.query, &b)
			r.Header.Set("Content-Type", m.FormDataContentType())
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("got %d %s", w.Code, w.Body.String())
			}
			if tc.status == 200 && (!strings.HasPrefix(w.Body.String(), "%PDF-") || w.Header().Get("Content-Type") != "application/pdf") {
				t.Fatal(w)
			}
		})
	}
}

func TestAgreementHTTPConversion(t *testing.T) {
	data, err := os.ReadFile("examples/mau-bien-ban-thoa-thuan.docx")
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "mau-bien-ban-thoa-thuan.docx")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/convert", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	out := httptest.NewRecorder()
	newServer(goEngine{}, 10<<20, 1).ServeHTTP(out, req)
	if out.Code != 200 || out.Header().Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(out.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("response %d %s", out.Code, out.Body.String())
	}
}

func TestUploadLimitIncludesExtraMultipartFields(t *testing.T) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "test.docx")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write([]byte("docx")); err != nil {
		t.Fatal(err)
	}
	field, err := form.CreateFormField("extra")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = field.Write(bytes.Repeat([]byte("x"), 16384)); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/convert", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	out := httptest.NewRecorder()
	newServer(fakeConverter{}, 8192, 1).ServeHTTP(out, req)
	if out.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413: %s", out.Code, out.Body.String())
	}
}
