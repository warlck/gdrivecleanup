package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
)

func getClient(config *oauth2.Config) *http.Client {
	tokFile := "token.json"
	tok, err := tokenFromFile(tokFile)
	if err != nil {
		tok = getTokenFromWeb(config)
		saveToken(tokFile, tok)
	}
	return config.Client(context.Background(), tok)
}

func getTokenFromWeb(config *oauth2.Config) *oauth2.Token {
	// Use a local redirect URI
	config.RedirectURL = "http://localhost:8085/callback"

	authURL := config.AuthCodeURL("state-token", oauth2.AccessTypeOffline)
	fmt.Printf("Opening browser for authorization...\n")
	fmt.Printf("If the browser doesn't open, go to:\n%v\n\n", authURL)

	// Try to open browser automatically
	openBrowser(authURL)

	// Channel to receive the auth code
	codeChan := make(chan string)
	errChan := make(chan error)

	// Start local server to capture the callback
	server := &http.Server{Addr: ":8085"}

	http.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		code := r.URL.Query().Get("code")
		if code == "" {
			errChan <- fmt.Errorf("no code in callback")
			fmt.Fprintf(w, "<html><body><h1>Error</h1><p>No authorization code received.</p></body></html>")
			return
		}
		fmt.Fprintf(w, "<html><body><h1>Success!</h1><p>Authorization complete. You can close this window.</p></body></html>")
		codeChan <- code
	})

	go func() {
		if err := server.ListenAndServe(); err != http.ErrServerClosed {
			errChan <- err
		}
	}()

	fmt.Println("Waiting for authorization...")

	var authCode string
	select {
	case authCode = <-codeChan:
		fmt.Println("Authorization code received!")
	case err := <-errChan:
		log.Fatalf("Error during authorization: %v", err)
	}

	// Shutdown the server
	server.Shutdown(context.Background())

	tok, err := config.Exchange(context.TODO(), authCode)
	if err != nil {
		log.Fatalf("Unable to retrieve token from web: %v", err)
	}
	return tok
}

func openBrowser(url string) {
	var err error
	switch {
	default:
		err = exec.Command("open", url).Start() // macOS
	}
	if err != nil {
		log.Printf("Failed to open browser: %v", err)
	}
}

func tokenFromFile(file string) (*oauth2.Token, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	tok := &oauth2.Token{}
	err = json.NewDecoder(f).Decode(tok)
	return tok, err
}

func saveToken(path string, token *oauth2.Token) {
	fmt.Printf("Saving credential file to: %s\n", path)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		log.Fatalf("Unable to cache oauth token: %v", err)
	}
	defer f.Close()
	json.NewEncoder(f).Encode(token)
}

func listFiles(srv *drive.Service) ([]*drive.File, error) {
	r, err := srv.Files.List().
		PageSize(100).
		Fields("nextPageToken, files(id, name, mimeType, size, modifiedTime)").
		Do()
	if err != nil {
		return nil, fmt.Errorf("unable to retrieve files: %v", err)
	}
	return r.Files, nil
}

func downloadFile(srv *drive.Service, fileID, fileName, destDir string) error {
	resp, err := srv.Files.Get(fileID).Download()
	if err != nil {
		return fmt.Errorf("unable to download file: %v", err)
	}
	defer resp.Body.Close()

	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("unable to create directory: %v", err)
	}

	filePath := filepath.Join(destDir, fileName)
	out, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("unable to create file: %v", err)
	}
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	if err != nil {
		return fmt.Errorf("unable to write file: %v", err)
	}

	fmt.Printf("Downloaded: %s\n", filePath)
	return nil
}

func deleteFile(srv *drive.Service, fileID, fileName string) error {
	err := srv.Files.Delete(fileID).Do()
	if err != nil {
		return fmt.Errorf("unable to delete file: %v", err)
	}
	fmt.Printf("Deleted: %s (ID: %s)\n", fileName, fileID)
	return nil
}

func main() {
	ctx := context.Background()

	b, err := os.ReadFile("credentials.json")
	if err != nil {
		log.Fatalf("Unable to read credentials.json file: %v\n"+
			"Please download OAuth2 credentials from Google Cloud Console:\n"+
			"1. Go to https://console.cloud.google.com/\n"+
			"2. Create/Select a project\n"+
			"3. Enable Google Drive API\n"+
			"4. Create OAuth2 credentials (Desktop app)\n"+
			"5. Download and save as credentials.json\n", err)
	}

	config, err := google.ConfigFromJSON(b, drive.DriveFileScope)
	if err != nil {
		log.Fatalf("Unable to parse client secret file to config: %v", err)
	}

	client := getClient(config)
	srv, err := drive.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		log.Fatalf("Unable to retrieve Drive client: %v", err)
	}

	fmt.Println("Google Drive Cleanup Tool")
	fmt.Println("========================")
	fmt.Println()

	files, err := listFiles(srv)
	if err != nil {
		log.Fatalf("Error listing files: %v", err)
	}

	if len(files) == 0 {
		fmt.Println("No files found.")
		return
	}

	fmt.Printf("Found %d files:\n\n", len(files))
	for i, f := range files {
		size := "N/A"
		if f.Size > 0 {
			size = fmt.Sprintf("%.2f MB", float64(f.Size)/1024/1024)
		}
		fmt.Printf("%d. %s (ID: %s, Size: %s, Modified: %s)\n", i+1, f.Name, f.Id, size, f.ModifiedTime)
	}

	fmt.Println("\nOptions:")
	fmt.Println("1. Download files")
	fmt.Println("2. Delete files")
	fmt.Println("3. Download and delete files")
	fmt.Println("4. Exit")
	fmt.Print("\nEnter option (1-4): ")

	var option int
	fmt.Scan(&option)

	downloadDir := "./downloads"

	switch option {
	case 1:
		fmt.Println("\nDownloading files...")
		for _, f := range files {
			if err := downloadFile(srv, f.Id, f.Name, downloadDir); err != nil {
				log.Printf("Error downloading %s: %v", f.Name, err)
			}
		}
	case 2:
		fmt.Print("\nAre you sure you want to delete all files? (yes/no): ")
		var confirm string
		fmt.Scan(&confirm)
		if confirm == "yes" {
			fmt.Println("Deleting files...")
			for _, f := range files {
				if err := deleteFile(srv, f.Id, f.Name); err != nil {
					log.Printf("Error deleting %s: %v", f.Name, err)
				}
			}
		} else {
			fmt.Println("Delete cancelled.")
		}
	case 3:
		fmt.Print("\nAre you sure you want to download and then delete all files? (yes/no): ")
		var confirm string
		fmt.Scan(&confirm)
		if confirm == "yes" {
			fmt.Println("Downloading and deleting files...")
			for _, f := range files {
				if err := downloadFile(srv, f.Id, f.Name, downloadDir); err != nil {
					log.Printf("Error downloading %s: %v", f.Name, err)
					continue
				}
				if err := deleteFile(srv, f.Id, f.Name); err != nil {
					log.Printf("Error deleting %s: %v", f.Name, err)
				}
			}
		} else {
			fmt.Println("Operation cancelled.")
		}
	case 4:
		fmt.Println("Exiting...")
		return
	default:
		fmt.Println("Invalid option.")
	}

	fmt.Println("\nDone!")
}
