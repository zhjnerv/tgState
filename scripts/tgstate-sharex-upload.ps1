[CmdletBinding()]
param(
    [string]$FilePath = "",
    [string]$BaseUrl = "https://fujm2.qqdk2019.net"
)

$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
$uploader = Join-Path $PSScriptRoot "tgstate-upload.ps1"
$logDir = Join-Path $repoRoot ".local\sharex-upload"
New-Item -ItemType Directory -Force -Path $logDir | Out-Null

function Get-ClipboardFile {
    Add-Type -AssemblyName System.Windows.Forms

    $dropList = [System.Windows.Forms.Clipboard]::GetFileDropList()
    if ($dropList -and $dropList.Count -gt 0) {
        return [string]$dropList[0]
    }

    $text = [System.Windows.Forms.Clipboard]::GetText()
    if (-not [string]::IsNullOrWhiteSpace($text)) {
        foreach ($line in ($text -split "`r?`n")) {
            $candidate = $line.Trim().Trim('"')
            if (Test-Path -LiteralPath $candidate -PathType Leaf) {
                return $candidate
            }
        }
    }

    return ""
}

if ([string]::IsNullOrWhiteSpace($FilePath)) {
    $FilePath = Get-ClipboardFile
}

if ([string]::IsNullOrWhiteSpace($FilePath) -or -not (Test-Path -LiteralPath $FilePath -PathType Leaf)) {
    $stamp = Get-Date -Format "yyyyMMdd-HHmmss"
    $errorLog = Join-Path $logDir "tgstate-sharex-$stamp.err.log"
    "No file path found in clipboard." | Set-Content -LiteralPath $errorLog -Encoding UTF8
    throw "No file path found in clipboard."
}

$stamp = Get-Date -Format "yyyyMMdd-HHmmss"
$stdout = Join-Path $logDir "tgstate-upload-$stamp.out.log"
$stderr = Join-Path $logDir "tgstate-upload-$stamp.err.log"
$argsLine = '-NoProfile -ExecutionPolicy Bypass -File "{0}" -FilePath "{1}" -BaseUrl "{2}"' -f $uploader, $FilePath, $BaseUrl

$process = Start-Process -FilePath "powershell.exe" `
    -ArgumentList $argsLine `
    -RedirectStandardOutput $stdout `
    -RedirectStandardError $stderr `
    -WindowStyle Hidden `
    -PassThru

"Started tgState upload PID $($process.Id): $FilePath" | Set-Content -LiteralPath (Join-Path $logDir "tgstate-sharex-$stamp.log") -Encoding UTF8
