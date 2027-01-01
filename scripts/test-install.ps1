# Run only on a disposable Windows CI runner. Stub GitHub with the local build.
$ErrorActionPreference = 'Stop'
$originalPath = [Environment]::GetEnvironmentVariable('Path','User')
$profileDir = $env:USERPROFILE
$localDir = $env:LOCALAPPDATA
$work = Join-Path $env:TEMP ([guid]::NewGuid().ToString())
$null = New-Item -ItemType Directory $work
$env:USERPROFILE = $work
$env:LOCALAPPDATA = $work
$binary = (Resolve-Path .\recv.exe).Path
$version = (& $binary --version).Split(' ')[1]
$name = "recv_${version}_windows_amd64.exe"
$digest = (Get-FileHash -LiteralPath $binary).Hash
function Invoke-RestMethod($Uri) {
    if ($Uri -ne 'https://api.github.com/repos/Arjunsharmahehe/recv/releases/latest') { throw $Uri }
    return @{ tag_name = "v$version"; assets = @(@{ name = $name; digest = "sha256:$digest" }) }
}
function Invoke-WebRequest([switch]$UseBasicParsing, $Uri, $OutFile) {
    if ($Uri -ne "https://github.com/Arjunsharmahehe/recv/releases/download/v$version/$name") { throw $Uri }
    Copy-Item -LiteralPath $binary -Destination $OutFile
    if ($corrupt) { Add-Content -LiteralPath $OutFile -Value 'bad' }
}
try {
    $corrupt = $false
    $installer = Get-Content -Raw .\install.ps1
    Invoke-Expression $installer
    Invoke-Expression $installer
    $installed = Join-Path $work 'Programs\recv\recv.exe'
    if ((Get-Command recv.exe).Source -ne $installed) { throw 'PATH missing' }
    if (!(Test-Path "$work\.agents\skills\recv\SKILL.md")) { throw 'Skill missing' }
    $corrupt = $true
    try {
        Invoke-Expression $installer
        throw 'Accepted corrupt binary'
    } catch {
        if ($_.Exception.Message -notlike 'Checksum mismatch*') { throw }
    }
    if ((Get-FileHash $installed).Hash -ne $digest) { throw 'Damaged installation' }
} finally {
    [Environment]::SetEnvironmentVariable('Path',$originalPath,'User')
    $env:USERPROFILE = $profileDir
    $env:LOCALAPPDATA = $localDir
    Remove-Item -Recurse -Force -LiteralPath $work
}
