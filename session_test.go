package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"go.lsp.dev/jsonrpc2"
)

// settingsAgent implements the optional session and auth methods.
type settingsAgent struct {
	testAgent
	initial   []InitialSessionConfigOption
	elicited  chan CreateElicitationResponse
	cancelled chan struct{}
}

func (a *settingsAgent) NewSession(_ context.Context, req NewSessionRequest) (NewSessionResponse, error) {
	a.initial = req.ConfigOptions
	return NewSessionResponse{SessionID: "s1"}, nil
}

func (a *settingsAgent) SetSessionTitle(_ context.Context, req SetSessionTitleRequest) (SetSessionTitleResponse, error) {
	if req.SessionID != "s1" {
		return SetSessionTitleResponse{}, SessionNotFound(req.SessionID)
	}
	return SetSessionTitleResponse{Title: req.Title}, nil
}

// SessionOptions hangs until its request is cancelled.
func (a *settingsAgent) SessionOptions(ctx context.Context, _ SessionOptionsRequest) (SessionOptionsResponse, error) {
	<-ctx.Done()
	close(a.cancelled)
	return SessionOptionsResponse{}, ctx.Err()
}

func (a *settingsAgent) AuthStatus(ctx context.Context, _ AuthStatusRequest) (AuthStatusResponse, error) {
	err := a.conn.AuthStatusUpdate(ctx, AuthStatusUpdateNotification{State: AuthStateUnauthenticated})
	return AuthStatusResponse{State: AuthStateUnknown}, err
}

// Prompt asks through an elicitation and ignores the cancel, to see its answer.
func (a *settingsAgent) Prompt(ctx context.Context, req PromptRequest) (PromptResponse, error) {
	resp, err := a.conn.CreateElicitation(context.WithoutCancel(ctx), CreateElicitationRequest{SessionID: req.SessionID, Mode: "form"})
	a.elicited <- resp
	return PromptResponse{StopReason: StopReasonCancelled}, err
}

type settingsClient struct {
	testClient
	asked chan struct{}
	auth  chan AuthState
}

func (c *settingsClient) CreateElicitation(ctx context.Context, _ CreateElicitationRequest) (CreateElicitationResponse, error) {
	close(c.asked)
	<-ctx.Done()
	return CreateElicitationResponse{}, ctx.Err()
}

func (c *settingsClient) CompleteElicitation(context.Context, CompleteElicitationNotification) error {
	return nil
}

func (c *settingsClient) AuthStatusUpdate(_ context.Context, n AuthStatusUpdateNotification) error {
	c.auth <- n.State
	return nil
}

func settingsPair(t *testing.T) (*ClientConn, *settingsAgent, *settingsClient) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	toAgentR, toAgentW := io.Pipe()
	toClientR, toClientW := io.Pipe()
	agent := &settingsAgent{elicited: make(chan CreateElicitationResponse, 1), cancelled: make(chan struct{})}
	agent.conn = NewAgentConn(toAgentR, toClientW)
	agent.conn.Serve(ctx, agent)
	client := &settingsClient{asked: make(chan struct{}), auth: make(chan AuthState, 1)}
	cc := Connect(ctx, client, toClientR, toAgentW)
	t.Cleanup(func() { _ = cc.Close(); _ = agent.conn.Close() })
	return cc, agent, client
}

func wantCode(t *testing.T, what string, err error, code ErrorCode) *jsonrpc2.Error {
	t.Helper()
	var wire *jsonrpc2.Error
	if !errors.As(err, &wire) || wire.Code != jsonrpc2.Code(code) {
		t.Fatalf("%s: err = %v, want code %d", what, err, code)
	}
	return wire
}

