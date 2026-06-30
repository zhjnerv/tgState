package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"csz.net/tgstate/conf"
)

func TestBuildBlobManifest(t *testing.T) {
	manifest, err := buildBlobManifest("big.zip", 2147483648, []string{"fileID1", "/d/fileID2"})
	if err != nil {
		t.Fatalf("buildBlobManifest returned error: %v", err)
	}
	want := strings.Join([]string{
		"tgstate-blob",
		"big.zip",
		"size2147483648",
		"fileID1",
		"fileID2",
	}, "\n")
	if manifest != want {
		t.Fatalf("manifest mismatch\nwant:\n%s\ngot:\n%s", want, manifest)
	}
}

func TestCleanFileID(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "fileID", in: "abc", want: "abc"},
		{name: "download path", in: "/d/abc", want: "abc"},
		{name: "trim spaces", in: "  /d/abc  ", want: "abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cleanFileID(tt.in); got != tt.want {
				t.Fatalf("cleanFileID(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestBuildBlobManifestValidation(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		size     int64
		chunks   []string
		wantMsg  string
	}{
		{name: "empty filename", filename: "", size: 1, chunks: []string{"fileID"}, wantMsg: "filename is required"},
		{name: "invalid filename", filename: "bad\nname", size: 1, chunks: []string{"fileID"}, wantMsg: "filename is invalid"},
		{name: "invalid size", filename: "big.zip", size: 0, chunks: []string{"fileID"}, wantMsg: "size is invalid"},
		{name: "empty chunks", filename: "big.zip", size: 1, chunks: nil, wantMsg: "chunks is required"},
		{name: "empty chunk id", filename: "big.zip", size: 1, chunks: []string{"/d/"}, wantMsg: "chunk fileID is invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := buildBlobManifest(tt.filename, tt.size, tt.chunks)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if err.Error() != tt.wantMsg {
				t.Fatalf("error = %q, want %q", err.Error(), tt.wantMsg)
			}
		})
	}
}

