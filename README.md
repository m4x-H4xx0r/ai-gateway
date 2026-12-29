# AI Gateway

[![CI](https://github.com/uoft-tmi/ai-gateway/actions/workflows/ci.yml/badge.svg)](https://github.com/uoft-tmi/ai-gateway/actions/workflows/ci.yml)

AI Gateway keeps private data out of prompts sent to AI providers. It replaces
email addresses with placeholders before a prompt leaves, then restores them in
the reply.

```
You send            Write a reply to jane@example.com
Provider receives   Write a reply to [EMAIL_1]
You get back        Here is a draft to jane@example.com: ...
```

It is written in Go with no third-party dependencies.

> [!WARNING]
> This is an early version that detects only a few kinds of data. Do not send
> real sensitive data through it.

## Try the demo

With [Go](https://go.dev/dl/) 1.26 or later:

```sh
go run ./cmd/demo
```

The demo uses a built-in mock provider, so it needs no API key. To try your own
prompt:

```sh
go run ./cmd/demo "Email sam@example.com and alex@example.com about lunch"
```

## How it works

```
prompt ──▶ detect ──▶ decide ──▶ redact ──▶ provider
                                               │
you    ◀────────────── restore ◀───────────────┘
```

| Found in the prompt | What happens |
| --- | --- |
| Nothing | Forwarded unchanged |
| Email addresses | Replaced with placeholders, then restored in the reply |
| API keys, access tokens or private keys | Blocked |

- **Fails closed:** if detection, the policy or redaction fails, nothing is
  forwarded.
- **Streams replies:** text is passed on as it arrives, even when a placeholder
  is split across several pieces.
- **Keeps requests separate:** original values are held in memory for one
  request only. Prompts and detected values are never logged.

## Run the gateway

Start the gateway and mock provider with Docker:

```sh
docker compose up --build
```

Or with Go, in two terminals:

```sh
go run ./mockprovider
go run ./cmd/gateway
```

Then send a request:

```sh
curl -N http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "mock", "stream": true, "messages": [{"role": "user", "content": "Write a reply to jane@example.com"}]}'
```

### Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `LISTEN_ADDR` | `127.0.0.1:8080` | Address the gateway listens on |
| `PROVIDER_URL` | `http://localhost:9000` | Base URL of an OpenAI-compatible provider |

### API

`POST /v1/chat/completions` accepts `model`, `messages` and `stream`. Other
fields are rejected, so that nothing is forwarded without being checked. The
`X-Gateway-Action` response header is `allow`, `redact` or `block`.

| Status | Meaning |
| --- | --- |
| `200` | Forwarded, with any emails redacted |
| `400` | Invalid request or unsupported field |
| `403` | Blocked by the policy |
| `502` | The provider failed |
| `503` | A safety check failed, so nothing was forwarded |

`GET /health` reports whether the gateway is running.

## Limitations

- Detection uses patterns, so it misses names, addresses, phone numbers and
  unusual formats.
- If the model rewrites a placeholder, such as `[Email 1]`, it isn't restored.
- Placeholders are also restored inside links. A malicious document in a prompt
  could use that to leak an email, so don't use untrusted content yet.
- Providers that need an API key aren't supported yet.

## Project structure

```
cmd/gateway/        gateway server
cmd/demo/           terminal demo
mockprovider/       mock provider server
internal/gateway/   detection, policy, redaction and streaming
internal/mockllm/   canned replies
```

## Development

```sh
gofmt -w .
go vet ./...
go test -race ./...
```

See [AGENTS.md](AGENTS.md) for project standards.
