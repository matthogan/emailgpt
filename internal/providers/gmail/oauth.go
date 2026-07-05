package gmail

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

func OAuthConfig(ctx context.Context, credentialsFile string, scopes []string) (*oauth2.Config, error) {
	b, err := os.ReadFile(credentialsFile) // #nosec G304 -- configured local OAuth client file path.
	if err != nil {
		return nil, err
	}
	return google.ConfigFromJSON(b, scopes...)
}

func HTTPClient(ctx context.Context, credentialsFile, tokenFile string, scopes []string) (*http.Client, error) {
	cfg, err := OAuthConfig(ctx, credentialsFile, scopes)
	if err != nil {
		return nil, err
	}
	tok, err := tokenFromFile(tokenFile)
	if err != nil {
		return nil, err
	}
	return cfg.Client(ctx, tok), nil
}

func RunInstalledAppAuth(ctx context.Context, credentialsFile, tokenFile string, scopes []string) error {
	cfg, err := OAuthConfig(ctx, credentialsFile, scopes)
	if err != nil {
		return err
	}
	url := cfg.AuthCodeURL("state-token", oauth2.AccessTypeOffline, oauth2.ApprovalForce)
	fmt.Printf("Open this URL in a browser, then paste the authorization code:\n%s\n\nCode: ", url)
	reader := bufio.NewReader(os.Stdin)
	code, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	tok, err := cfg.Exchange(ctx, strings.TrimSpace(code))
	if err != nil {
		return err
	}
	return saveToken(tokenFile, tok)
}

func tokenFromFile(path string) (*oauth2.Token, error) {
	f, err := os.Open(path) // #nosec G304 -- configured local OAuth token file path.
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var tok oauth2.Token
	return &tok, json.NewDecoder(f).Decode(&tok)
}

func saveToken(path string, tok *oauth2.Token) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600) // #nosec G304 -- configured local OAuth token file path.
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(tok) // #nosec G117 -- token is intentionally persisted to the configured 0600 token file.
}