func TestUploadChunkAPI(t *testing.T) {
	withConf(t, "", "https://example.com")
	var gotName string
	var gotBody string
	withUploadDocument(t, func(fileName string, fileData io.Reader) (string, error) {
		body, err := io.ReadAll(fileData)
		if err != nil {
			t.Fatalf("ReadAll returned error: %v", err)
		}
		gotName = fileName
		gotBody = string(body)
		return "chunk-id", nil
	})

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("image", "part.bin")
	if err != nil {
		t.Fatalf("CreateFormFile returned error: %v", err)
	}
	if _, err := part.Write([]byte("chunk-data")); err != nil {
		t.Fatalf("part.Write returned error: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("writer.Close returned error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/upload/chunk", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	UploadChunkAPI(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if gotName != "part.bin" {
		t.Fatalf("uploaded name = %q, want %q", gotName, "part.bin")
	}
	if gotBody != "chunk-data" {
		t.Fatalf("uploaded body = %q, want %q", gotBody, "chunk-data")
	}
	res := decodeUploadResponse(t, rec)
	if res.Code != 1 || res.Message != "/d/chunk-id" || res.ImgUrl != "https://example.com/d/chunk-id" {
		t.Fatalf("unexpected response: %+v", res)
	}
}

func TestUploadCompleteAPI(t *testing.T) {
	withConf(t, "", "https://example.com")
	var gotName string
	var gotManifest string
	withUploadDocument(t, func(fileName string, fileData io.Reader) (string, error) {
		body, err := io.ReadAll(fileData)
		if err != nil {
			t.Fatalf("ReadAll returned error: %v", err)
		}
		gotName = fileName
		gotManifest = string(body)
		return "manifest-id", nil
	})

	body := `{"filename":"big.zip","size":2147483648,"chunks":["fileID1","/d/fileID2"]}`
	req := httptest.NewRequest(http.MethodPost, "/api/upload/complete", strings.NewReader(body))
	rec := httptest.NewRecorder()
	UploadCompleteAPI(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if gotName != "big.zip.tgstate.txt" {
		t.Fatalf("manifest upload name = %q, want %q", gotName, "big.zip.tgstate.txt")
	}
	wantManifest := strings.Join([]string{
		"tgstate-blob",
		"big.zip",
		"size2147483648",
		"fileID1",
		"fileID2",
	}, "\n")
	if gotManifest != wantManifest {
		t.Fatalf("manifest mismatch\nwant:\n%s\ngot:\n%s", wantManifest, gotManifest)
	}
	res := decodeUploadResponse(t, rec)
	if res.Code != 1 || res.Message != "/d/manifest-id" || res.ImgUrl != "https://example.com/d/manifest-id" {
		t.Fatalf("unexpected response: %+v", res)
	}
}

func TestUploadCompleteAPIValidation(t *testing.T) {
	uploaderCalled := false
	withUploadDocument(t, func(fileName string, fileData io.Reader) (string, error) {
		uploaderCalled = true
		return "", nil
	})
	tests := []struct {
		name    string
		body    string
		wantMsg string
	}{
		{name: "bad json", body: `{`, wantMsg: "Invalid request body"},
		{name: "empty filename", body: `{"filename":"","size":1,"chunks":["fileID"]}`, wantMsg: "filename is required"},
		{name: "empty chunks", body: `{"filename":"big.zip","size":1,"chunks":[]}`, wantMsg: "chunks is required"},
		{name: "invalid size", body: `{"filename":"big.zip","size":0,"chunks":["fileID"]}`, wantMsg: "size is invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uploaderCalled = false
			req := httptest.NewRequest(http.MethodPost, "/api/upload/complete", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()
			UploadCompleteAPI(rec, req)
			if uploaderCalled {
				t.Fatal("uploader should not be called for invalid complete request")
			}
			res := decodeUploadResponse(t, rec)
			if res.Code != 0 || res.Message != tt.wantMsg {
				t.Fatalf("response = %+v, want code 0 message %q", res, tt.wantMsg)
			}
		})
	}
}

func TestUploadCompleteAPIManifestUploadFailure(t *testing.T) {
	withUploadDocument(t, func(fileName string, fileData io.Reader) (string, error) {
		return "", errors.New("telegram unavailable")
	})

	body := `{"filename":"big.zip","size":1,"chunks":["fileID"]}`
	req := httptest.NewRequest(http.MethodPost, "/api/upload/complete", strings.NewReader(body))
	rec := httptest.NewRecorder()
	UploadCompleteAPI(rec, req)

	res := decodeUploadResponse(t, rec)
	if res.Code != 0 || res.Message != "Upload manifest failed" {
		t.Fatalf("response = %+v, want manifest upload failure", res)
	}
}

func TestUploadAPIUploadFailure(t *testing.T) {
	withUploadDocument(t, func(fileName string, fileData io.Reader) (string, error) {
		return "", errors.New("telegram unavailable")
	})
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("image", "part.bin")
	if err != nil {
		t.Fatalf("CreateFormFile returned error: %v", err)
	}
	if _, err := part.Write([]byte("chunk-data")); err != nil {
		t.Fatalf("part.Write returned error: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("writer.Close returned error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/upload/chunk", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	UploadChunkAPI(rec, req)

	res := decodeUploadResponse(t, rec)
	if res.Code != 0 || res.Message != "Upload failed" {
		t.Fatalf("response = %+v, want upload failure", res)
	}
}

func TestMiddlewareAPIAuth(t *testing.T) {
	withConf(t, "secret", "")
	called := false
	handler := Middleware(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "/api?pass=secret", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)
	if !called {
		t.Fatal("handler was not called for valid API password")
	}
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}

	called = false
	req = httptest.NewRequest(http.MethodPost, "/api", nil)
	req.AddCookie(&http.Cookie{Name: "p", Value: "secret"})
	rec = httptest.NewRecorder()
	handler(rec, req)
	if !called {
		t.Fatal("handler was not called for valid API cookie")
	}
	if rec.Code != http.StatusNoContent {
		t.Fatalf("cookie status = %d, want %d", rec.Code, http.StatusNoContent)
	}

	called = false
	req = httptest.NewRequest(http.MethodPost, "/api/upload/chunk?pass=bad", nil)
	req.AddCookie(&http.Cookie{Name: "p", Value: "secret"})
	rec = httptest.NewRecorder()
	handler(rec, req)
	if called {
		t.Fatal("handler was called for invalid API password")
	}
	res := decodeUploadResponse(t, rec)
	if res.Code != 0 || res.Message != "Invalid password" {
		t.Fatalf("response = %+v, want invalid password", res)
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	rec = httptest.NewRecorder()
	handler(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("web status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != "/pwd" {
		t.Fatalf("web redirect = %q, want /pwd", rec.Header().Get("Location"))
	}
}

func withUploadDocument(t *testing.T, uploader documentUploader) {
	t.Helper()
	old := uploadDocument
	uploadDocument = uploader
	t.Cleanup(func() {
		uploadDocument = old
	})
}

func withConf(t *testing.T, pass string, baseURL string) {
	t.Helper()
	oldPass := conf.Pass
	oldBaseURL := conf.BaseUrl
	conf.Pass = pass
	conf.BaseUrl = baseURL
	t.Cleanup(func() {
		conf.Pass = oldPass
		conf.BaseUrl = oldBaseURL
	})
}

func decodeUploadResponse(t *testing.T, rec *httptest.ResponseRecorder) conf.UploadResponse {
	t.Helper()
	var res conf.UploadResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("json.Unmarshal returned error: %v; body = %s", err, rec.Body.String())
	}
	return res
}
