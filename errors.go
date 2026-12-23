package acp

import (
	"encoding/json"

	"go.lsp.dev/jsonrpc2"
)

// NewError returns a JSON-RPC error carrying an ACP error code, e.g.
// NewError(ErrAuthRequired, "log in first").
func NewError(code ErrorCode, message string) error {
	return jsonrpc2.NewError(jsonrpc2.Code(code), message)
}

// SessionNotFound is the error for a request naming a session that does not
// exist, or is not active on the connection where the method needs that.
func SessionNotFound(id SessionID) error {
	data, err := json.Marshal(map[string]SessionID{"sessionId": id})
	if err != nil {
		return err
	}
	return &jsonrpc2.Error{Code: jsonrpc2.Code(ErrResourceNotFound), Message: "session not found", Data: data}
}
