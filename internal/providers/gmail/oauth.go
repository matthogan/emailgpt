package gmail

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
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
	state, err := randomOAuthState(rand.Reader)
	if err != nil {
		return err
	}
	url := cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.ApprovalForce)
	fmt.Printf("Open this URL in a browser, then paste the full localhost redirect URL or authorization code:\n%s\n\nExpected state: %s\nCode or redirect URL: ", url, state)
	reader := bufio.NewReader(os.Stdin)
	input, err := reader.ReadString('\n')
	if err != nil {
		return err
	}
	code, err := authorizationCodeFromInput(input, state)
	if err != nil {
		return err
	}
	tok, err := cfg.Exchange(ctx, code)
	if err != nil {
		return err
	}
	return saveToken(tokenFile, tok)
}

func randomOAuthState(r io.Reader) (string, error) {
	var b [32]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func authorizationCodeFromInput(raw, expectedState string) (string, error) {
	input := strings.TrimSpace(raw)
	if input == "" {
		return "", errors.New("authorization code is required")
	}
	if !strings.HasPrefix(input, "http://") && !strings.HasPrefix(input, "https://") {
		return input, nil
	}
	u, err := url.Parse(input)
	if err != nil {
		return "", err
	}
	values := u.Query()
	if got := values.Get("state"); got != expectedState {
		return "", fmt.Errorf("oauth state mismatch")
	}
	code := strings.TrimSpace(values.Get("code"))
	if code == "" {
		return "", errors.New("redirect URL did not contain an authorization code")
	}
	return code, nil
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
