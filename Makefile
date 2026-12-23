# The ACP spec repo and the release tags the vendored schemas come from.
SPEC ?= https://raw.githubusercontent.com/agentclientprotocol/agent-client-protocol
SCHEMA_V1_REF ?= schema-v1.39.1
SCHEMA_V2_REF ?= schema-v2.0.0-beta.9

.PHONY: schema test lint

# schema refreshes schema/v1 and schema/v2 from the public spec. types.go follows
# v1 by hand: review the diff and update the types to match.
schema:
	@for p in v1:$(SCHEMA_V1_REF) v2:$(SCHEMA_V2_REF); do v=$${p%%:*}; mkdir -p schema/$$v; \
		for f in schema.json meta.json; do \
		curl -fsSL $(SPEC)/$${p#*:}/schema/$$v/$$f -o schema/$$v/$$f || exit 1; done; done
	@git diff --stat -- schema

test:
	go test -race ./...

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run ./...
