
## Windows

Use PowerShell. Create a private inbox under the user's profile with
`$inbox = (New-Item -ItemType Directory -Path (Join-Path $env:LOCALAPPDATA ([guid]::NewGuid().ToString()))).FullName`.
Use a local NTFS destination. Run `recv --doctor`, `Get-NetIPConfiguration`,
`Get-NetConnectionProfile`, `Get-NetTCPConnection -LocalPort 8000` and
`Get-NetFirewallProfile` instead of Linux commands. Check the selected
interface and actual port. Ask before changing firewall rules. Limit any
approved exception to recv.exe, the private profile and the intended LAN.
