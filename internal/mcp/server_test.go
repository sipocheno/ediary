package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ediary/internal/config"
	"ediary/internal/domain"
	"ediary/internal/service"
	"ediary/internal/storage"
)

func seedMCPTestDB(t *testing.T, now time.Time) (*storage.SQLiteStore, string) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "mcp_test.db")
	st, err := storage.OpenSQLite(dbPath, "en")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	if _, err := st.UpdateWithMeta(domain.OriginTUI, "seed", func(d *domain.Diary) error {
		d.Owner = "Alex"
		d.Settings.Language = "en"
		d.Settings.FocusDailyGoalMin = 0  // explicitly disabled
		d.Settings.FocusWeeklyGoalMin = 0 // explicitly disabled
		d.AddGrade(domain.GradeInput{Subject: "Math", Value100: 500, Weight: 2, Period: 1, Category: domain.GradeCatTest, Date: now}, now)
		d.AddGrade(domain.GradeInput{Subject: "Physics", Value100: 400, Weight: 1, Period: 2, Category: domain.GradeCatHW, Date: now}, now)
		d.FreezePeriod(1, now)
		d.AddHomework(domain.HomeworkInput{
			Subject:    "Math",
			Task:       "Solve problem set",
			DueDate:    now.AddDate(0, 0, -1).Format("2006-01-02"), // overdue
			Priority:   true,
			Recurrence: domain.RecurrenceWeekly,
		}, now)
		d.AddLesson(domain.LessonInput{Day: int(now.Weekday()) - 1, StartTime: "09:00", Subject: "Math", Room: "201"}, now)
		trID := d.AddExamPrepTrack(domain.ExamPrepTrackInput{Subject: "Math", Title: "SAT Math", ExamType: "SAT", TargetScore: 760, MaxScore: 800, ExamDate: now.AddDate(0, 0, 14).Format("2006-01-02")}, now)
		_, _ = d.AddExamTopic(trID, "Algebra", now)
		d.AddReviewCard(domain.ReviewCardInput{Subject: "Physics", Prompt: "F={{m*a::2nd law}}", Answer: "Newton 2nd"}, now)
		return nil
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return st, dbPath
}

func runPipeSession(t *testing.T, srv *Server, requests []string) ([]Response, string) {
	t.Helper()
	prIn, pwIn := io.Pipe()
	prOut, pwOut := io.Pipe()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var srvErr error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		srvErr = srv.Run(ctx, prIn, pwOut)
		_ = pwOut.Close()
	}()

	var rawOut bytes.Buffer
	var readWG sync.WaitGroup
	readWG.Add(1)
	go func() {
		defer readWG.Done()
		_, _ = io.Copy(&rawOut, prOut)
	}()

	for _, r := range requests {
		if _, err := io.WriteString(pwIn, r+"\n"); err != nil {
			t.Fatalf("write request: %v", err)
		}
	}
	_ = pwIn.Close()
	wg.Wait()
	readWG.Wait()
	if srvErr != nil {
		t.Fatalf("srv.Run error: %v", srvErr)
	}

	// Verify strict stdout hygiene: every non-empty line MUST be valid JSON-RPC 2.0.
	var resps []Response
	sc := bufio.NewScanner(&rawOut)
	sc.Buffer(make([]byte, 64*1024), 4<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var resp Response
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			t.Fatalf("stdout emitted non-JSON line: %q (err=%v)", line, err)
		}
		if resp.JSONRPC != JSONRPCVersion {
			t.Fatalf("stdout emitted invalid jsonrpc version: %q", line)
		}
		resps = append(resps, resp)
	}
	return resps, rawOut.String()
}

