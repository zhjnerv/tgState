[CmdletBinding()]
param(
    [string]$WrapperPath = "",
    [switch]$CheckOnly
)

$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
$logDir = Join-Path $repoRoot ".local\sharex-upload"
New-Item -ItemType Directory -Force -Path $logDir | Out-Null
$logPath = Join-Path $logDir "tgstate-hotkey.log"

function Write-HotkeyLog {
    param(
        [Parameter(Mandatory = $true)]
        [string]$Message
    )

    $line = "{0} {1}" -f (Get-Date -Format "yyyy-MM-dd HH:mm:ss"), $Message
    Add-Content -LiteralPath $logPath -Value $line -Encoding UTF8
}

if ([string]::IsNullOrWhiteSpace($WrapperPath)) {
    $WrapperPath = Join-Path $PSScriptRoot "tgstate-sharex-upload.ps1"
}

$resolvedWrapper = (Resolve-Path -LiteralPath $WrapperPath).Path
$powerShellExe = "powershell.exe"
$pwsh = Get-Command "pwsh.exe" -ErrorAction SilentlyContinue
if ($pwsh) {
    $powerShellExe = $pwsh.Source
}
$createdNew = $false
$mutex = [System.Threading.Mutex]::new($true, "Local\tgstate-sharex-hotkey", [ref]$createdNew)
if (-not $createdNew) {
    Write-HotkeyLog "Another hotkey watcher is already running."
    return
}

$registered = $false

try {
    Add-Type -TypeDefinition @"
using System;
using System.Runtime.InteropServices;

public static class TgStateHotkeyNative
{
    public const int WM_HOTKEY = 0x0312;

    [StructLayout(LayoutKind.Sequential)]
    public struct POINT
    {
        public int x;
        public int y;
    }

    [StructLayout(LayoutKind.Sequential)]
    public struct MSG
    {
        public IntPtr hwnd;
        public uint message;
        public UIntPtr wParam;
        public IntPtr lParam;
        public uint time;
        public POINT pt;
    }

    [DllImport("user32.dll", SetLastError = true)]
    public static extern bool RegisterHotKey(IntPtr hWnd, int id, uint fsModifiers, uint vk);

    [DllImport("user32.dll", SetLastError = true)]
    public static extern bool UnregisterHotKey(IntPtr hWnd, int id);

    [DllImport("user32.dll", SetLastError = true)]
    public static extern int GetMessage(out MSG lpMsg, IntPtr hWnd, uint wMsgFilterMin, uint wMsgFilterMax);
}
"@

    $hotkeyID = 0x5473
    $modAlt = 0x0001
    $modControl = 0x0002
    $modNoRepeat = 0x4000
    $vkG = 0x47
    $modifiers = $modAlt -bor $modControl -bor $modNoRepeat

    if (-not [TgStateHotkeyNative]::RegisterHotKey([IntPtr]::Zero, $hotkeyID, [uint32]$modifiers, [uint32]$vkG)) {
        $code = [Runtime.InteropServices.Marshal]::GetLastWin32Error()
        throw "RegisterHotKey Ctrl+Alt+G failed. Win32 error: $code"
    }
    $registered = $true
    Write-HotkeyLog "Registered Ctrl+Alt+G for $resolvedWrapper"

    if ($CheckOnly) {
        Write-Output "Ctrl+Alt+G registration check succeeded."
        return
    }

    while ($true) {
        $msg = New-Object TgStateHotkeyNative+MSG
        $result = [TgStateHotkeyNative]::GetMessage([ref]$msg, [IntPtr]::Zero, 0, 0)
        if ($result -eq -1) {
            $code = [Runtime.InteropServices.Marshal]::GetLastWin32Error()
            throw "GetMessage failed. Win32 error: $code"
        }
        if ($result -eq 0) {
            break
        }

        if ($msg.message -eq [TgStateHotkeyNative]::WM_HOTKEY -and $msg.wParam.ToUInt32() -eq $hotkeyID) {
            Write-HotkeyLog "Hotkey triggered."
            $stamp = Get-Date -Format "yyyyMMdd-HHmmss"
            $wrapperStdout = Join-Path $logDir "tgstate-wrapper-$stamp.out.log"
            $wrapperStderr = Join-Path $logDir "tgstate-wrapper-$stamp.err.log"
            $argsLine = '-NoProfile -ExecutionPolicy Bypass -File "{0}"' -f $resolvedWrapper
            $process = Start-Process -FilePath $powerShellExe `
                -ArgumentList $argsLine `
                -RedirectStandardOutput $wrapperStdout `
                -RedirectStandardError $wrapperStderr `
                -WindowStyle Hidden `
                -PassThru
            Write-HotkeyLog "Started upload wrapper PID $($process.Id). Logs: $wrapperStdout $wrapperStderr"
        }
    }
}
catch {
    Write-HotkeyLog "ERROR $($_.Exception.Message)"
    throw
}
finally {
    if ($registered) {
        [void][TgStateHotkeyNative]::UnregisterHotKey([IntPtr]::Zero, $hotkeyID)
        Write-HotkeyLog "Unregistered Ctrl+Alt+G."
    }
    if ($createdNew) {
        $mutex.ReleaseMutex()
    }
    $mutex.Dispose()
}
