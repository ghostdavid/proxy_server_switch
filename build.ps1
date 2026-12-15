[CmdletBinding()]
param(
    [switch]$UITest
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$projectRoot = $PSScriptRoot
$version = (Get-Content -LiteralPath (Join-Path $projectRoot 'internal/buildinfo/VERSION') -Raw).Trim()
if ($version -notmatch '^\d+\.\d+\.\d+$') {
    throw 'The project version must use three numeric components.'
}
$config = Get-Content -LiteralPath (Join-Path $projectRoot 'mygo.json') -Raw | ConvertFrom-Json
if ($config.version -ne $version) {
    throw 'mygo.json and internal/buildinfo/VERSION contain different versions.'
}
$manifestPath = Join-Path $projectRoot 'resources/app.manifest'
$manifestText = Get-Content -LiteralPath $manifestPath -Raw
if ($manifestText -notmatch [regex]::Escape('level="asInvoker"')) {
    throw 'The application manifest must use asInvoker.'
}
if ($manifestText -notmatch [regex]::Escape("version=`"$version.0`"")) {
    throw 'The application manifest and project version differ.'
}

$appName = $config.name
if ($appName -cne 'proxy_switch' -or $manifestText -notmatch [regex]::Escape("name=`"$($config.identifier)`"")) {
    throw 'Invalid application name or manifest identity.'
}
$packageName = "$appName-v$version"
$tags = 'mygo_noinspector,mygo_nowebview'
if ($UITest) {
    $packageName += '-e2e'
    $tags = 'e2e'
}
$packageDirectory = Join-Path $projectRoot ".local/$packageName"
$executablePath = Join-Path $packageDirectory "$appName.exe"
$resourcePath = Join-Path $projectRoot "${appName}_windows_amd64.syso"
$iconPath = Join-Path $projectRoot 'resources/app-icon.ico'
New-Item -ItemType Directory -Path $packageDirectory -Force | Out-Null

Push-Location $projectRoot
try {
    & go tool rsrc -arch amd64 -manifest $manifestPath -ico $iconPath -o $resourcePath
    if ($LASTEXITCODE -ne 0) {
        throw 'go tool rsrc failed.'
    }
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    & go build -mod=readonly -buildvcs=false -trimpath -tags $tags `
        -ldflags "-s -w -H=windowsgui -X $appName/internal/buildinfo.Signature=Local" `
        -o $executablePath .
    if ($LASTEXITCODE -ne 0) {
        throw 'go build failed.'
    }
}
finally {
    Pop-Location
    if (Test-Path -LiteralPath $resourcePath) {
        Remove-Item -LiteralPath $resourcePath -Force
    }
}

Copy-Item -LiteralPath (Join-Path $projectRoot 'LICENSE') -Destination (Join-Path $packageDirectory 'LICENSE') -Force
Copy-Item -LiteralPath (Join-Path $projectRoot 'THIRD_PARTY_NOTICES.md') -Destination (Join-Path $packageDirectory 'THIRD_PARTY_NOTICES.md') -Force
if ($UITest) {
    Copy-Item -LiteralPath (Join-Path $projectRoot 'config.example.json') -Destination (Join-Path $packageDirectory 'config.json') -Force
}

[pscustomobject]@{
    Version = "v$version"
    UITest = [bool]$UITest
    Executable = $executablePath
    Package = $packageDirectory
}
