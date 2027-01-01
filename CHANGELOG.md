# recv v0.1.0

Initial public release for Linux and macOS on amd64 and arm64.

- Receive files from a browser over local HTTPS with a built-in QR code.
- Review names and sizes before upload, then stream files to a private destination.
- Run one-shot transfers, set idle and size limits, and diagnose local connectivity.
- Let an agent show the QR, review each offer and approve it through stdin.
- Install the embedded recv skill globally for the current user with the included installer.

The receiver uses a temporary self-signed certificate. Compare the displayed
fingerprint before proceeding. The sender needs a browser on the same IPv4 subnet.
