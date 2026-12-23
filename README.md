# acp

Go types and connections for the [Agent Client Protocol](https://agentclientprotocol.com) (ACP) v1: the JSON-RPC protocol between editors or other clients and coding agents.

The package holds the protocol only and does not depend on any particular agent or client. JSON-RPC 2.0 comes from [`go.lsp.dev/jsonrpc2`](https://github.com/go-language-server/jsonrpc2), with ACP's newline-delimited framing.

```
go get github.com/invokr-agent/acp
```

## Coverage

The stable v1 schema ([`schema-v1.39.1`](https://github.com/agentclientprotocol/agent-client-protocol)):

- **Agent methods:** `initialize`, `authenticate`, `logout`, `auth/status`, `session/new|load|resume|close|list|delete|prompt|cancel|set_mode|set_config_option|set_title|options`.
- **Client methods:** `session/update`, `session/request_permission`, `fs/read_text_file|write_text_file`, `terminal/create|output|wait_for_exit|kill|release`, `elicitation/create|complete`, `auth/status_update`.
- **Protocol:** `$/cancel_request`.
- **Extensions:** `_`-prefixed methods via the `Extension` interface.

The package applies these rules itself:

- An agent answers every request before `initialize` with `-32600`.
- Cancelling the context of a call sends `$/cancel_request`. A handler that returns its cancelled context's error answers `-32800`, or the `cancelled` result where the method has one.
- `configOptions` entries that repeat an ID or carry a value of the wrong type answer `-32602`, as does such a value in `session/set_config_option`.

The rest is yours: send only what the other side advertised, and answer an unknown session with `acp.SessionNotFound(id)`.

Unions such as `SessionUpdate` and `ContentBlock` have one pointer field per variant. A variant this version does not know is kept verbatim in `Unknown`. In `SubagentUpdate` and `SessionMessage`, an omitted field and `null` mean different things: those fields are a `Patch`, made with `acp.Set(v)` or `acp.Clear[T]()`.

The unstable methods (`providers/*`, `mcp/message`, `proxy/*`, `quota/*`, `session/fork|archive|unarchive|status`) are not included. ACP v2 will be added as a sibling package once it is stable.

## Schema

`schema/v1` and `schema/v2` are copies of the official schemas. `make schema` refreshes them from the release tags pinned in the Makefile (`SCHEMA_V1_REF`, `SCHEMA_V2_REF`).

`types.go` is maintained by hand. `TestTypesFollowSchema` fails when it drifts from `schema/v1`, naming what is out of line:
- a missing type;
- object fields that differ;
- union tags or enum values that differ;
- a method from `meta.json` that is not wired into a connection.

After `make schema`, run `make test` and bring `types.go` in line.

## Agent

Implement `acp.Agent`. Optional methods (`SessionLoader`, `SessionModeSetter`, and so on) are separate interfaces; implement the ones you support and advertise them in `InitializeResponse`.

```go
agent := &myAgent{conn: acp.NewAgentConn(os.Stdin, os.Stdout)}
agent.conn.Serve(ctx, agent) // the agent holds its conn before any message arrives
<-agent.conn.Done()
```

Inside `Prompt`, stream progress with `conn.SessionUpdate`, and ask the user with `conn.RequestPermission`. When the client sends `session/cancel`, the prompt's context is cancelled. Return the context's error and the client receives the `cancelled` stop reason, as the spec requires.

See [`examples/agent`](examples/agent/main.go) and [`examples/client`](examples/client/main.go).

## Client

Implement `acp.Client` (updates and permission requests), plus `FileSystem`, `Terminals` or `Elicitor` if you offer them.

```go
conn, err := acp.Spawn(ctx, client, exec.Command("some-agent", "acp"))
init, err := conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.V1})
sess, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: dir})
resp, err := conn.Prompt(ctx, acp.PromptRequest{SessionID: sess.SessionID, Prompt: blocks})
```

`conn.Cancel` notifies the agent and resolves your pending permission prompts and elicitations for that session as cancelled.

## License

Apache-2.0.