func TestMCPReadOnlyLifecycleAndHygiene(t *testing.T) {
	loc := time.FixedZone("MSK", 3*3600)
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, loc) // Wednesday
	st, dbPath := seedMCPTestDB(t, now)

	ro, err := storage.OpenSQLiteReadOnly(dbPath)
	if err != nil {
		t.Fatalf("OpenSQLiteReadOnly: %v", err)
	}
	defer ro.Close()

	var stderr bytes.Buffer
	srv, err := New(Options{
		Store:        ro,
		Config:       config.Default(),
		Version:      "5.5.0-test",
		WriteEnabled: false,
		NowFn:        func() time.Time { return now },
		Stderr:       &stderr,
	})
	if err != nil {
		t.Fatalf("mcp.New: %v", err)
	}

	reqs := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","clientInfo":{"name":"test","version":"1.0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`, // MUST produce NO response
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_summary","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"add_grade","arguments":{"subject":"Math","value":"5"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":7,"method":"resources/read","params":{"uri":"ediary://plan/week"}}`,
		`{"jsonrpc":"2.0","id":8,"method":"prompts/list"}`,
		`{"jsonrpc":"2.0","id":9,"method":"prompts/get","params":{"name":"weekly_study_coach"}}`,
		`{"jsonrpc":"2.0","id":10,"method":"prompts/get","params":{"name":"exam_prep_audit","arguments":{"track":"SAT"}}}`,
		`{"jsonrpc":"2.0","id":11,"method":"prompts/get","params":{"name":"flashcards_from_notes","arguments":{"subject":"Physics"}}}`,
		`{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"calc_what_if","arguments":{"subject":"Physics","hypothetical_grades":["5","5"]}}}`,
	}

	resps, _ := runPipeSession(t, srv, reqs)
	// Notification produces no response, so 12 responses expected for 13 messages.
	if len(resps) != 12 {
		t.Fatalf("expected 12 responses, got %d (stderr=%s)", len(resps), stderr.String())
	}

	// id=3: tools/list must contain ONLY read-only tools (10 tools, zero write tools).
	rawTools, _ := json.Marshal(resps[2].Result)
	var toolList ListToolsResult
	_ = json.Unmarshal(rawTools, &toolList)
	if len(toolList.Tools) != 10 {
		t.Fatalf("expected 10 read-only tools, got %d", len(toolList.Tools))
	}
	for _, tl := range toolList.Tools {
		if !tl.Annotations.ReadOnlyHint || isWriteToolName(tl.Name) {
			t.Fatalf("read-only server leaked write tool: %+v", tl)
		}
	}

	// id=4: get_summary must preserve disabled focus goals (0, not defaulted to 60/300).
	rawSum, _ := json.Marshal(resps[3].Result)
	var sumRes CallToolResult
	_ = json.Unmarshal(rawSum, &sumRes)
	if !strings.Contains(sumRes.Content[0].Text, `"daily_goal_min": 0`) || !strings.Contains(sumRes.Content[0].Text, `"weekly_goal_min": 0`) {
		t.Fatalf("get_summary overrode disabled focus goal 0: %s", sumRes.Content[0].Text)
	}

	// id=5: direct call to add_grade in read-only mode MUST return RPC error -32601.
	if resps[4].Error == nil || resps[4].Error.Code != CodeMethodNotFound {
		t.Fatalf("expected -32601 calling write tool in read-only mode, got %+v", resps[4])
	}

	// id=7: ediary://plan/week returns Markdown.
	rawRes, _ := json.Marshal(resps[6].Result)
	if !strings.Contains(string(rawRes), "text/markdown") || !strings.Contains(string(rawRes), "Study Plan") {
		t.Fatalf("unexpected ediary://plan/week resource: %s", string(rawRes))
	}

	// Confirm DB stayed untouched.
	after, _ := st.Load()
	if len(after.Grades) != 2 {
		t.Fatalf("read-only MCP modified DB grades: %d", len(after.Grades))
	}
}

