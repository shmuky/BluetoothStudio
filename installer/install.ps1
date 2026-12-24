$ErrorActionPreference = "Stop"
$BaseUrl = if ($env:BTSTUDIO_UPDATE_URL) { $env:BTSTUDIO_UPDATE_URL.TrimEnd("/") } else { "https://ironbit.shmuky.dev/releases/bluetooth-studio" }
$Channel = if ($env:BTSTUDIO_UPDATE_CHANNEL) { $env:BTSTUDIO_UPDATE_CHANNEL } else { "stable" }
$Arch = if ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture -eq "Arm64") { "arm64" } else { "amd64" }
$Platform = "windows-$Arch"

Write-Host "Installing Bluetooth Studio ($Platform, channel=$Channel) from $BaseUrl ..."
$Manifest = Invoke-RestMethod -Uri "$BaseUrl/$Channel/manifest.json" -Headers @{ "User-Agent" = "BluetoothStudio-Installer/1.0" }
$Art = $Manifest.artifacts.$Platform
if (-not $Art) { throw "No artifact for $Platform in manifest $($Manifest.version)" }

$InstallDir = Join-Path $env:LOCALAPPDATA "BluetoothStudio"
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
$BinPath = Join-Path $InstallDir "btstudio.exe"
$TmpPath = "$BinPath.tmp"

Invoke-WebRequest -Uri $Art.url -OutFile $TmpPath -Headers @{ "User-Agent" = "BluetoothStudio-Installer/1.0" }
$Hash = (Get-FileHash -Path $TmpPath -Algorithm SHA256).Hash.ToLower()
if ($Hash -ne $Art.sha256.ToLower()) {
    Remove-Item -Force $TmpPath
    throw "SHA-256 mismatch! Expected $($Art.sha256), got $Hash"
}
Move-Item -Force $TmpPath $BinPath

# Add to User PATH so IronHost agents and terminal users can run `btstudio` directly
$UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
if (-not ($UserPath -split ";" | Where-Object { $_ -eq $InstallDir })) {
    [Environment]::SetEnvironmentVariable("Path", "$UserPath;$InstallDir", "User")
    Write-Host "Added $InstallDir to User PATH."
}

Write-Host "Installed Bluetooth Studio v$($Manifest.version) to $BinPath"
Write-Host "Run 'btstudio' to open the desktop app, or 'btstudio agent-guide' for IronHost agent usage."
