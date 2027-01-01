# Security

Use recv on a trusted LAN. Keep the session URL, QR image and agent logs
private. Verify the temporary TLS certificate's SHA-256 fingerprint through
a trusted channel before sending sensitive files. A scanned URL alone
does not authenticate the receiver. Do not expose the port to the internet.

Approval covers names and sizes. A sender can supply different contents
of the same length. IP checks, file extension warnings and rate limits
cannot prove sender identity or make a file safe to execute. Receive into
a private directory outside repositories, startup paths and configuration
folders. Treat names and content as untrusted, including in agent prompts.

For suspected vulnerabilities, use [private vulnerability reporting](https://github.com/Arjunsharmahehe/recv/security/advisories/new).
If unavailable, open a minimal issue requesting
a private contact channel. Omit reproduction details, secrets, session URLs,
QR codes and private file names from public reports.
