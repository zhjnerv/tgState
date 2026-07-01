[CmdletBinding()]
param(
    [string]$FilePath = "",
    [string]$BaseUrl = "https://fujm.qqdk2019.net"
)

$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
$uploader = Join-Path $PSScriptRoot "tgstate-upload.ps1"
$logDir = Join-Path $repoRoot ".local\sharex-upload"
New-Item -ItemType Directory -Force -Path $logDir | Out-Null

function Show-TgStateNotification {
    param(
        [Parameter(Mandatory = $true)]
        [string]$Title,

        [Parameter(Mandatory = $true)]
        [string]$Message,

        [ValidateSet("Info", "Warning", "Error")]
        [string]$Icon = "Info"
    )

    try {
        Add-Type -AssemblyName System.Windows.Forms
        Add-Type -AssemblyName System.Drawing

        $notifyIcon = New-Object System.Windows.Forms.NotifyIcon
        switch ($Icon) {
            "Error" {
                $notifyIcon.Icon = [System.Drawing.SystemIcons]::Error
                $notifyIcon.BalloonTipIcon = [System.Windows.Forms.ToolTipIcon]::Error
                break
            }
            "Warning" {
                $notifyIcon.Icon = [System.Drawing.SystemIcons]::Warning
                $notifyIcon.BalloonTipIcon = [System.Windows.Forms.ToolTipIcon]::Warning
                break
            }
            default {
                $notifyIcon.Icon = [System.Drawing.SystemIcons]::Information
                $notifyIcon.BalloonTipIcon = [System.Windows.Forms.ToolTipIcon]::Info
                break
            }
        }
        $notifyIcon.BalloonTipTitle = $Title
        if ($Message.Length -gt 240) {
            $notifyIcon.BalloonTipText = $Message.Substring(0, 237) + "..."
        } else {
            $notifyIcon.BalloonTipText = $Message
        }
        $notifyIcon.Visible = $true
        $notifyIcon.ShowBalloonTip(5000)
        Start-Sleep -Milliseconds 1200
        $notifyIcon.Dispose()
    }
    catch {
        # Notifications are best-effort; upload should continue even if the shell blocks them.
    }
}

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
    Show-TgStateNotification -Title "tgState 上传失败" -Message "剪贴板中没有可上传的文件路径。" -Icon Error
    throw "No file path found in clipboard."
}

$stamp = Get-Date -Format "yyyyMMdd-HHmmss"
$stdout = Join-Path $logDir "tgstate-upload-$stamp.out.log"
$stderr = Join-Path $logDir "tgstate-upload-$stamp.err.log"
$argsLine = '-NoProfile -ExecutionPolicy Bypass -File "{0}" -FilePath "{1}" -BaseUrl "{2}"' -f $uploader, $FilePath, $BaseUrl
$sharexLog = Join-Path $logDir "tgstate-sharex-$stamp.log"

$process = Start-Process -FilePath "powershell.exe" `
    -ArgumentList $argsLine `
    -RedirectStandardOutput $stdout `
    -RedirectStandardError $stderr `
    -WindowStyle Hidden `
    -PassThru

"Started tgState upload PID $($process.Id): $FilePath" | Set-Content -LiteralPath $sharexLog -Encoding UTF8
Show-TgStateNotification -Title "tgState 开始上传" -Message ("{0}`n目标：{1}" -f (Split-Path -Leaf $FilePath), $BaseUrl) -Icon Info

$process.WaitForExit()
$exitCode = $process.ExitCode
$outLines = @()
$errLines = @()
if (Test-Path -LiteralPath $stdout) {
    $outLines = @(Get-Content -LiteralPath $stdout -ErrorAction SilentlyContinue)
}
if (Test-Path -LiteralPath $stderr) {
    $errLines = @(Get-Content -LiteralPath $stderr -ErrorAction SilentlyContinue)
}

$finalUrl = $outLines |
    Where-Object { $_ -match "^https?://" } |
    Select-Object -Last 1

if ($exitCode -eq 0 -and -not [string]::IsNullOrWhiteSpace($finalUrl)) {
    Add-Content -LiteralPath $sharexLog -Value "Finished tgState upload: $finalUrl" -Encoding UTF8
    Show-TgStateNotification -Title "tgState 上传完成" -Message ("链接已复制到剪贴板。`n{0}" -f $finalUrl) -Icon Info
    return
}

$errorMessage = ($errLines | Where-Object { -not [string]::IsNullOrWhiteSpace($_) } | Select-Object -Last 3) -join "`n"
if ([string]::IsNullOrWhiteSpace($errorMessage)) {
    $errorMessage = ($outLines | Where-Object { -not [string]::IsNullOrWhiteSpace($_) } | Select-Object -Last 3) -join "`n"
}
if ([string]::IsNullOrWhiteSpace($errorMessage)) {
    $errorMessage = "上传进程退出码：$exitCode"
}
Add-Content -LiteralPath $sharexLog -Value "Failed tgState upload with exit code $exitCode. See $stderr" -Encoding UTF8
Show-TgStateNotification -Title "tgState 上传失败" -Message $errorMessage -Icon Error
exit 1
