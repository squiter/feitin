// Package mcp holds the Model Context Protocol surface shared by the remote HTTP
// endpoint and the feitin-cli stdio server: tool definitions and JSON-RPC handling.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ProtocolVersion is the stateless revision: every request carries its version in _meta.
const ProtocolVersion = "2026-07-28"

const latestLegacyVersion = "2025-06-18"

// listTTLMs lets clients reuse the tool list for two hours. Tools only change in a
// release, so this also bounds how long a client can miss a new one.
const listTTLMs = 2 * 60 * 60 * 1000

const (
	CodeParseError         = -32700
	CodeMethodNotFound     = -32601
	CodeInvalidParams      = -32602
	CodeHeaderMismatch     = -32020
	CodeUnsupportedVersion = -32022
)

// ErrUnknownTool is returned by an Executor for a tool name it does not implement.
var ErrUnknownTool = errors.New("unknown tool")

type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// ErrorResponse builds a JSON-RPC error reply; id is nil when it could not be read.
func ErrorResponse(id json.RawMessage, rpcErr *Error) Response {
	return Response{JSONRPC: "2.0", ID: id, Error: rpcErr}
}

type requestMeta struct {
	ProtocolVersion    string          `json:"io.modelcontextprotocol/protocolVersion"`
	ClientCapabilities json.RawMessage `json:"io.modelcontextprotocol/clientCapabilities"`
}

func (r Request) meta() requestMeta {
	var params struct {
		Meta requestMeta `json:"_meta"`
	}
	// Absent or malformed fields stay empty and are rejected by validateMeta.
	_ = json.Unmarshal(r.Params, &params)
	return params.Meta
}

// ProtocolVersion returns the version declared in the request _meta, or "".
func (r Request) ProtocolVersion() string { return r.meta().ProtocolVersion }

// IsNotification reports whether the message expects no response.
func (r Request) IsNotification() bool { return len(r.ID) == 0 || string(r.ID) == "null" }

// IsStateless reports whether the request uses per-request metadata instead of
// the initialize handshake of earlier revisions.
func (r Request) IsStateless() bool {
	if version := r.ProtocolVersion(); version != "" {
		return !isLegacyVersion(version)
	}
	return r.Method == "server/discover"
}

func isLegacyVersion(version string) bool {
	switch version {
	case latestLegacyVersion, "2025-03-26", "2024-11-05":
		return true
	default:
		return false
	}
}

func supportedVersions() []string {
	return []string{ProtocolVersion, latestLegacyVersion, "2025-03-26", "2024-11-05"}
}

// Executor runs one tool and returns its JSON-serializable payload.
type Executor func(ctx context.Context, name string, args json.RawMessage) (any, error)

// Server answers MCP requests independently of the transport that carried them.
type Server struct {
	Version string
	Execute Executor
}

// Handle answers one request. Notifications must be filtered out by the transport.
func (s Server) Handle(ctx context.Context, req Request) Response {
	var (
		result map[string]any
		rpcErr *Error
	)
	if req.IsStateless() {
		result, rpcErr = s.handleStateless(ctx, req)
	} else {
		result, rpcErr = s.handleLegacy(ctx, req)
	}
	if rpcErr != nil {
		return ErrorResponse(req.ID, rpcErr)
	}
	return Response{JSONRPC: "2.0", ID: req.ID, Result: result}
}

func (s Server) handleStateless(ctx context.Context, req Request) (map[string]any, *Error) {
	if rpcErr := validateMeta(req.meta()); rpcErr != nil {
		return nil, rpcErr
	}

	var result map[string]any
	if req.Method == "server/discover" {
		result = map[string]any{
			"supportedVersions": supportedVersions(),
			"capabilities":      capabilities(),
		}
	} else {
		var rpcErr *Error
		if result, rpcErr = s.handleTools(ctx, req); rpcErr != nil {
			return nil, rpcErr
		}
	}

	result["resultType"] = "complete"
	result["_meta"] = map[string]any{"io.modelcontextprotocol/serverInfo": s.info()}
	if req.Method != "tools/call" {
		result["ttlMs"] = listTTLMs
		// The tool list is the same for every user.
		result["cacheScope"] = "public"
	}
	return result, nil
}

func validateMeta(meta requestMeta) *Error {
	if meta.ProtocolVersion == "" {
		return &Error{Code: CodeInvalidParams, Message: "missing _meta field io.modelcontextprotocol/protocolVersion"}
	}
	if meta.ProtocolVersion != ProtocolVersion {
		return &Error{
			Code:    CodeUnsupportedVersion,
			Message: "Unsupported protocol version",
			Data:    map[string]any{"supported": supportedVersions(), "requested": meta.ProtocolVersion},
		}
	}
	if len(meta.ClientCapabilities) == 0 || meta.ClientCapabilities[0] != '{' {
		return &Error{Code: CodeInvalidParams, Message: "missing _meta field io.modelcontextprotocol/clientCapabilities"}
	}
	return nil
}

func (s Server) handleLegacy(ctx context.Context, req Request) (map[string]any, *Error) {
	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		negotiated := strings.TrimSpace(params.ProtocolVersion)
		if !isLegacyVersion(negotiated) {
			negotiated = latestLegacyVersion
		}
		return map[string]any{
			"protocolVersion": negotiated,
			"capabilities":    capabilities(),
			"serverInfo":      s.info(),
		}, nil
	case "ping":
		return map[string]any{}, nil
	default:
		return s.handleTools(ctx, req)
	}
}

func (s Server) handleTools(ctx context.Context, req Request) (map[string]any, *Error) {
	switch req.Method {
	case "tools/list":
		return map[string]any{"tools": Tools()}, nil
	case "tools/call":
		var call struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &call); err != nil {
			return nil, &Error{Code: CodeInvalidParams, Message: "invalid tools/call params"}
		}
		if len(call.Arguments) == 0 {
			call.Arguments = json.RawMessage("{}")
		}
		payload, err := s.Execute(ctx, call.Name, call.Arguments)
		if errors.Is(err, ErrUnknownTool) {
			return nil, &Error{Code: CodeInvalidParams, Message: fmt.Sprintf("unknown tool: %s", call.Name)}
		}
		if err != nil {
			result := textResult(err.Error())
			result["isError"] = true
			return result, nil
		}
		encoded, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			result := textResult(fmt.Sprintf("encode result: %v", err))
			result["isError"] = true
			return result, nil
		}
		return textResult(string(encoded)), nil
	default:
		return nil, &Error{Code: CodeMethodNotFound, Message: fmt.Sprintf("method not found: %s", req.Method)}
	}
}

func textResult(text string) map[string]any {
	return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
}

func capabilities() map[string]any {
	return map[string]any{"tools": map[string]any{}}
}

func (s Server) info() map[string]any {
	version := strings.TrimSpace(s.Version)
	if version == "" {
		version = "dev"
	}
	return map[string]any{"name": "feitin", "version": version}
}
