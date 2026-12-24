package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/i18n"
	"ediary/internal/storage"
)

const maxMCPMessageBytes = 16 << 20 // 16 MiB

// Options configures a local stdio MCP Server bound to a diary Store.
type Options struct {
	Store        storage.Store
	Config       config.Config
	Version      string
	WriteEnabled bool
	ViewYear     string // optional override for read-only inspection
	Lang         string // optional override ("en" or "ru")
	NowFn        func() time.Time
	Stderr       io.Writer
}

type toolHandler func(ctx context.Context, args jsontext.Value) (CallToolResult, *RPCError)

type registeredTool struct {
	def     Tool
	handler toolHandler
}

// Server implements a local JSON-RPC 2.0 MCP server over stdio.
// It is read-only by default and strictly restricts stdout to valid JSON-RPC frames.
type Server struct {
	store        storage.Store
	cfg          config.Config
	version      string
	writeEnabled bool
	viewYear     string
	langOverride string
	nowFn        func() time.Time
	tzLoc        *time.Location
	stderr       io.Writer

	diaryMu     sync.Mutex
	cachedDiary *domain.Diary
	cachedRev   int64

	writeMu sync.Mutex

	tools     []registeredTool
	toolIndex map[string]registeredTool
}

// New constructs a validated MCP Server.
func New(opts Options) (*Server, error) {
	if opts.Store == nil {
		return nil, fmt.Errorf("storage.Store is required for MCP server")
	}
	baseNow := opts.NowFn
	if baseNow == nil {
		baseNow = time.Now
	}
	var tzLoc *time.Location
	if strings.TrimSpace(opts.Config.Timezone) != "" {
		tzLoc = opts.Config.Location()
	}
	nowFn := func() time.Time {
		t := baseNow()
		if tzLoc != nil {
			return t.In(tzLoc)
		}
		return t
	}
	version := strings.TrimSpace(opts.Version)
	if version == "" {
		version = "dev"
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = io.Discard
	}
	lang := ""
	if strings.TrimSpace(opts.Lang) != "" {
		lang = i18n.NormalizeLang(opts.Lang)
	}

	s := &Server{
		store:        opts.Store,
		cfg:          opts.Config,
		version:      version,
		writeEnabled: opts.WriteEnabled,
		viewYear:     strings.TrimSpace(opts.ViewYear),
		langOverride: lang,
		nowFn:        nowFn,
		tzLoc:        tzLoc,
		stderr:       stderr,
		toolIndex:    make(map[string]registeredTool),
	}
	s.registerReadTools()
	if s.writeEnabled {
		s.registerWriteTools()
	}
	return s, nil
}

func (s *Server) registerTool(def Tool, h toolHandler) {
	rt := registeredTool{def: def, handler: h}
	s.tools = append(s.tools, rt)
	s.toolIndex[def.Name] = rt
}

func (s *Server) now() time.Time {
	t := s.nowFn()
	if s.tzLoc != nil {
		return t.In(s.tzLoc)
	}
	return t
}

func (s *Server) catalog(d *domain.Diary) i18n.Catalog {
	if s.langOverride != "" {
		return i18n.Get(s.langOverride)
	}
	if d != nil {
		return i18n.Get(d.Settings.Language)
	}
	return i18n.Get(i18n.LangEN)
}

func (s *Server) applyViewYear(d *domain.Diary) error {
	d.SetViewYear(d.OperationalYear())
	if s.viewYear != "" {
		if !d.SetViewYear(s.viewYear) {
			return fmt.Errorf("academic year %q not found in diary", s.viewYear)
		}
	}
	return nil
}

func (s *Server) checkWritableYear(d *domain.Diary) error {
	if s.viewYear == "" {
		return nil
	}
	norm := strings.ReplaceAll(s.viewYear, "-", "/")
	if norm != d.OperationalYear() {
		return fmt.Errorf("cannot modify archived academic year %q (operational year is %q)", norm, d.OperationalYear())
	}
	return nil
}

