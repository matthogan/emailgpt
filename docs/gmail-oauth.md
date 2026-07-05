# Gmail OAuth Files

This project expects two local Gmail OAuth files:

```yaml
gmail:
  credentials_file: "~/.config/emailgpt/google_oauth_client.json"
  token_file: "~/.config/emailgpt/google_token.json"
  scope_profile: "draft_only"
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
   - If the Google UI asks for requested scopes under Data Access, add the scopes selected by your config:
     - `draft_only`: `https://www.googleapis.com/auth/gmail.modify` and `https://www.googleapis.com/auth/gmail.compose`
     - `auto_send`: `https://www.googleapis.com/auth/gmail.modify` and `https://www.googleapis.com/auth/gmail.send`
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

The Desktop app client creation screen normally asks only for an application type and name. It does not ask for Gmail scopes. `emailgpt` requests scopes when you run `emailgpt auth`, using either `gmail.scope_profile` or explicit `gmail.scopes` values in your config. Google then shows those requested scopes on the browser consent screen.

## Scope Profiles

`gmail.scope_profile` is the recommended way to choose OAuth permissions:

| Profile | Scopes | When to use |
|---|---|---|
| `draft_only` | `gmail.modify`, `gmail.compose` | Safe default for review mode. Allows reading matching mail, applying labels, and creating drafts. |
| `auto_send` | `gmail.modify`, `gmail.send` | Required when `safety.review_mode` is `send`. Allows reading/labeling mail and sending replies. |

Gmail scopes are not perfectly separated by `emailgpt` feature. Google describes `gmail.modify` as allowing read, compose, and send behavior. In `emailgpt`, `draft_only` means the application is configured and validated to create drafts rather than send automatically.

Advanced users can set `gmail.scopes` directly. When `gmail.scopes` is non-empty, it overrides `gmail.scope_profile`.

## 2. Create the Local Token File

After the credentials file exists, run:

```bash
emailgpt auth
```

The command prints a Google authorization URL and an expected OAuth state value. Open the URL in a browser, approve access for the Gmail account, then paste the full localhost redirect URL back into the terminal when possible.

Google may redirect the browser to a URL that starts with `http://localhost/` after approval. That is expected for a Desktop OAuth client. `emailgpt` validates the `state` parameter when you paste the full redirect URL, then extracts the authorization code.

For example, from a URL like:

```text
http://localhost/?state=RANDOM_STATE_FROM_TERMINAL&code=AUTH_CODE_HERE&scope=...
```

paste the full URL into the terminal. If your browser shows only a bare authorization code, paste that code instead:

```text
AUTH_CODE_HERE
```

When running from WSL, the browser is often a Windows browser while `emailgpt` is running inside Linux. That is fine for the current manual flow because no local callback server is required. If the pasted URL or code fails, rerun `emailgpt auth` and use the fresh URL/code; Google authorization codes are short-lived and can only be used once.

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
- If scopes change later, delete or replace the configured token file and rerun `emailgpt auth` so the token includes the new scopes.
- Revoke access from the Google Account security page if you no longer want the local OAuth client to have Gmail access.
- Google’s setup flow is documented in the Gmail API Go quickstart and OAuth consent screen guide:
  - https://developers.google.com/workspace/gmail/api/quickstart/go
  - https://developers.google.com/workspace/guides/configure-oauth-consent
