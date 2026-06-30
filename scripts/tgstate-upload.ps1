[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$FilePath,

    [Parameter(Mandatory = $true)]
    [string]$BaseUrl,

    [string]$Pass = ""
)

$ErrorActionPreference = "Stop"
$ChunkSize = 16MB
$DefaultHeaders = @{
    "User-Agent"      = "curl/8.0.0"
    "Accept"          = "*/*"
    "Accept-Encoding" = "identity"
}

Add-Type -AssemblyName System.Net.Http

function Get-ApiUrl {
    param(
        [Parameter(Mandatory = $true)]
        [string]$Path
    )

    $url = $BaseUrl.TrimEnd("/") + $Path
    if (-not [string]::IsNullOrWhiteSpace($Pass)) {
        $url = $url + "?pass=" + [System.Uri]::EscapeDataString($Pass)
    }
    return $url
}

function Invoke-ChunkUpload {
    param(
        [Parameter(Mandatory = $true)]
        [System.Net.Http.HttpClient]$Client,

        [Parameter(Mandatory = $true)]
        [string]$Uri,

        [Parameter(Mandatory = $true)]
        [byte[]]$Bytes,

        [Parameter(Mandatory = $true)]
        [string]$Name
    )

    $curl = Get-Command curl.exe -ErrorAction SilentlyContinue
    $tempChunkPath = [System.IO.Path]::GetTempFileName()
    [System.IO.File]::WriteAllBytes($tempChunkPath, $Bytes)

    $lastError = $null
    try {
        for ($attempt = 1; $attempt -le 3; $attempt++) {
            $content = $null
            try {
                if ($curl) {
                    $form = "image=@$tempChunkPath;filename=$Name;type=application/octet-stream"
                    $body = & curl.exe -sS --fail-with-body --max-time 1800 `
                        -H "User-Agent: curl/8.0.0" `
                        -H "Accept: */*" `
                        -F $form `
                        $Uri
                    if ($LASTEXITCODE -ne 0) {
                        throw "分片上传 curl 失败：exit $LASTEXITCODE $body"
                    }
                } else {
                    $safeName = $Name.Replace("`r", "").Replace("`n", "").Replace('"', "%22")
                    $boundary = "----tgstate-upload-boundary-" + [Guid]::NewGuid().ToString("N")
                    $head = "--$boundary`r`nContent-Disposition: form-data; name=`"image`"; filename=`"$safeName`"`r`nContent-Type: application/octet-stream`r`n`r`n"
                    $tail = "`r`n--$boundary--`r`n"
                    $headBytes = [System.Text.Encoding]::UTF8.GetBytes($head)
                    $tailBytes = [System.Text.Encoding]::UTF8.GetBytes($tail)
                    $payload = New-Object byte[] ($headBytes.Length + $Bytes.Length + $tailBytes.Length)
                    [Buffer]::BlockCopy($headBytes, 0, $payload, 0, $headBytes.Length)
                    [Buffer]::BlockCopy($Bytes, 0, $payload, $headBytes.Length, $Bytes.Length)
                    [Buffer]::BlockCopy($tailBytes, 0, $payload, $headBytes.Length + $Bytes.Length, $tailBytes.Length)
                    $content = [System.Net.Http.ByteArrayContent]::new($payload)
                    $content.Headers.ContentType = [System.Net.Http.Headers.MediaTypeHeaderValue]::Parse("multipart/form-data; boundary=$boundary")

                    $response = $Client.PostAsync($Uri, $content).GetAwaiter().GetResult()
                    $bodyBytes = $response.Content.ReadAsByteArrayAsync().GetAwaiter().GetResult()
                    $body = [System.Text.Encoding]::UTF8.GetString($bodyBytes)
                    if (-not $response.IsSuccessStatusCode) {
                        throw "分片上传 HTTP 失败：$($response.StatusCode) $body"
                    }
                }
                $result = $body | ConvertFrom-Json
                if ($result.code -ne 1) {
                    throw "分片上传失败：$($result.message)"
                }
                return $result
            }
            catch {
                $lastError = $_
                if ($attempt -ge 3) {
                    throw
                }
                Start-Sleep -Seconds ([Math]::Min(30, 5 * $attempt))
            }
            finally {
                if ($content) {
                    $content.Dispose()
                }
            }
        }
        throw $lastError
    }
    finally {
        Remove-Item -LiteralPath $tempChunkPath -Force -ErrorAction SilentlyContinue
    }
}

