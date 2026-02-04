package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
)

func TestTokenFromFile(t *testing.T) {
	tests := []struct {
		name        string
		tokenData   *oauth2.Token
		expectError bool
	}{
		{
			name: "valid token",
			tokenData: &oauth2.Token{
				AccessToken:  "test-access-token",
				RefreshToken: "test-refresh-token",
				TokenType:    "Bearer",
				Expiry:       time.Now().Add(time.Hour),
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpFile, err := os.CreateTemp("", "token-*.json")
			if err != nil {
				t.Fatalf("Failed to create temp file: %v", err)
			}
			defer os.Remove(tmpFile.Name())

			if tt.tokenData != nil {
				json.NewEncoder(tmpFile).Encode(tt.tokenData)
			}
			tmpFile.Close()

			token, err := tokenFromFile(tmpFile.Name())
			if tt.expectError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tt.expectError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
			if !tt.expectError && token.AccessToken != tt.tokenData.AccessToken {
				t.Errorf("Expected access token %s, got %s", tt.tokenData.AccessToken, token.AccessToken)
			}
		})
	}
}

func TestTokenFromFileNotExists(t *testing.T) {
	_, err := tokenFromFile("nonexistent-file.json")
	if err == nil {
		t.Error("Expected error for non-existent file")
	}
}

func TestSaveToken(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "token-test-")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	tokenPath := filepath.Join(tmpDir, "token.json")
	token := &oauth2.Token{
		AccessToken:  "test-token",
		RefreshToken: "refresh-token",
		TokenType:    "Bearer",
		Expiry:       time.Now().Add(time.Hour),
	}

	saveToken(tokenPath, token)

	if _, err := os.Stat(tokenPath); os.IsNotExist(err) {
		t.Error("Token file was not created")
	}

	savedToken, err := tokenFromFile(tokenPath)
	if err != nil {
		t.Fatalf("Failed to read saved token: %v", err)
	}

	if savedToken.AccessToken != token.AccessToken {
		t.Errorf("Expected access token %s, got %s", token.AccessToken, savedToken.AccessToken)
	}
}

func TestDownloadFile(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/files/") && strings.Contains(r.URL.Query().Get("alt"), "media") {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("mock file content"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockServer.Close()

	client := mockServer.Client()
	srv, err := drive.NewService(nil, option.WithHTTPClient(client), option.WithEndpoint(mockServer.URL))
	if err != nil {
		t.Fatalf("Failed to create drive service: %v", err)
	}

	tmpDir, err := os.MkdirTemp("", "download-test-")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	err = downloadFile(srv, "test-file-id", "test-file.txt", tmpDir)
	if err != nil {
		t.Errorf("downloadFile failed: %v", err)
	}

	downloadedPath := filepath.Join(tmpDir, "test-file.txt")
	content, err := os.ReadFile(downloadedPath)
	if err != nil {
		t.Fatalf("Failed to read downloaded file: %v", err)
	}

	expectedContent := "mock file content"
	if string(content) != expectedContent {
		t.Errorf("Expected content %q, got %q", expectedContent, string(content))
	}
}

func TestDownloadFileCreatesDirectory(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("test"))
	}))
	defer mockServer.Close()

	client := mockServer.Client()
	srv, err := drive.NewService(nil, option.WithHTTPClient(client), option.WithEndpoint(mockServer.URL))
	if err != nil {
		t.Fatalf("Failed to create drive service: %v", err)
	}

	tmpDir, err := os.MkdirTemp("", "download-test-")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	nestedDir := filepath.Join(tmpDir, "nested", "path")
	err = downloadFile(srv, "test-id", "test.txt", nestedDir)
	if err != nil {
		t.Errorf("downloadFile failed: %v", err)
	}

	if _, err := os.Stat(nestedDir); os.IsNotExist(err) {
		t.Error("Expected directory to be created")
	}
}

