# Google Drive Cleanup Tool

A Go application to download and delete files from Google Drive.

## Setup

### 1. Get Google Drive API Credentials

1. Go to [Google Cloud Console](https://console.cloud.google.com/)
2. Create a new project or select an existing one
3. Enable the Google Drive API:
   - Navigate to "APIs & Services" > "Library"
   - Search for "Google Drive API"
   - Click "Enable"
4. Create OAuth2 credentials:
   - Go to "APIs & Services" > "Credentials"
   - Click "Create Credentials" > "OAuth client ID"
   - Select "Desktop app" as application type
   - Give it a name (e.g., "Drive Cleanup Tool")
   - Click "Create"
5. Download the credentials JSON file
6. Save it as `credentials.json` in the project directory

### 2. Install Dependencies

```bash
go mod download
```

### 3. Run the Application

```bash
go run main.go
```

On first run:
- You'll be prompted to authorize the application
- Open the URL in your browser
- Sign in to your Google account
- Grant the requested permissions
- Copy the authorization code and paste it back into the terminal
- The token will be saved to `token.json` for future use

## Usage

The tool will:
1. List all files in your Google Drive
2. Present options to:
   - Download files only
   - Delete files only (with confirmation)
   - Download and delete files (with confirmation)

Downloaded files are saved to the `./downloads` directory.

## Features

- OAuth2 authentication with token caching
- List all files with metadata (size, modified time)
- Download files from Google Drive
- Delete files from Google Drive
- Combined download and delete operation
- Safety confirmations before deletion

## Security Notes

- `credentials.json` contains your OAuth2 client credentials
- `token.json` contains your access token
- Add both files to `.gitignore` to avoid committing sensitive data
- The tool requests full Drive access scope - be cautious

## Build

```bash
go build -o gdrivecleanup
./gdrivecleanup
```