func TestSessionSettings(t *testing.T) {
	cc, agent, client := settingsPair(t)
	ctx := t.Context()
	_, err := cc.NewSession(ctx, NewSessionRequest{Cwd: "/tmp"})
	_ = wantCode(t, "session/new before initialize", err, ErrInvalidRequest)
	if _, err := cc.Initialize(ctx, InitializeRequest{ProtocolVersion: V1}); err != nil {
		t.Fatal(err)
	}

	model := InitialSessionConfigOption{ConfigID: "model", Value: json.RawMessage(`"m2"`)}
	if _, err := cc.NewSession(ctx, NewSessionRequest{Cwd: "/tmp", ConfigOptions: []InitialSessionConfigOption{model}}); err != nil || len(agent.initial) != 1 {
		t.Fatalf("new session: %v, agent got %+v", err, agent.initial)
	}
	for name, options := range map[string][]InitialSessionConfigOption{
		"duplicate":         {model, model},
		"no id":             {{Value: json.RawMessage(`"m2"`)}},
		"boolean as string": {{ConfigID: "fast", Type: "boolean", Value: json.RawMessage(`"true"`)}},
		"untyped boolean":   {{ConfigID: "fast", Value: json.RawMessage(`true`)}},
		"no value":          {{ConfigID: "model"}},
	} {
		_, err := cc.NewSession(ctx, NewSessionRequest{Cwd: "/tmp", ConfigOptions: options})
		_ = wantCode(t, name, err, ErrInvalidParams)
	}

	if resp, err := cc.SetSessionTitle(ctx, SetSessionTitleRequest{SessionID: "s1", Title: "T"}); err != nil || resp.Title != "T" {
		t.Fatalf("set title = %+v, %v", resp, err)
	}
	_, err = cc.SetSessionTitle(ctx, SetSessionTitleRequest{SessionID: "gone", Title: "T"})
	if wire := wantCode(t, "unknown session", err, ErrResourceNotFound); string(wire.Data) != `{"sessionId":"gone"}` {
		t.Fatalf("unknown session data = %s", wire.Data)
	}

	if resp, err := cc.AuthStatus(ctx, AuthStatusRequest{}); err != nil || resp.State != AuthStateUnknown {
		t.Fatalf("auth status = %+v, %v", resp, err)
	}
	if got := <-client.auth; got != AuthStateUnauthenticated {
		t.Fatalf("auth update = %q", got)
	}
}

// A caller that gives up tells the peer, whose handler stops.
func TestCallerCancelReachesHandler(t *testing.T) {
	cc, agent, _ := settingsPair(t)
	if _, err := cc.Initialize(t.Context(), InitializeRequest{ProtocolVersion: V1}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := cc.SessionOptions(ctx, SessionOptionsRequest{Cwd: "/tmp"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	select {
	case <-agent.cancelled:
	case <-time.After(2 * time.Second): // before the pair's own deadline ends the handler
		t.Fatal("the agent's handler was not cancelled")
	}
}

// Raw messages: a caller that cancels through this package no longer waits for the answer.
func TestCancelledHandlerAnswersRequestCancelled(t *testing.T) {
	in, toAgent := io.Pipe()
	fromAgent, out := io.Pipe()
	agent := &settingsAgent{cancelled: make(chan struct{})}
	agent.conn = NewAgentConn(in, out)
	agent.conn.Serve(t.Context(), agent)
	t.Cleanup(func() { _ = toAgent.Close(); _ = agent.conn.Close() })
	answers := bufio.NewScanner(fromAgent)
	send := func(line string) {
		if _, err := io.WriteString(toAgent, line+"\n"); err != nil {
			t.Error(err)
		}
	}
	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}`)
	answers.Scan()
	send(`{"jsonrpc":"2.0","id":2,"method":"session/options","params":{"cwd":"/tmp"}}`)
	send(`{"jsonrpc":"2.0","method":"$/cancel_request","params":{"requestId":2}}`)
	answers.Scan()
	var answer struct{ Error Error }
	if err := json.Unmarshal(answers.Bytes(), &answer); err != nil || answer.Error.Code != ErrRequestCancelled {
		t.Fatalf("answer = %s (%v), want code %d", answers.Bytes(), err, ErrRequestCancelled)
	}
}

func TestCancelAnswersElicitation(t *testing.T) {
	cc, agent, client := settingsPair(t)
	ctx := t.Context()
	if _, err := cc.Initialize(ctx, InitializeRequest{ProtocolVersion: V1}); err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = cc.Prompt(ctx, PromptRequest{SessionID: "s1"}) }()
	<-client.asked
	if err := cc.Cancel(ctx, CancelNotification{SessionID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if resp := <-agent.elicited; resp.Action != "cancel" {
		t.Fatalf("elicitation answered %q, want cancel", resp.Action)
	}
}