function Invoke-CompleteUpload {
    param(
        [Parameter(Mandatory = $true)]
        [string]$Uri,

        [Parameter(Mandatory = $true)]
        [string]$FileName,

        [Parameter(Mandatory = $true)]
        [Int64]$Size,

        [Parameter(Mandatory = $true)]
        [string[]]$Chunks
    )

    $payload = @{
        filename = $FileName
        size     = $Size
        chunks   = @($Chunks)
    } | ConvertTo-Json -Depth 5 -Compress

    return Invoke-RestMethod -Method Post -Uri $Uri -Headers $DefaultHeaders -ContentType "application/json; charset=utf-8" -Body $payload
}

if (-not (Test-Path -LiteralPath $FilePath -PathType Leaf)) {
    throw "文件不存在：$FilePath"
}

$resolvedPath = (Resolve-Path -LiteralPath $FilePath).Path
$fileInfo = Get-Item -LiteralPath $resolvedPath
if ($fileInfo.Length -le 0) {
    throw "文件大小必须大于 0"
}

$chunkUrl = Get-ApiUrl "/api/upload/chunk"
$completeUrl = Get-ApiUrl "/api/upload/complete"
$totalChunks = [int][Math]::Ceiling($fileInfo.Length / $ChunkSize)
$chunkIDs = New-Object System.Collections.Generic.List[string]
$client = [System.Net.Http.HttpClient]::new()
$client.Timeout = [TimeSpan]::FromMinutes(30)
$client.DefaultRequestHeaders.UserAgent.ParseAdd($DefaultHeaders["User-Agent"])
$client.DefaultRequestHeaders.Accept.ParseAdd($DefaultHeaders["Accept"])
$client.DefaultRequestHeaders.AcceptEncoding.ParseAdd("identity")
$stream = [System.IO.File]::OpenRead($resolvedPath)

try {
    $buffer = New-Object byte[] $ChunkSize
    $index = 0
    while (($read = $stream.Read($buffer, 0, $buffer.Length)) -gt 0) {
        $index++
        Write-Progress -Activity "tgState 上传" -Status "上传分片 $index / $totalChunks" -PercentComplete (($index / $totalChunks) * 100)

        $chunkBytes = New-Object byte[] $read
        [Array]::Copy($buffer, 0, $chunkBytes, 0, $read)
        Write-Output ("Uploading chunk {0} / {1}" -f $index, $totalChunks)
        $chunkName = "chunk-{0:D5}.bin" -f $index
        $result = Invoke-ChunkUpload -Client $client -Uri $chunkUrl -Bytes $chunkBytes -Name $chunkName

        $chunkID = [string]$result.message
        $chunkID = $chunkID.Trim()
        if ($chunkID.StartsWith("/d/")) {
            $chunkID = $chunkID.Substring(3)
        }
        if ([string]::IsNullOrWhiteSpace($chunkID)) {
            throw "分片 $index 返回了空 FileID"
        }
        $chunkIDs.Add($chunkID)
    }
}
finally {
    Write-Progress -Activity "tgState 上传" -Completed
    $stream.Dispose()
    $client.Dispose()
}

$completeResult = Invoke-CompleteUpload -Uri $completeUrl -FileName $fileInfo.Name -Size $fileInfo.Length -Chunks $chunkIDs.ToArray()
if ($completeResult.code -ne 1) {
    throw "索引提交失败：$($completeResult.message)"
}

$finalUrl = [string]$completeResult.url
if ([string]::IsNullOrWhiteSpace($finalUrl)) {
    $finalUrl = $BaseUrl.TrimEnd("/") + [string]$completeResult.message
}

try {
    Set-Clipboard -Value $finalUrl
}
catch {
    Write-Warning "写入剪贴板失败：$($_.Exception.Message)"
}

Write-Output $finalUrl
