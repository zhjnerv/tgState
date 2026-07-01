# tgState

一款以 Telegram 作为存储后端的文件外链系统，可作为图床或网盘使用，支持 Web 上传和 Telegram 直接上传。

## Fork 说明

本仓库 fork 自上游项目 `csznet/tgState`。当前分支用于维护本 fork 的自定义版本；部署时应从本仓库源码构建，避免使用上游 Release、上游 Docker 镜像或上游一键脚本，否则会安装到上游版本。

## 功能概览

- 不限制文件大小和格式。
- 支持频道、群组或个人作为 Telegram 存储目标。
- 支持访问密码。
- 支持网盘模式和仅 Telegram 上传模式。
- 可搭配反向代理或 Cloudflare 使用，配置参考本仓库的 `CloudFlare.md`。

## 参数说明

必填参数：

- `target`
- `token`

可选参数：

- `pass`
- `mode`
- `url`
- `port`

### target

目标可为频道、群组或个人。

频道或群组需要将 Bot 加入并按需授予权限。公开频道或公开群组可填写自定义链接，例如 `@xxxx`。个人目标填写 Telegram ID，可通过 `@getmyid_bot` 获取。

### token

Telegram Bot Token。

### pass

访问密码。不需要密码时填写 `none`。

### mode

- `p`：网盘模式，不限制上传后缀。
- `m`：在 `p` 模式基础上关闭网页上传，仅通过 Telegram 私聊上传。如果 `target` 是个人，则只支持指定用户私聊上传。

### url

对外访问域名，用于 Bot 返回完整文件链接和 API 返回完整 URL。

### port

Web 服务监听端口，默认 `8088`。

## 本地运行

```bash
go run . -token xxxx -target @xxxx -pass none -mode p -port 8088
```

## 构建

```bash
go test ./...
go build -o tgState .
```

## VPS 部署

推荐在 VPS 上直接从本 fork 构建：

```bash
git clone https://github.com/zhjnerv/tgState.git /opt/tgstate
cd /opt/tgstate
go mod download
go build -o tgState .
./tgState -token xxxx -target @xxxx -pass none -mode p -port 8088
```

后台运行示例：

```bash
nohup ./tgState -token xxxx -target @xxxx -pass none -mode p -port 8088 &
```

如需 systemd 托管，建议将 `token`、`target`、`pass`、`mode`、`url` 写入 root-only 权限的环境文件，并在服务中引用。

## Docker

当前 `Dockerfile` 需要先构建本地二进制，再构建镜像：

```bash
go build -o tgState .
docker build -t zhjnerv/tgstate:local .
docker run -d --name tgstate --restart always -p 8088:8088 \
  -e token=xxxx \
  -e target=@xxxx \
  -e pass=none \
  -e mode=p \
  zhjnerv/tgstate:local
```

## 管理

对 Bot 聊天中的文件引用并回复 `get`，可以获取 FileID。拼接部署地址和返回 path 后即可访问资源。

如果配置了 `url` 参数，Bot 会直接返回完整地址。

## API

上传接口：

```text
POST /api
```

表单字段名为 `image`，内容为二进制文件。

设置访问密码时，将密码加入 URL 参数：

```text
/api?pass=123
```

返回示例：

```json
{"code":1,"message":"/d/xxx","url":"https://example.com/d/xxx"}
```

PicGo `picgo-plugin-web-uploader` 配置：

- POST 参数名：`image`
- JSON 路径：`url`

### 客户端分片上传

大文件 API 使用客户端分片，不支持把 2GB 文件单次 POST 到 `/api` 后由服务端拆分。网页上传和脚本上传均按 `16MiB` 切片，每片上传到 Telegram，最后提交分片 FileID 列表生成 `tgstate-blob` 索引文件。

上传单个分片：

```text
POST /api/upload/chunk
```

请求格式为 `multipart/form-data`，文件字段名为 `image`。设置访问密码时继续使用 URL 参数：

```text
/api/upload/chunk?pass=123
```

返回示例：

```json
{"code":1,"message":"/d/fileID1","url":"https://example.com/d/fileID1"}
```

提交完整文件索引：

```text
POST /api/upload/complete
Content-Type: application/json
```

请求体：

```json
{
  "filename": "big.zip",
  "size": 2147483648,
  "chunks": ["fileID1", "/d/fileID2"]
}
```