// loadDiary returns an isolated clone reflecting the latest database revision.
func (s *Server) loadDiary() (*domain.Diary, error) {
	s.diaryMu.Lock()
	defer s.diaryMu.Unlock()

	if s.cachedDiary == nil {
		d, rev, err := s.store.Reload()
		if err != nil {
			return nil, err
		}
		if err := s.applyViewYear(d); err != nil {
			return nil, err
		}
		s.cachedDiary = d
		s.cachedRev = rev
	} else {
		rev, err := s.store.DiaryRevision()
		if err != nil {
			return nil, err
		}
		if rev != s.cachedRev {
			d, newRev, err := s.store.Reload()
			if err != nil {
				return nil, err
			}
			if err := s.applyViewYear(d); err != nil {
				return nil, err
			}
			s.cachedDiary = d
			s.cachedRev = newRev
		}
	}

	cp := s.cachedDiary.Clone()
	if err := s.applyViewYear(cp); err != nil {
		return nil, err
	}
	return cp, nil
}

// mutateDiary runs an atomic SQLite BEGIN IMMEDIATE mutation tagged with OriginMCP.
func (s *Server) mutateDiary(label string, fn func(*domain.Diary) error) (*domain.Diary, error) {
	if !s.writeEnabled {
		return nil, fmt.Errorf("MCP server is running in read-only mode (pass -mcp-write to enable mutations)")
	}
	s.diaryMu.Lock()
	defer s.diaryMu.Unlock()

	updated, err := s.store.UpdateWithMeta(domain.OriginMCP, label, func(d *domain.Diary) error {
		d.SetViewYear(d.OperationalYear())
		if wErr := s.checkWritableYear(d); wErr != nil {
			return wErr
		}
		return fn(d)
	})
	if err != nil {
		s.cachedDiary = nil
		s.cachedRev = 0
		return nil, err
	}
	_ = s.applyViewYear(updated)
	s.cachedDiary = updated
	if rev, revErr := s.store.DiaryRevision(); revErr == nil {
		s.cachedRev = rev
	} else {
		s.cachedDiary = nil
		s.cachedRev = 0
	}
	cp := updated.Clone()
	_ = s.applyViewYear(cp)
	return cp, nil
}

// Run serves newline-delimited JSON-RPC 2.0 requests from in and writes strictly JSON-RPC responses to out.
func (s *Server) Run(ctx context.Context, in io.Reader, out io.Writer) error {
	if in == nil || out == nil {
		return fmt.Errorf("stdin and stdout streams are required")
	}

	type readItem struct {
		line []byte
		err  error
	}
	lineCh := make(chan readItem, 8)
	go func() {
		defer close(lineCh)
		scanner := bufio.NewScanner(in)
		scanner.Buffer(make([]byte, 64*1024), maxMCPMessageBytes)
		for scanner.Scan() {
			line := append([]byte(nil), scanner.Bytes()...)
			select {
			case lineCh <- readItem{line: line}:
			case <-ctx.Done():
				return
			}
		}
		if err := scanner.Err(); err != nil {
			select {
			case lineCh <- readItem{err: err}:
			case <-ctx.Done():
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case item, ok := <-lineCh:
			if !ok {
				return nil
			}
			if item.err != nil {
				if errors.Is(item.err, io.EOF) {
					return nil
				}
				return item.err
			}
			trimmed := bytes.TrimSpace(item.line)
			if len(trimmed) == 0 {
				continue
			}
			if resp := s.HandleLine(ctx, trimmed); resp != nil {
				if err := s.writeResponse(out, resp); err != nil {
					return err
				}
			}
		}
	}
}

func (s *Server) writeResponse(out io.Writer, resp *Response) error {
	raw, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	raw = append(raw, '\n')
	_, err = out.Write(raw)
	return err
}

// HandleLine parses and dispatches a single JSON-RPC 2.0 frame.
// Returns nil for notifications that must not produce a response.
func (s *Server) HandleLine(ctx context.Context, line []byte) *Response {
	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		return &Response{
			JSONRPC: JSONRPCVersion,
			ID:      jsontext.Value("null"),
			Error:   &RPCError{Code: CodeParseError, Message: fmt.Sprintf("parse error: %v", err)},
		}
	}
	if req.JSONRPC != JSONRPCVersion || strings.TrimSpace(req.Method) == "" {
		id := req.ID
		if len(id) == 0 {
			id = jsontext.Value("null")
		}
		return &Response{
			JSONRPC: JSONRPCVersion,
			ID:      id,
			Error:   &RPCError{Code: CodeInvalidRequest, Message: "invalid JSON-RPC 2.0 request"},
		}
	}

	if req.IsNotification() {
		// Handle known notifications silently; never emit a response frame.
		if req.Method != "notifications/initialized" && req.Method != "notifications/cancelled" {
			fmt.Fprintf(s.stderr, "ediary-mcp: ignored notification %q\n", req.Method)
		}
		return nil
	}

	result, rpcErr := s.dispatch(ctx, req.Method, req.Params)
	resp := &Response{
		JSONRPC: JSONRPCVersion,
		ID:      req.ID,
	}
	if rpcErr != nil {
		resp.Error = rpcErr
	} else {
		resp.Result = result
	}
	return resp
}