func TestListFiles(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/files") {
			response := &drive.FileList{
				Files: []*drive.File{
					{
						Id:           "file1",
						Name:         "test1.txt",
						MimeType:     "text/plain",
						Size:         1024,
						ModifiedTime: "2024-01-01T00:00:00Z",
					},
					{
						Id:           "file2",
						Name:         "test2.txt",
						MimeType:     "text/plain",
						Size:         2048,
						ModifiedTime: "2024-01-02T00:00:00Z",
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(response)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockServer.Close()

	client := mockServer.Client()
	srv, err := drive.NewService(nil, option.WithHTTPClient(client), option.WithEndpoint(mockServer.URL))
	if err != nil {
		t.Fatalf("Failed to create drive service: %v", err)
	}

	files, err := listFiles(srv)
	if err != nil {
		t.Fatalf("listFiles failed: %v", err)
	}

	if len(files) != 2 {
		t.Errorf("Expected 2 files, got %d", len(files))
	}

	if files[0].Name != "test1.txt" {
		t.Errorf("Expected first file name 'test1.txt', got '%s'", files[0].Name)
	}

	if files[1].Size != 2048 {
		t.Errorf("Expected second file size 2048, got %d", files[1].Size)
	}
}

func TestDeleteFile(t *testing.T) {
	deleteCalled := false
	var deletedFileID string

	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" && strings.Contains(r.URL.Path, "/files/") {
			deleteCalled = true
			pathParts := strings.Split(r.URL.Path, "/")
			deletedFileID = pathParts[len(pathParts)-1]
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockServer.Close()

	client := mockServer.Client()
	srv, err := drive.NewService(nil, option.WithHTTPClient(client), option.WithEndpoint(mockServer.URL))
	if err != nil {
		t.Fatalf("Failed to create drive service: %v", err)
	}

	err = deleteFile(srv, "test-file-id", "test-file.txt")
	if err != nil {
		t.Errorf("deleteFile failed: %v", err)
	}

	if !deleteCalled {
		t.Error("Expected delete API to be called")
	}

	if deletedFileID != "test-file-id" {
		t.Errorf("Expected file ID 'test-file-id', got '%s'", deletedFileID)
	}
}

func TestDeleteFileError(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "internal server error"}`))
	}))
	defer mockServer.Close()

	client := mockServer.Client()
	srv, err := drive.NewService(nil, option.WithHTTPClient(client), option.WithEndpoint(mockServer.URL))
	if err != nil {
		t.Fatalf("Failed to create drive service: %v", err)
	}

	err = deleteFile(srv, "test-file-id", "test-file.txt")
	if err == nil {
		t.Error("Expected error when delete fails")
	}
}

func TestDownloadFileInvalidPath(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("test"))
	}))
	defer mockServer.Close()

	client := mockServer.Client()
	srv, err := drive.NewService(nil, option.WithHTTPClient(client), option.WithEndpoint(mockServer.URL))
	if err != nil {
		t.Fatalf("Failed to create drive service: %v", err)
	}

	// Try to download to an invalid path (assuming /root is not writable)
	err = downloadFile(srv, "test-id", "test.txt", "/invalid/unwritable/path")
	if err == nil {
		t.Error("Expected error when downloading to invalid path")
	}
}

// Benchmark tests
func BenchmarkTokenFromFile(b *testing.B) {
	tmpFile, err := os.CreateTemp("", "token-bench-*.json")
	if err != nil {
		b.Fatalf("Failed to create temp file: %v", err)
	}
	defer os.Remove(tmpFile.Name())

	token := &oauth2.Token{
		AccessToken:  "test-token",
		RefreshToken: "refresh-token",
		TokenType:    "Bearer",
	}
	json.NewEncoder(tmpFile).Encode(token)
	tmpFile.Close()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tokenFromFile(tmpFile.Name())
	}
}

func BenchmarkSaveToken(b *testing.B) {
	tmpDir, err := os.MkdirTemp("", "token-bench-")
	if err != nil {
		b.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	token := &oauth2.Token{
		AccessToken:  "test-token",
		RefreshToken: "refresh-token",
		TokenType:    "Bearer",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tokenPath := filepath.Join(tmpDir, "token_"+fmt.Sprintf("%d", i)+".json")
		saveToken(tokenPath, token)
	}
}

// Helper function to create a mock HTTP response reader
func createMockReader(content string) io.ReadCloser {
	return io.NopCloser(strings.NewReader(content))
}

// Test for concurrent file operations
func TestConcurrentDownloads(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("mock file content"))
	}))
	defer mockServer.Close()

	client := mockServer.Client()
	srv, err := drive.NewService(nil, option.WithHTTPClient(client), option.WithEndpoint(mockServer.URL))
	if err != nil {
		t.Fatalf("Failed to create drive service: %v", err)
	}

	tmpDir, err := os.MkdirTemp("", "concurrent-test-")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	done := make(chan error, 5)
	for i := 0; i < 5; i++ {
		go func(index int) {
			fileName := filepath.Base("file" + string(rune('0'+index)) + ".txt")
			err := downloadFile(srv, "file-id-"+string(rune('0'+index)), fileName, tmpDir)
			done <- err
		}(i)
	}

	for i := 0; i < 5; i++ {
		if err := <-done; err != nil {
			t.Errorf("Concurrent download failed: %v", err)
		}
	}
}