`chunks` 可以传 Telegram FileID，也可以传 `/d/<FileID>`，服务端会统一清理为 FileID。成功后返回最终索引文件地址：

```json
{"code":1,"message":"/d/manifestFileID","url":"https://example.com/d/manifestFileID"}
```

密码错误时 API 返回 JSON，不再跳转到密码页面：

```json
{"code":0,"message":"Invalid password"}
```

### 本机 ShareX 大文件分片上传

本机最终配置用于把大文件上传到当前 tgState 实例：

- tgState 地址：`https://fujm.qqdk2019.net`
- 访问密码：无，不传 `pass`
- ShareX 路径：`D:\本地程序\ShareX-portable\ShareX.exe`
- 大文件热键：`Ctrl+Alt+G`
- 小文件热键：继续使用 ShareX 原有的 `Ctrl+Alt+F8`

ShareX 20.2.0 的热键 `Job` 不支持直接配置为 `RunAction`。如果强行写入 `RunAction`，ShareX 会在启动时把它降级为 `None`，只拦截热键但不执行脚本。因此当前做法是：ShareX 不注册 `Ctrl+Alt+G`，由仓库脚本 `scripts\tgstate-hotkey.ps1` 注册这个全局热键，并调用 `scripts\tgstate-sharex-upload.ps1`。

最终使用方法：

1. 在资源管理器中选中要上传的大文件。
2. 按 `Ctrl+C`，把文件路径放入剪贴板。
3. 按 `Ctrl+Alt+G`。
4. 系统会弹出 `tgState 开始上传` 通知，后台脚本会按 `16MiB` 分片上传到 `https://fujm.qqdk2019.net`。
5. 上传完成后，系统会弹出 `tgState 上传完成` 通知，最终的 `/d/<FileID>` 链接会自动写入剪贴板。

#### 右键菜单上传（可选，与热键共存）

除热键外，也可安装右键菜单，直接右键文件上传，省去 `Ctrl+C` 复制路径的步骤：

1. 用 PowerShell 7（`pwsh.exe`）运行安装脚本（注册到 `HKCU\Software\Classes\*\shell`，无需管理员）：

   ```powershell
   pwsh .\scripts\tgstate-contextmenu.ps1
   ```

2. 在资源管理器中右键任意文件 → `tgState 上传`。
3. 开始/完成/失败通知与热键方式完全一致，最终链接同样写入剪贴板。

卸载右键菜单：

```powershell
pwsh .\scripts\tgstate-contextmenu.ps1 -Remove
```

右键菜单与 `Ctrl+Alt+G` 热键共存，互不冲突。右键命中时默认用 pwsh 7 调用包装脚本。

相关脚本：

- `scripts\tgstate-upload.ps1`：实际分片上传脚本，调用 `/api/upload/chunk` 和 `/api/upload/complete`。
- `scripts\tgstate-sharex-upload.ps1`：ShareX/热键包装脚本，从参数或剪贴板读取文件路径，后台启动上传，并在开始、完成或失败时发送系统通知。
- `scripts\tgstate-hotkey.ps1`：全局热键守护脚本，注册 `Ctrl+Alt+G` 并调用包装脚本。
- `scripts\tgstate-contextmenu.ps1`：右键菜单安装/卸载脚本，把选中文件路径通过 `%1` 传给包装脚本；注册到 `HKCU\Software\Classes\*\shell`（无需管理员），默认探测 pwsh 7 作为命中的解释器。

日志位置：

- 热键日志：`.local\sharex-upload\tgstate-hotkey.log`
- 上传输出：`.local\sharex-upload\tgstate-upload-*.out.log`
- 上传错误：`.local\sharex-upload\tgstate-upload-*.err.log`

本机开机自启已创建快捷方式：

```text
C:\Users\ZhouH\AppData\Roaming\Microsoft\Windows\Start Menu\Programs\Startup\tgState Ctrl+Alt+G Upload.lnk
```

如果热键失效，可手动重启热键守护脚本：

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File ".\scripts\tgstate-hotkey.ps1"
```

检查当前是否有热键守护进程：

```powershell
Get-CimInstance Win32_Process |
  Where-Object { $_.CommandLine -like '*tgstate-hotkey.ps1*' } |
  Select-Object ProcessId, Name, CommandLine
```

不通过热键时，也可以直接上传指定文件：

```powershell
.\scripts\tgstate-upload.ps1 -FilePath "C:\path\file.zip" -BaseUrl "https://fujm.qqdk2019.net"
```
