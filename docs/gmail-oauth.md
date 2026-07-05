# Gmail OAuth Files

This project expects two local Gmail OAuth files:

```yaml
gmail:
  credentials_file: "~/.config/emailgpt/google_oauth_client.json"
  token_file: "~/.config/emailgpt/google_token.json"
```

`google_oauth_client.json` is downloaded from Google Cloud. `google_token.json` is created locally by `emailgpt auth` after you approve access in a browser.

## 1. Create the OAuth client JSON

There are two related Google Cloud setup steps:

1. Configure the OAuth consent screen. This is the app registration/branding and permission screen Google shows when you authorize access.
2. Create credentials. For `emailgpt`, create an `OAuth 2.0 Client ID` with application type `Desktop app`.

Do not create an API key for Gmail mailbox access. API keys do not authorize access to private user mail. Do not create a service account for a personal Gmail mailbox. Service accounts are only suitable for Gmail access in specific Google Workspace domain-wide delegation setups managed by a Workspace administrator.

1. Open the Google Cloud Console and select or create a project.
2. Enable the Gmail API for that project.
3. Configure the OAuth consent screen under Google Auth platform.
   - For personal testing, use an external app in testing mode.
   - Add the Gmail account that will run `emailgpt` as a test user.
   - If the Google UI asks for requested scopes under Data Access, add the scopes from your config:
     - `https://www.googleapis.com/auth/gmail.modify`
     - `https://www.googleapis.com/auth/gmail.send`
4. Create credentials under Google Auth platform > Clients.
5. Choose `OAuth 2.0 Client ID`.
   - Application type: `Desktop app`.
   - Name: for example, `emailgpt local`.
6. Download the client JSON file.
7. Install it at the path configured for `credentials_file`:

```bash
mkdir -p ~/.config/emailgpt
install -m 600 ~/Downloads/client_secret_*.json ~/.config/emailgpt/google_oauth_client.json
```

If your browser saves the file under a different name, replace `~/Downloads/client_secret_*.json` with the actual downloaded path.

The Desktop app client creation screen normally asks only for an application type and name. It does not ask for Gmail scopes. `emailgpt` requests scopes when you run `emailgpt auth`, using the `gmail.scopes` values in your config. Google then shows those requested scopes on the browser consent screen.

## 2. Create the Local Token File

After the credentials file exists, run:

```bash
emailgpt auth
```

The command prints a Google authorization URL. Open it in a browser, approve access for the Gmail account, copy the authorization code, and paste it back into the terminal.

Google may redirect the browser to a URL that starts with `http://localhost/` after approval. That is expected for a Desktop OAuth client. `emailgpt` does not currently require that browser redirect to load successfully; the important part is the `code` query parameter in the browser address bar.

For example, from a URL like:

```text
http://localhost/?state=state-token&code=AUTH_CODE_HERE&scope=...
```

copy only:

```text
AUTH_CODE_HERE
```

Then paste that value into the terminal where `emailgpt auth` is waiting at `Code:`.

When running from WSL, the browser is often a Windows browser while `emailgpt` is running inside Linux. That is fine for the current manual flow because no local callback server is required. If the pasted code fails, rerun `emailgpt auth` and use the fresh code; Google authorization codes are short-lived and can only be used once.

On success, `emailgpt` writes:

```text
~/.config/emailgpt/google_token.json
```

That file contains OAuth access and refresh tokens. Keep it private:

```bash
chmod 600 ~/.config/emailgpt/google_token.json
```

## 3. Verify

Run:

```bash
emailgpt doctor
emailgpt gmail labels ensure
```

`doctor` should be able to load the token and query the Gmail profile. `gmail labels ensure` should create or confirm the labels configured in `scanner.received_label`, `scanner.ignored_label`, `scanner.processed_label`, and `scanner.error_label`.

## Notes

- Do not commit either JSON file.
- If authorization fails with a testing/access error, confirm the Gmail account is listed as an OAuth test user.
- If scopes change later, rerun `emailgpt auth` so the token includes the new scopes.
- Google’s setup flow is documented in the Gmail API Go quickstart and OAuth consent screen guide:
  - https://developers.google.com/workspace/gmail/api/quickstart/go
  - https://developers.google.com/workspace/guides/configure-oauth-consent
