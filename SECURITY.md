# Security Policy

## Supported Versions

Only the latest major release receives security fixes:

| Version | Supported |
| :--- | :--- |
| `7.2.x` | Yes |
| `< 7.2` | No |

## Reporting a Vulnerability

If you discover a security vulnerability in **ediary**, please do **not** open a public issue containing exploit details or personal data.

1. Use **GitHub Private Vulnerability Reporting** (`Security → Advisories → Report a vulnerability`) in the repository `sipocheno/ediary`.
2. Include a minimal reproduction, affected OS/version, and potential impact.
3. Please redact any real tokens, cookies, school names, or student PII before sending logs or screenshots.

We aim to acknowledge reports within 72 hours and coordinate a fix before public disclosure.

---

## Threat Model (What ediary Protects — and What It Does Not)

ediary is a **local-first** desktop and CLI academic diary. Your academic data stays on your own computer in SQLite (`diary.db` and `profiles/*.db`).

### Protections Implemented
- **Zero telemetry / zero cloud backend:** ediary has no central servers. External requests happen only when you explicitly connect a school portal, enable Telegram bot integration, check GitHub Releases for updates, or open LAN access to your own phone.
- **No secrets in `diary.db`:** Portal JWT tokens, cookies, Telegram bot tokens, Web API tokens, and sync passphrases are never stored in `diary.db` or in portable export bundles.
- **Encrypted `secrets.json` when local PIN is enabled:**
  - When a local PIN is set, `secrets.json` is encrypted on disk using **AES-256-GCM** with a key derived from the PIN via **Argon2id** (random 16-byte salt, memory-hard KDF). No plaintext portal or bot tokens remain inside `secrets.json`.
  - When a local PIN is **not** set, ediary relies on the OS keyring (macOS Keychain, Windows Credential Manager, Linux Secret Service) and mirrors a `0600` owner-readable file (`secrets.json`) so ad-hoc binary rebuilds do not silently lose sessions. **Trade-off:** without a local PIN, any process running under your OS user account can read `secrets.json`.
  - Resetting a forgotten PIN via `ediary -reset-pin` or recovery code wipes the encrypted `secrets.json` so you must sign in again to school portals, while leaving your academic database (`diary.db`) intact.
- **Encrypted folder sync & backups:** `.ediary-bundle.enc` and `ediary-sync.enc` use AES-256-GCM with PBKDF2-HMAC-SHA256 (200k iterations) authenticated encryption.
- **Local Web / LAN API protections:** Cryptographically random 256-bit Bearer token exchanged for an `HttpOnly`, `SameSite=Strict` session cookie; CSRF origin checks; strict CSP; `sw.js` **never** caches `/api/*` responses.
- **Redacted logs & crash reports:** Both rotating logs (`logs/ediary.log`) and crash reports (`crashes/crash-*.log`) automatically scrub JWTs, Bearer headers, cookies, bot tokens, PINs, passwords, and common PII keys with `[REDACTED]`.
- **Privacy Mode:** Blurs grades, averages, and remarks in the main UI, masks numeric grades in OS notifications, and hides sensitive details from the tray menu.
- **Local offline OCR:** Image recognition runs completely offline on-device (Apple Vision, Windows.Media.Ocr, Tesseract on desktop/CLI, or Tesseract4Android on Android). Recognized text and raw image bytes are never logged.
- **CalDAV & peer-sync hardening:** CalDAV app passwords stay in `secrets.json` (never `diary.db`), CalDAV enforces same-origin XML `<D:href>` and HTTPS outside LAN, Web Push rejects private/loopback endpoints (including post-DNS), updates strictly execute only the SHA-256-verified artifact, and HTTPS peer sync supports TOFU TLS certificate fingerprint pinning.

### Out of Scope / Honest Limitations
- **Privacy Mode blur is visual only:** It protects against shoulder-surfing in class or screen sharing — it does **not** encrypt `diary.db` on disk or prevent inspection by someone with access to your OS user account.
- **Compromised OS or malicious local software:** If an attacker already has arbitrary code execution under your user account, administrator/root privileges, or physical access to an unlocked device, no local app can guarantee secrecy of unlocked sessions or in-memory data. Use full-disk encryption (FileVault, BitLocker, LUKS) alongside a local PIN.
- **Plain HTTP on LAN:** When you enable **LAN Phone Access**, traffic inside your home Wi-Fi uses local HTTP protected by your session token. Do not expose the LAN port to the public internet. For remote access outside home, use an encrypted mesh VPN such as **Tailscale** or a TLS reverse proxy.
- **School portal credentials & ESIA:** ediary does not store your Gosuslugi/ESIA password. Login occurs inside a native system WebView backed by a persistent local profile; only the resulting session token/cookie is used for read-only syncing.

---

## Legal Disclaimer & Non-Affiliation

**ediary** is an independent, community-developed, open-source project released under the MIT License.

ediary is **not** affiliated with, endorsed by, sponsored by, or officially connected to any government agency, educational portal, or commercial vendor, including but not limited to:
- **«Петербургское образование»** (`dnevnik2.petersburgedu.ru`)
- **МЭШ / «Моя школа»** (`school.mos.ru`, `myschool.mosreg.ru`)
- **Дневник.ру** (`dnevnik.ru`)
- **ЭлЖур** (`eljur.ru`)
- **Сетевой Город. Образование** (`sgo.egov66.ru`)
- **ЕСИА / Госуслуги**

All trademarks, service marks, and portal names belong to their respective owners. Portal integrations are provided strictly for personal interoperability with your own account data; portal APIs may change at any time without notice.
