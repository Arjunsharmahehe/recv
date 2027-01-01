# Install the latest stable recv release for the current Windows user.
& {
    $ErrorActionPreference = 'Stop'
    if ($env:OS -ne 'Windows_NT') { throw 'Use install.sh on Linux or macOS.' }
    $cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    $arch = switch ($cpu) {
        'AMD64' { 'amd64' }
        'ARM64' { 'arm64' }
        default { throw "Unsupported Windows architecture: $cpu" }
    }
    $repo = 'Arjunsharmahehe/recv'
    $release = Invoke-RestMethod -Uri "https://api.github.com/repos/$repo/releases/latest"
    $tag = $release.tag_name
    if ($tag -cnotmatch '^v[0-9]+\.[0-9]+\.[0-9]+$') { throw 'Invalid release tag.' }
    $version = $tag.Substring(1)
    $name = "recv_${version}_windows_${arch}.exe"
    $asset = @($release.assets | Where-Object { $_.name -ceq $name })
    if ($asset.Count -ne 1) { throw "No Windows $arch binary is available for $tag yet." }
    if ($asset[0].digest -notmatch '^sha256:[0-9a-f]{64}$') { throw 'Missing release checksum.' }

    $bin = Join-Path $env:LOCALAPPDATA 'Programs\recv'
    $target = Join-Path $bin 'recv.exe'
    $temp = Join-Path $bin ("recv-" + [guid]::NewGuid() + ".exe")
    $null = New-Item -ItemType Directory -Force -Path $bin
    $ProgressPreference = 'SilentlyContinue'
    try {
        Invoke-WebRequest -UseBasicParsing -Uri "https://github.com/$repo/releases/download/$tag/$name" -OutFile $temp
        if ("sha256:$((Get-FileHash -LiteralPath $temp -Algorithm SHA256).Hash)" -ne $asset[0].digest) {
            throw 'Checksum mismatch. Installation stopped.'
        }
        $reported = & $temp --version
        if ($LASTEXITCODE -ne 0 -or $reported -cne "recv $version") { throw 'Version check failed.' }
        & $temp --install-skill
        if ($LASTEXITCODE -ne 0) { throw 'Could not install the recv skill. Existing files were preserved.' }
        if (Test-Path -LiteralPath $target) {
            [IO.File]::Replace($temp, $target, "$temp.bak")
            Remove-Item -LiteralPath "$temp.bak"
        } else {
            [IO.File]::Move($temp, $target)
        }
    } finally {
        if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp }
    }

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (($userPath -split ';') -notcontains $bin) {
        [Environment]::SetEnvironmentVariable('Path', "$bin;$userPath", 'User')
    }
    if (($env:Path -split ';') -notcontains $bin) { $env:Path = "$bin;$env:Path" }
    Write-Host "Installed recv $version at $target. Run recv update for future releases."
    Write-Host 'Restart your agent to discover the skill, then paste this prompt:'
    Write-Host 'Use the recv skill on Windows. Run recv --doctor, check the LAN and Windows Firewall, and help me receive one expected test image from my phone. Show the QR and fingerprint privately. Ask before changing network or firewall settings.'
}
