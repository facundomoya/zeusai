$ErrorActionPreference = "Stop"

$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$dir = Join-Path $env:LOCALAPPDATA "Programs\zeusai"
New-Item -ItemType Directory -Force $dir | Out-Null
Invoke-WebRequest "https://github.com/facundomoya/zeusai/releases/latest/download/zeusai-windows-$arch.exe" -OutFile (Join-Path $dir "zeusai.exe")
Write-Host "Installed Zeus in $dir\zeusai.exe"

$path = [Environment]::GetEnvironmentVariable("Path", "User")
if (($path -split ";") -notcontains $dir) {
    [Environment]::SetEnvironmentVariable("Path", (($path, $dir) | Where-Object { $_ }) -join ";", "User")
    Write-Host "Added $dir to your PATH. Open a new terminal."
}
Write-Host "Open a project folder and run: zeusai"
