$ErrorActionPreference = "Stop"

$Repo = if ($env:EDIARY_REPO) { $env:EDIARY_REPO } else { "sipocheno/ediary" }
$Release = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest"
$Tag = $Release.tag_name

Write-Host "Installing ediary $Tag for Windows..."

$SetupAsset = $Release.assets | Where-Object { $_.name -like "*windows*setup*.exe" } | Select-Object -First 1
if ($SetupAsset) {
    $Out = Join-Path $env:TEMP $SetupAsset.name
    Invoke-WebRequest -Uri $SetupAsset.browser_download_url -OutFile $Out
    Start-Process -FilePath $Out -Wait
    Write-Host "ediary desktop installed."
    exit 0
}

$ZipAsset = $Release.assets | Where-Object { $_.name -like "*windows-amd64.zip" } | Select-Object -First 1
if (-not $ZipAsset) {
    throw "Could not find Windows release asset for $Tag"
}

$ZipPath = Join-Path $env:TEMP $ZipAsset.name
$Dest = Join-Path $env:LOCALAPPDATA "ediary"
Invoke-WebRequest -Uri $ZipAsset.browser_download_url -OutFile $ZipPath
New-Item -ItemType Directory -Force -Path $Dest | Out-Null
Expand-Archive -Path $ZipPath -DestinationPath $Dest -Force
Write-Host "Installed ediary to $Dest\ediary.exe"
