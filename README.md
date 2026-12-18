# ScopeGaurd

Local, single-admin GitHub access audit. A Go binary serves the embedded React and Tailwind UI and stores data in SQLite. Authentication to GitHub uses a dedicated GitHub App. No PAT or OAuth grant is needed.

[Design and project requirements](docs/design/implementation_plan.md)

## First run

1. Run `make build` and then `./scopegaurd` from this directory. Use Go 1.27.5+, Node 24+ and npm. The build generates the embedded assets before compiling Go.
2. Open http://127.0.0.1:8791 and sign in with the contents of `data/admin.password`. Keep that file and the entire data directory private. The local admin session lasts 12 hours.
3. Settings opens automatically until a connection is verified. Choose **Create app**. Supply the organization login for an organization or leave it blank for a personal account. Continue to GitHub, review the read permissions, and approve creation. The callback exchanges the temporary code on the server. The local app must stay running during registration.
4. Alternatively use **App ID** and the private key downloaded under **General → Private keys** in GitHub's developer settings. Upload or paste the PEM directly in Settings. Use **Test & connect**. A saved key is never displayed again. Generate a fresh key to rotate it, verify the new connection, then revoke the old key on GitHub.
5. Use **Install app** to choose the account and repositories on GitHub. Return to ScopeGaurd and press **Scan now**. A saved connection with zero installations has no inventory yet. Schedule subsequent scans every 1–720 hours. The default is 24.

### GitHub App permissions

Use read-only access for every entry. The scanner rejects elevated grants. GitHub automatically supplies repository metadata access.

| Scope | Permissions |
| --- | --- |
| Repository | Administration, Actions, Contents, Secrets, Checks, Deployments, Pull requests, Issues |
| Organization | Administration, Personal access tokens, Personal access token requests, Secrets |

For local-only use leave webhooks disabled. To enable, expose only the webhook endpoint via HTTPS, generate and copy a secret in Settings, save, and configure the same secret on GitHub. Set the payload URL to the public host plus `/webhooks/github` and content type to JSON. Subscribe to push, pull request, check run, deployment, issue comment and workflow run events as appropriate. Installation changes queue a full scan. Payloads over 2 MiB are rejected. Last delivery is shown in Settings.

### Interpreting results

- Scans discover the audit app's installations. Organization app listings and token metadata depend on GitHub permissions and plan availability. Other apps' selected repositories may be unknown. Personal scans cannot enumerate unrelated installations. Add personal apps, OAuth apps and classic PATs as manual records under **Apps & tokens**. Enter display names only.
- A partial scan counts all warnings and lists the first 30. Previously observed records missing from a partial scan are marked unverified. A complete scan removes absent records. The drift feed stores changes and acknowledgments. The initial scan records additions.
- Activity uses GitHub timestamps where available and a recent sample of bot activity elsewhere. Staleness after 90 days is a review prompt. No observation does not prove inactivity. The drawer shows up to 50 changes to last-use timestamps. Review and exemption dates use UTC. An exemption with no end date remains active until removed.
- Workflow analysis inspects current workflow files for write permissions and external action references without full commit pins. It does not evaluate expressions, recursively expand reusable workflows, or inspect container tags. Actions secrets are collected as names and update times only.
- Search, filter and export the current inventory or Actions view as CSV or JSON. Treat exports as sensitive. Local state and snapshots contain inventory metadata and notes in plaintext. Only the credential bundle uses AES-256-GCM. Snapshots and drift history have no automatic retention limit. This implementation is designed for small inventories and loads current state and drift history into memory.

## Deployment

The defaults are loopback-only. Set `LISTEN` to the bind address, `APP_URL` to the exact browser origin without a path, and `DATA_DIR` to the persistent storage directory. For remote access use a trusted HTTPS reverse proxy preserving the original Host header. Do not log callback query strings. Use a strong `ADMIN_PASSWORD` and provide `APP_MASTER_KEY` as 64 hexadecimal characters from a secret store. Without those variables the binary generates private files under the data directory. Back up the key separately. Stop the app before copying the directory for a consistent backup.

**Tailscale Serve** can share a loopback instance with your tailnet. Set `APP_URL` to the exact HTTPS origin, including the port, before starting the binary. For example, use `APP_URL=https://host.example.ts.net:8791 ./scopegaurd` with your own machine name. In another terminal run `tailscale serve --bg --https=8791 http://127.0.0.1:8791`. Use an available port and keep webhooks disabled for a tailnet-only deployment.

**Docker Compose** uses a separate named volume and requires both secrets. Example for a fresh deployment, run once and retain the generated file securely. Stop the native process first if it occupies the same port.

```sh
(umask 077 && set -C && printf 'ADMIN_PASSWORD=%s\nAPP_MASTER_KEY=%s\n' "$(openssl rand -hex 32)" "$(openssl rand -hex 32)" > .env)
docker compose up -d --build
curl -fsS http://127.0.0.1:8791/healthz
```

**systemd** user unit example for this checkout. Save as ~/.config/systemd/user/scopegaurd.service and run `systemctl --user daemon-reload` and `systemctl --user enable --now scopegaurd` if persistent startup is desired.

```ini
[Unit]
Description=ScopeGaurd GitHub audit
[Service]
WorkingDirectory=%h/projects/ScopeGaurd
ExecStart=%h/projects/ScopeGaurd/scopegaurd
Restart=on-failure
UMask=0077
NoNewPrivileges=yes
[Install]
WantedBy=default.target
```

## Verification

Run `make test` to rebuild, vet, run race-enabled Go tests with coverage, and run Playwright against a temporary local database. Set `CHROMIUM` if your executable is outside /usr/bin/chromium. The tests use mock GitHub responses. Verify actual installation discovery, coverage warnings and delivery status with your own GitHub App before relying on a report.

See GitHub's [manifest documentation](https://docs.github.com/en/apps/sharing-github-apps/registering-a-github-app-from-a-manifest), [installation API](https://docs.github.com/en/rest/apps/installations), and [organization token API](https://docs.github.com/en/rest/orgs/personal-access-tokens).
