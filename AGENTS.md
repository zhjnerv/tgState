# Repository Guidelines

## Project Structure & Module Organization

This repository is a small Go service for Telegram-backed file/image hosting.
`main.go` wires configuration, Telegram bot handling, and HTTP routes.

- `conf/`: runtime configuration shared across packages.
- `control/`: HTTP handlers and middleware.
- `utils/`: Telegram bot and helper logic.
- `assets/`: embedded assets and HTML templates in `assets/templates/`.
- `api/`: Vercel-specific serverless entry point.
- `Dockerfile`, `vercel.json`, and `get.sh`: deployment support.

There is no `tests/` directory; place Go tests beside packages as `*_test.go`.

## Build, Test, and Development Commands

- `go test ./...`: run all package tests and verify compilation.
- `go run . -token <bot-token> -target <channel-or-id>`: start locally on port `8088`.
- `go run . -port 9090 -token <bot-token> -target <channel-or-id>`: use a custom port.
- `go build -o tgState .`: build the binary expected by the Docker image.
- `docker build -t tgstate .`: build the container after creating the `tgState` binary.

Configuration can be passed by flags or environment variables: `token`,
`target`, `pass`, `mode`, and `url`.

## Coding Style & Naming Conventions

Run `gofmt` on edited Go files. Keep package names short and lowercase.
Exported identifiers use PascalCase; unexported helpers use camelCase. Prefer
the standard library unless an existing dependency covers the need. Keep
comments focused on non-obvious middleware, Telegram API, and configuration
behavior.

## Testing Guidelines

Add focused tests for business logic, middleware, and edge cases around
configuration or Telegram updates. Name tests as `TestXxx` and store them next
to the package under test, for example `control/control_test.go`.

## Commit & Pull Request Guidelines

Recent history uses short messages such as `Update README.md`, `Fix channel ID
comparison in BotDo function`, and Chinese summaries. Use an
imperative, specific subject line and avoid bundling unrelated changes.

This checkout is a fork. Keep `origin` pointed at `zhjnerv/tgState`; add the
source repository as `upstream` when syncing with the original project:

- `git remote add upstream https://github.com/csznet/tgState.git`
- `git fetch upstream`
- `git merge upstream/main` or `git rebase upstream/main`

Pull requests from this fork should include a short description, the reason for
the change, test results such as `go test ./...`, and deployment notes when
touching `Dockerfile`, `vercel.json`, `get.sh`, or runtime configuration.

## Security & Configuration Tips

Do not commit bot tokens, channel identifiers, passwords, or generated binaries.
Pass secrets through environment variables or runtime flags, and document any
new required configuration in `README.md`.

## Local Deployment Notes

Before deploying this project to VPS targets, read the ignored local record:
`.local/tgstate-deployments.md`. This project is deployed on two VPS hosts, and
normal updates should be rolled out to both hosts together. One host runs two
systemd instances from the same `/root/tgState` binary, so binary updates there
must account for both instances.
