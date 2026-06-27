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