func TestMCPWriteModeFrozenUndoAndTimerPreservation(t *testing.T) {
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, time.UTC)
	st, _ := seedMCPTestDB(t, now)

	srv, err := New(Options{
		Store:        st,
		Config:       config.Default(),
		Version:      "5.5.0-test",
		WriteEnabled: true,
		NowFn:        func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("mcp.New: %v", err)
	}

	call := func(name string, args map[string]any) CallToolResult {
		t.Helper()
		rawArgs, _ := json.Marshal(args)
		rawReq, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params":  map[string]any{"name": name, "arguments": jsontext.Value(rawArgs)},
		})
		resp := srv.HandleLine(context.Background(), rawReq)
		if resp.Error != nil {
			t.Fatalf("tool %s RPC error: %+v", name, resp.Error)
		}
		rawRes, _ := json.Marshal(resp.Result)
		var out CallToolResult
		_ = json.Unmarshal(rawRes, &out)
		return out
	}

	// 1. Frozen period P1 must be rejected as isError:true.
	fr := call("add_grade", map[string]any{"subject": "Math", "value": "5", "period": 1})
	if !fr.IsError || !strings.Contains(fr.Content[0].Text, "frozen") {
		t.Fatalf("expected frozen period rejection, got %+v", fr)
	}

	// 2. Valid grade in P2 succeeds & records [MCP] in undo_log.
	okG := call("add_grade", map[string]any{"subject": "Physics", "value": "5", "period": 2, "comment": "Lab"})
	if okG.IsError {
		t.Fatalf("add_grade P2 failed: %+v", okG)
	}
	metas, _ := st.ListUndoMeta(5)
	if len(metas) == 0 || metas[0].Origin != domain.OriginMCP {
		t.Fatalf("expected OriginMCP in undo_log, got %+v", metas)
	}

	// 3. add_review_card deduplicates Cloze/Anki prompt.
	c1 := call("add_review_card", map[string]any{"subject": "Physics", "question": "v = {{c1::s/t}}", "answer": "speed"})
	if c1.IsError || !strings.Contains(c1.Content[0].Text, `"created": true`) {
		t.Fatalf("first add_review_card failed: %+v", c1)
	}
	c2 := call("add_review_card", map[string]any{"subject": "Physics", "question": "v = {{s/t}}", "answer": "dup"})
	if c2.IsError || !strings.Contains(c2.Content[0].Text, `"skipped": true`) {
		t.Fatalf("duplicate add_review_card not skipped: %+v", c2)
	}

	// 4. toggle_homework spawns recurring next homework.
	th := call("toggle_homework", map[string]any{"id": 1})
	if th.IsError || !strings.Contains(th.Content[0].Text, `"spawned": true`) {
		t.Fatalf("toggle_homework did not spawn recurring task: %+v", th)
	}

	// 5. Simulate an external [TUI] change + live ActiveTimer.
	if _, err := st.UpdateWithMeta(domain.OriginTUI, "TUI: log focus", func(d *domain.Diary) error {
		service.StartTimer(d, nil, 0, "Math", "", 0, "", now)
		d.AddStudySession(domain.StudySessionInput{Subject: "Math", Minutes: 25, CompletedAt: now}, now)
		return nil
	}); err != nil {
		t.Fatalf("external TUI update: %v", err)
	}

	// undo_last without allow_external MUST refuse [TUI] entry.
	uRefused := call("undo_last", map[string]any{})
	if !uRefused.IsError || !strings.Contains(uRefused.Content[0].Text, "TUI") {
		t.Fatalf("expected external undo refusal, got %+v", uRefused)
	}

	// undo_last with allow_external=true reverts [TUI] entry while preserving ActiveTimer!
	uOK := call("undo_last", map[string]any{"allow_external": true})
	if uOK.IsError {
		t.Fatalf("undo_last allow_external failed: %+v", uOK)
	}
	after, _ := st.Load()
	if after.ActiveTimer == nil || !after.ActiveTimer.Running {
		t.Fatalf("MCP undo_last dropped live ActiveTimer: %+v", after.ActiveTimer)
	}
	if len(after.StudySessions) != 0 {
		t.Fatalf("expected TUI study session undone, got %+v", after.StudySessions)
	}
}

func TestMCPConcurrentReadsAndWrites(t *testing.T) {
	now := time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC)
	st, _ := seedMCPTestDB(t, now)
	srv, err := New(Options{
		Store:        st,
		Config:       config.Default(),
		Version:      "5.5.0-test",
		WriteEnabled: true,
		NowFn:        func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("mcp.New: %v", err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 16)
	for i := range 6 {
		wg.Add(2)
		go func(n int) {
			defer wg.Done()
			req := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"log_study_session","arguments":{"subject":"Math","minutes":10,"note":"sess %d"}}}`, n+1, n)
			resp := srv.HandleLine(context.Background(), []byte(req))
			if resp == nil || resp.Error != nil {
				errCh <- fmt.Errorf("write %d failed: %+v", n, resp)
			}
		}(i)
		go func(n int) {
			defer wg.Done()
			req := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"get_summary","arguments":{}}}`, n+100)
			resp := srv.HandleLine(context.Background(), []byte(req))
			if resp == nil || resp.Error != nil {
				errCh <- fmt.Errorf("read %d failed: %+v", n, resp)
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatal(e)
	}
	after, _ := st.Load()
	if len(after.StudySessions) != 6 {
		t.Fatalf("expected 6 logged sessions, got %d", len(after.StudySessions))
	}
}