func (s *Server) dispatch(ctx context.Context, method string, params jsontext.Value) (any, *RPCError) {
	switch method {
	case "initialize":
		mode := "read-only"
		if s.writeEnabled {
			mode = "read-write"
		}
		var initParams InitializeParams
		if len(params) > 0 {
			_ = json.Unmarshal(params, &initParams)
		}
		return InitializeResult{
			ProtocolVersion: NegotiateProtocolVersion(initParams.ProtocolVersion),
			Capabilities: Capabilities{
				Tools:     map[string]any{},
				Resources: map[string]any{},
				Prompts:   map[string]any{},
			},
			ServerInfo: Implementation{
				Name:    "ediary",
				Version: s.version,
			},
			Instructions: fmt.Sprintf("Local ediary academic diary MCP server (%s mode). Mutations record [MCP] in undo_log.", mode),
		}, nil

	case "ping":
		return map[string]any{}, nil

	case "tools/list":
		defs := make([]Tool, len(s.tools))
		for i, rt := range s.tools {
			defs[i] = rt.def
		}
		return ListToolsResult{Tools: defs}, nil

	case "tools/call":
		var p CallToolParams
		if err := decodeStrictParams(params, &p); err != nil || strings.TrimSpace(p.Name) == "" {
			return nil, &RPCError{Code: CodeInvalidParams, Message: "invalid tools/call params: tool name required"}
		}
		rt, ok := s.toolIndex[p.Name]
		if !ok {
			if !s.writeEnabled && isWriteToolName(p.Name) {
				return nil, &RPCError{Code: CodeMethodNotFound, Message: fmt.Sprintf("tool %q requires -mcp-write flag", p.Name)}
			}
			return nil, &RPCError{Code: CodeMethodNotFound, Message: fmt.Sprintf("unknown tool %q", p.Name)}
		}
		res, rpcErr := rt.handler(ctx, p.Arguments)
		if rpcErr != nil {
			return nil, rpcErr
		}
		return res, nil

	case "resources/list":
		return ListResourcesResult{Resources: s.listResources()}, nil

	case "resources/read":
		var p ReadResourceParams
		if err := decodeStrictParams(params, &p); err != nil || strings.TrimSpace(p.URI) == "" {
			return nil, &RPCError{Code: CodeInvalidParams, Message: "invalid resources/read params: uri required"}
		}
		return s.readResource(p.URI)

	case "prompts/list":
		return ListPromptsResult{Prompts: s.listPrompts()}, nil

	case "prompts/get":
		var p GetPromptParams
		if err := decodeStrictParams(params, &p); err != nil || strings.TrimSpace(p.Name) == "" {
			return nil, &RPCError{Code: CodeInvalidParams, Message: "invalid prompts/get params: name required"}
		}
		return s.getPrompt(p.Name, p.Arguments)

	default:
		return nil, &RPCError{Code: CodeMethodNotFound, Message: fmt.Sprintf("method %q not found", method)}
	}
}

func decodeStrictParams(raw jsontext.Value, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	return json.Unmarshal(trimmed, dst)
}
