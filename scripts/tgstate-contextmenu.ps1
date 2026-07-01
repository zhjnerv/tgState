[CmdletBinding()]
param(
    # tgState 服务地址，写入注册表的 command 模板，默认与本机 sharex 脚本一致
    [string]$BaseUrl = "https://fujm.qqdk2019.net",

    # 右键菜单显示文案
    [string]$MenuText = "tgState 上传",

    # 右键命中时调用包装脚本的解释器。默认探测 pwsh 7，找不到时回退 powershell.exe。
    [string]$PowerShellExe = "",

    # 卸载模式：删除右键菜单项
    [switch]$Remove
)

$ErrorActionPreference = "Stop"

# HKCU\Software\Classes\*\shell 是标准的用户级右键菜单注册位置，对所有文件类型生效，
# 不需要管理员权限。SystemFileAssociations 仅对系统默认动词（open/edit/print）生效，
# 通用自定义动词必须挂在 *\shell 下。
$rootKey = "Registry::HKEY_CURRENT_USER\Software\Classes\*\shell\tgStateUpload"
$commandKey = "$rootKey\command"

# 探测右键命中时的解释器：优先 pwsh 7（无 BOM UTF-8 中文脚本解析正常），
# 找不到则回退 powershell.exe 5.1（要求被调脚本中文只在注释里，本仓库 sharex/upload 满足）。
if ([string]::IsNullOrWhiteSpace($PowerShellExe)) {
    $pwsh = Get-Command "pwsh.exe" -ErrorAction SilentlyContinue
    if ($pwsh) {
        $PowerShellExe = $pwsh.Source
    } else {
        $PowerShellExe = "powershell.exe"
    }
}

# 解析仓库根与包装脚本绝对路径，硬编码进注册表（注册表里必须是静态字符串，运行时不再计算）
$repoRoot = Split-Path -Parent $PSScriptRoot
$wrapperScript = Join-Path $PSScriptRoot "tgstate-sharex-upload.ps1"
$resolvedWrapper = (Resolve-Path -LiteralPath $wrapperScript).Path

if (-not $Remove -and -not (Test-Path -LiteralPath $resolvedWrapper -PathType Leaf)) {
    throw "找不到包装脚本：$resolvedWrapper"
}

if ($Remove) {
    if (Test-Path -LiteralPath $rootKey) {
        Remove-Item -LiteralPath $rootKey -Recurse -Force
        Write-Output "已移除右键菜单项：$rootKey"
    } else {
        Write-Output "右键菜单项不存在，无需移除：$rootKey"
    }
    return
}

# 幂等：先清理旧项再写入，保证可重复执行
if (Test-Path -LiteralPath $rootKey) {
    Remove-Item -LiteralPath $rootKey -Recurse -Force
}

# 创建菜单项主键并设置显示文案
New-Item -Path $rootKey -Force | Out-Null
Set-ItemProperty -LiteralPath $rootKey -Name "(Default)" -Value $MenuText
# 菜单项图标：复用解释器自带图标，零额外资源
Set-ItemProperty -LiteralPath $rootKey -Name "Icon" -Value "$PowerShellExe,0"

# 创建 command 子键。默认值是 shell 命中的实际命令行：
#   "%1" 带引号 —— shell 把选中文件完整路径替换进 %1，含空格/中文路径靠这对引号保护
#   -FilePath 直接走 tgstate-sharex-upload.ps1 的参数分支，跳过剪贴板取数
#   开始/完成/失败三段通知全部复用包装脚本现有逻辑，无需改动
New-Item -Path $commandKey -Force | Out-Null
$commandLine = '"{0}" -NoProfile -ExecutionPolicy Bypass -File "{1}" -FilePath "%1" -BaseUrl "{2}"' -f $PowerShellExe, $resolvedWrapper, $BaseUrl
Set-ItemProperty -LiteralPath $commandKey -Name "(Default)" -Value $commandLine

Write-Output "已安装右键菜单项：$MenuText"
Write-Output "  解释器：$PowerShellExe"
Write-Output "  位置：$rootKey"
Write-Output "  命令：$commandLine"
Write-Output "右键任意文件即可上传。卸载请运行：pwsh .\scripts\tgstate-contextmenu.ps1 -Remove"
