package cmd

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"maestro-cli/internal/maestroapi"
)

func TestWriteRunsList(t *testing.T) {
	var out bytes.Buffer
	if err := writeRunsList(&out, nil, false, 0); err != nil || !strings.Contains(out.String(), "No runs yet") {
		t.Errorf("no runs: %q, %v", out.String(), err)
	}

	out.Reset()
	created := time.Date(2026, 10, 7, 9, 30, 0, 0, time.Local)
	err := writeRunsList(&out, []maestroapi.Run{
		{ID: 31, Repo: "lab/sim", Ref: "main", BuildID: 12, Status: "running", Lines: map[string]int{"running": 2, "queued": 1, "succeeded": 4}, CreatedAt: created},
		{ID: 4, Repo: "lab/fit", Ref: "v2", BuildID: 9, Status: "failed", Lines: map[string]int{"failed": 1}, CreatedAt: created},
	}, false, 2)
	if err != nil {
		t.Fatal(err)
	}
	wantTable(t, out.String(), [][]string{
		{"RUN", "REPO", "BUILD", "STATUS", "LINES", "CREATED"},
		{"31", "lab/sim@main", "#12", "running", "1 queued, 2 running, 4 succeeded", "2026-10-07"},
		{"4", "lab/fit@v2", "#9", "failed", "1 failed"},
	})
	if strings.Contains(out.String(), "USER") {
		t.Errorf("says whose the caller's own runs are: %q", out.String())
	}
}

// The list says when a run expires once one of them does within a week,
// and has no such column otherwise.
func TestWriteRunsListExpiring(t *testing.T) {
	now := time.Now()
	runs := []maestroapi.Run{
		{ID: 33, Repo: "lab/sim", Ref: "main", BuildID: 12, Status: "running", CreatedAt: now},
		{ID: 32, Repo: "lab/sim", Ref: "main", BuildID: 12, Status: "succeeded", CreatedAt: now, ExpiresAt: now.Add(30 * 24 * time.Hour)},
		{ID: 31, Repo: "lab/sim", Ref: "main", BuildID: 12, Status: "succeeded", CreatedAt: now, Kept: true},
	}
	var out bytes.Buffer
	writeRunsList(&out, runs, false, 3)
	if strings.Contains(out.String(), "EXPIRES") {
		t.Errorf("an EXPIRES column with no run expiring within a week:\n%s", out.String())
	}
	runs[1].ExpiresAt = now.Add(3*24*time.Hour + time.Minute)
	out.Reset()
	writeRunsList(&out, runs, false, 3)
	wantTable(t, out.String(), [][]string{
		{"RUN", "REPO", "BUILD", "STATUS", "LINES", "CREATED", "EXPIRES"},
		{"33", "lab/sim@main", "#12", "running", "just now", "-"},
		{"32", "lab/sim@main", "#12", "succeeded", "just now", "in 3d"},
		{"31", "lab/sim@main", "#12", "succeeded", "just now", "kept"},
	})

	out.Reset()
	writeRunShow(&out, &runs[1], false)
	if !strings.Contains(out.String(), "Maestro deletes the files of this run on ") || !strings.Contains(out.String(), "`maestro runs keep 32`") {
		t.Errorf("run 32 doesn't say when it expires:\n%s", out.String())
	}
	out.Reset()
	writeRunShow(&out, &runs[2], false)
	if strings.Contains(out.String(), "deletes") {
		t.Errorf("kept run 31 says it expires:\n%s", out.String())
	}
}

func TestWriteKept(t *testing.T) {
	var out bytes.Buffer
	writeKept(&out, &maestroapi.Run{ID: 31, Kept: true}, true)
	if !strings.Contains(out.String(), "Kept run 31.") || !strings.Contains(out.String(), "`maestro runs keep 31 --off`") {
		t.Errorf("keeping: %q", out.String())
	}
	out.Reset()
	writeKept(&out, &maestroapi.Run{ID: 31, ExpiresAt: time.Date(2026, 11, 20, 14, 0, 0, 0, time.Local)}, false)
	if !strings.Contains(out.String(), "Run 31 is no longer kept. Maestro deletes it and its files on 2026-11-20 at 14:00.") {
		t.Errorf("letting it go: %q", out.String())
	}
	out.Reset()
	writeKept(&out, &maestroapi.Run{ID: 31}, false)
	if !strings.Contains(out.String(), "It expires as your other runs do.") {
		t.Errorf("letting go a run that doesn't expire: %q", out.String())
	}
}

// With everyone's runs, each says whose it is: by name, or by email for
// someone the provider gave no name.
func TestWriteRunsListOfEveryone(t *testing.T) {
	ana := maestroapi.Run{ID: 31, Repo: "lab/sim", Ref: "main", BuildID: 12, Status: "running"}
	ana.User.Name, ana.User.Email = "Ana", "ana@example.com"
	bob := maestroapi.Run{ID: 4, Repo: "lab/fit", Ref: "v2", BuildID: 9, Status: "failed"}
	bob.User.Email = "bob@example.com"

	var out bytes.Buffer
	if err := writeRunsList(&out, []maestroapi.Run{ana, bob}, true, 2); err != nil {
		t.Fatal(err)
	}
	wantTable(t, out.String(), [][]string{
		{"RUN", "USER", "REPO", "BUILD", "STATUS", "LINES", "CREATED"},
		{"31", "Ana", "lab/sim@main", "#12", "running"},
		{"4", "bob@example.com", "lab/fit@v2", "#9", "failed"},
	})
}

// wantTable checks that got has exactly these rows, each with its fields in
// this order.
func wantTable(t *testing.T, got string, rows [][]string) {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) != len(rows) {
		t.Fatalf("wrote %d lines, want %d: %q", len(lines), len(rows), got)
	}
	for i, want := range rows {
		at := 0
		for _, field := range want {
			found := strings.Index(lines[i][at:], field)
			if found < 0 {
				t.Errorf("line %d lacks %q, or has it out of place: %q", i, field, lines[i])
				break
			}
			at += found + len(field)
		}
	}
}

// stdout is what f printed.
func stdout(t *testing.T, f func() error) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	real := os.Stdout
	os.Stdout = w
	printed := make(chan string)
	go func() {
		all, _ := io.ReadAll(r)
		printed <- string(all)
	}()
	err = f()
	os.Stdout = real
	w.Close()
	return <-printed, err
}

// runsFlags sets what the flags of runs list and runs show would, for one test.
func runsFlags(t *testing.T, watch, asJSON, all bool) {
	t.Helper()
	t.Cleanup(func() { runsWatch, runsAsJSON, runsAll, maestroKey = false, false, false, "" })
	runsWatch, runsAsJSON, runsAll, maestroKey = watch, asJSON, all, "k"
}

func background() *cobra.Command {
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())
	return cmd
}

func TestRunsListAll(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		fmt.Fprint(w, `[{"id": 31, "user": {"name": "Ana"}, "repo": "o/r", "ref": "main", "status": "running"}]`)
	}))
	defer srv.Close()
	t.Setenv("MAESTRO_ORQ_URL", srv.URL)

	runsFlags(t, false, false, true)
	got, err := stdout(t, func() error { return runRunsList(background(), nil) })
	if err != nil || !strings.Contains(got, "USER") || !strings.Contains(got, "Ana") {
		t.Errorf("--all printed %q, %v", got, err)
	}

	runsFlags(t, false, true, false)
	got, err = stdout(t, func() error { return runRunsList(background(), nil) })
	var runs []maestroapi.Run
	if err != nil || json.Unmarshal([]byte(got), &runs) != nil || len(runs) != 1 || runs[0].ID != 31 || runs[0].User.Name != "Ana" {
		t.Errorf("--json printed %q, %v", got, err)
	}

	if !reflect.DeepEqual(asked, []string{"/api/runs?all=true", "/api/runs"}) {
		t.Errorf("asked %q", asked)
	}
}

// --json is for a script, which reads one answer; nothing is asked of the
// server before saying so.
func TestJSONWithWatchIsRefused(t *testing.T) {
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked++ }))
	defer srv.Close()
	t.Setenv("MAESTRO_ORQ_URL", srv.URL)
	runsFlags(t, true, true, false)
	runsInterval = 2 * time.Second

	for name, run := range map[string]func(*cobra.Command, []string) error{"runs list": runRunsList, "runs show": runRunsShow} {
		if err := run(background(), []string{}); err == nil || !strings.Contains(err.Error(), "can't be used with --watch") {
			t.Errorf("%s --json --watch: %v", name, err)
		}
	}
	if asked != 0 {
		t.Errorf("asked the server %d time(s)", asked)
	}
}

func TestRunsShowWithoutARun(t *testing.T) {
	fakeOrq(t)
	runsFlags(t, false, false, false)
	got, err := stdout(t, func() error { return runRunsShow(background(), nil) })
	if err != nil || !strings.HasPrefix(got, "Run 31 ") {
		t.Errorf("showed %q, %v; want the newest, run 31", got, err)
	}

	runsFlags(t, false, true, false)
	got, err = stdout(t, func() error { return runRunsShow(background(), nil) })
	var run maestroapi.Run
	if err != nil || json.Unmarshal([]byte(got), &run) != nil || run.ID != 31 || len(run.Detail) != 2 {
		t.Errorf("--json printed %q, %v", got, err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "[]") }))
	defer srv.Close()
	t.Setenv("MAESTRO_ORQ_URL", srv.URL)
	if err := runRunsShow(background(), nil); err == nil || !strings.Contains(err.Error(), "No runs yet") {
		t.Errorf("with no runs: %v", err)
	}
}

func TestWriteRunShow(t *testing.T) {
	two := 2
	var out bytes.Buffer
	err := writeRunShow(&out, &maestroapi.Run{
		ID: 31, Repo: "lab/sim", Ref: "main", BuildID: 12, Status: "running", Machines: []string{"Q1", "Q2"},
		Detail: []maestroapi.RunLine{
			{Line: 1, Args: []string{"-t", "10", "long run"}, Status: "succeeded", Machine: "Q1", Files: []maestroapi.RunFile{{Path: "out.txt"}, {Path: "plot.png", Missing: true}}},
			{Line: 2, Args: []string{"-t", "20"}, Status: "failed", Machine: "Q2", ExitCode: &two, Error: "logs cut at the 10 MB limit"},
			{Line: 3, Status: "queued"},
		},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"Run 31 of lab/sim@main (build #12): running, on Q1, Q2\n3 line(s): 1 queued, 1 succeeded, 1 failed\n\n",
		"LINE  ARGS", "-t 10 'long run'", "out.txt, plot.png (missing)", "failed (exit 2)", "(image's command)",
		"\nline 2: logs cut at the 10 MB limit\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %q in:\n%s", want, got)
		}
	}
	if !strings.HasSuffix(got, "\n") || strings.HasSuffix(got, "\n\n\n") {
		t.Errorf("ends oddly: %q", got)
	}

	if strings.Contains(got, "TIME") {
		t.Errorf("a column of time from a server that sends none:\n%s", got)
	}

	// Each line's time, or - for no limit.
	twoHours, none := int64(7200), int64(0)
	out.Reset()
	writeRunShow(&out, &maestroapi.Run{ID: 32, Status: "running", Detail: []maestroapi.RunLine{
		{Line: 1, Status: "running", Machine: "Q1", Time: &twoHours},
		{Line: 2, Status: "queued", Time: &none},
	}}, false)
	for _, want := range []string{"STATUS   TIMEOUT  FILES", "running  2h", "queued   -"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("lacks %q in:\n%s", want, out.String())
		}
	}

	// What was sent from the CLI, with the digest of each.
	out.Reset()
	writeRunShow(&out, &maestroapi.Run{ID: 33, Status: "queued", LocalFiles: []string{"maestro.toml", "genvrs.py"},
		SentFiles: []maestroapi.SentFile{{Name: "maestro.toml", SHA256: "ab12"}, {Name: "genvrs.py"}}}, false)
	if got := out.String(); !strings.Contains(got, "Lines from your maestro.toml, genvrs.py") || !strings.Contains(got, "maestro.toml  sha256 ab12") || strings.Contains(got, "genvrs.py  sha256") {
		t.Errorf("sent files:\n%s", got)
	}

	// The files its build was made with, and how to print one.
	out.Reset()
	writeRunShow(&out, &maestroapi.Run{ID: 38, Status: "queued", BuildFiles: []maestroapi.SentFile{{Name: "Dockerfile"}, {Name: "maestro.toml"}, {Name: "genvrs.py"}}}, false)
	if got := out.String(); !strings.Contains(got, "Made with Dockerfile, maestro.toml, genvrs.py; `maestro runs source 38 <file>` prints one.") {
		t.Errorf("build files:\n%s", got)
	}

	// The files its build was sent, with their digests.
	out.Reset()
	writeRunShow(&out, &maestroapi.Run{ID: 37, Status: "queued", BuildSentFiles: []maestroapi.SentFile{{Name: "maestro.toml", SHA256: "cd34"}}}, false)
	if got := out.String(); !strings.Contains(got, "Its build was made with your maestro.toml") || !strings.Contains(got, "maestro.toml  sha256 cd34") {
		t.Errorf("build's sent files:\n%s", got)
	}

	// A run whose lines may reach the network says so.
	yes := true
	out.Reset()
	writeRunShow(&out, &maestroapi.Run{ID: 36, Status: "queued", Network: &yes}, false)
	if !strings.Contains(out.String(), "Its lines may reach the network") {
		t.Errorf("network:\n%s", out.String())
	}

	// The versions of the server that built it and started its lines.
	out.Reset()
	writeRunShow(&out, &maestroapi.Run{ID: 34, Status: "running", OrqVersion: "v1", Detail: []maestroapi.RunLine{
		{Line: 1, Status: "running", OrqVersion: "v2"}, {Line: 2, Status: "running", OrqVersion: "v2"}, {Line: 3, Status: "queued"},
	}}, false)
	if !strings.Contains(out.String(), "Built by Maestro v1, lines started by v2.") {
		t.Errorf("versions:\n%s", out.String())
	}

	out.Reset()
	writeRunShow(&out, &maestroapi.Run{ID: 35, Status: "succeeded", DeletedAt: time.Date(2026, 11, 2, 15, 0, 0, 0, time.Local)}, false)
	if !strings.Contains(out.String(), "Deleted on 2026-11-02 at 15:00, with its logs and files. This is its record.") {
		t.Errorf("deleted:\n%s", out.String())
	}

	out.Reset()
	writeRunShow(&out, &maestroapi.Run{ID: 5, Status: "queued"}, false)
	if !strings.Contains(out.String(), "on any machine") {
		t.Errorf("a run that names no machine: %q", out.String())
	}
}

// A line's stdout goes to stdout and its stderr to stderr; one kept before
// the two were apart, or by a server that doesn't know them apart, goes to
// stdout whole.
func TestWriteLineLogs(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		fmt.Fprintf(w, "<%s>", r.URL.Query().Get("stream"))
	}))
	defer srv.Close()
	t.Setenv("MAESTRO_ORQ_URL", srv.URL)
	started := time.Now()

	cases := []struct {
		name           string
		line           maestroapi.RunLine
		stdout, stderr string
	}{
		{"kept apart", maestroapi.RunLine{Line: 2, StartedAt: started, Logs: []string{"stdout", "stderr"}}, "<stdout>", "<stderr>"},
		{"kept together", maestroapi.RunLine{Line: 2, StartedAt: started, Logs: []string{"combined"}}, "<combined>", ""},
		{"an older server", maestroapi.RunLine{Line: 2, StartedAt: started}, "<combined>", ""},
		{"never started", maestroapi.RunLine{Line: 2, Logs: []string{}}, "", ""},
		{"never started, older server", maestroapi.RunLine{Line: 2}, "", ""},
	}
	for _, c := range cases {
		var stdout, stderr bytes.Buffer
		if err := writeLineLogs(context.Background(), 31, c.line, 5, false, &stdout, &stderr); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if stdout.String() != c.stdout || stderr.String() != c.stderr {
			t.Errorf("%s: stdout %q, stderr %q; want %q, %q", c.name, stdout.String(), stderr.String(), c.stdout, c.stderr)
		}
	}
	if len(asked) == 0 || asked[0] != "/api/runs/31/lines/2/logs?stream=stdout&tail=5" {
		t.Errorf("asked %q", asked)
	}
	for stream, want := range map[string]string{"stdout": "2/stdout.log", "stderr": "2/stderr.log", "combined": "2.log"} {
		if got := logFileName(2, stream); got != want {
			t.Errorf("the %s of line 2 is kept as %q, want %q", stream, got, want)
		}
	}
}

func TestLineCountsSayEveryLevelALineWaitsAt(t *testing.T) {
	got := lineCounts(map[string]int{"queued": 4, "assigned": 3, "running": 1})
	if want := "4 queued, 3 assigned, 1 running"; got != want {
		t.Errorf("lineCounts = %q, want %q", got, want)
	}
}

// A run whose outputs are shared downloads one tree of them, each file
// once however many lines wrote it, beside each line's logs.
func TestRunsGetShared(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		switch {
		case r.URL.Path == "/api/runs/7":
			fmt.Fprint(w, `{"id": 7, "status": "succeeded", "outputs_layout": "shared", "line_detail": [
				{"line": 1, "status": "succeeded", "started_at": "2026-11-14T10:00:00Z", "logs": ["stdout", "stderr"],
				 "files": [{"path": "results/1/x.txt"}, {"path": "results/summary.txt"}]},
				{"line": 2, "status": "succeeded", "started_at": "2026-11-14T10:00:00Z", "logs": ["stdout", "stderr"],
				 "files": [{"path": "results/2/x.txt"}, {"path": "results/summary.txt"}]}]}`)
		case strings.Contains(r.URL.Path, "/files/"):
			fmt.Fprint(w, "content of "+r.URL.Path)
		case strings.HasSuffix(r.URL.Path, "/logs"):
			fmt.Fprint(w, "log")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("MAESTRO_ORQ_URL", srv.URL)
	maestroKey = "k"
	t.Cleanup(func() { maestroKey = "" })

	dir := t.TempDir()
	if err := runRunsGet(background(), []string{"7", dir}); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"7/shared/results/1/x.txt", "7/shared/results/2/x.txt", "7/shared/results/summary.txt", "7/1/stdout.log", "7/2/stderr.log"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("%s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "7/1/results")); err == nil {
		t.Error("a shared output was put under a line")
	}
	summaries := 0
	for _, p := range asked {
		if strings.HasSuffix(p, "/files/results/summary.txt") {
			summaries++
		}
	}
	if summaries != 1 {
		t.Errorf("summary.txt downloaded %d times, want once", summaries)
	}
}

// Each file of a line that ended is checked against the digest the server
// took, and one that differs fails the download.
func TestRunsGetChecksDigests(t *testing.T) {
	good := fmt.Sprintf("%x", sha256.Sum256([]byte("content of /api/runs/8/lines/1/files/out.txt")))
	digest := good
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/runs/8":
			fmt.Fprintf(w, `{"id": 8, "status": "succeeded", "line_detail": [
				{"line": 1, "status": "succeeded", "logs": [], "files": [{"path": "out.txt", "sha256": %q}]}]}`, digest)
		case strings.Contains(r.URL.Path, "/files/"):
			fmt.Fprint(w, "content of "+r.URL.Path)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("MAESTRO_ORQ_URL", srv.URL)
	maestroKey = "k"
	t.Cleanup(func() { maestroKey = "" })
	runsGetForce = true
	t.Cleanup(func() { runsGetForce = false })

	dir := t.TempDir()
	if err := runRunsGet(background(), []string{"8", dir}); err != nil {
		t.Fatalf("a file as the server took it: %v", err)
	}
	digest = strings.Repeat("0", 64)
	if err := runRunsGet(background(), []string{"8", dir}); err == nil || !strings.Contains(err.Error(), "isn't what line 1 wrote") {
		t.Errorf("a file that differs: %v", err)
	}
}

// A retry sends the lines named, or none for the failed ones, and answers
// as `maestro run` does.
func TestRunsRetry(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/runs/31/retry" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, strings.TrimSpace(string(body)))
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"id": 32, "build_id": 12, "retry_of": 31, "status": "queued", "line_detail": [{"line": 2, "status": "queued"}]}`)
	}))
	defer srv.Close()
	t.Setenv("MAESTRO_ORQ_URL", srv.URL)
	runsFlags(t, false, false, false)
	t.Cleanup(func() { runsQuiet, runsRetryFailed, runsRetryLines = false, false, nil })

	got, err := stdout(t, func() error { return runRunsRetry(background(), []string{"31"}) })
	if err != nil || !strings.Contains(got, "Queued run 32 of build #12, a retry of run 31: 1 line(s)") {
		t.Errorf("printed %q, %v", got, err)
	}
	runsQuiet, runsRetryLines = true, []int64{2, 5}
	got, err = stdout(t, func() error { return runRunsRetry(background(), []string{"31"}) })
	if err != nil || got != "32\n" {
		t.Errorf("-q printed %q, %v", got, err)
	}
	if !reflect.DeepEqual(bodies, []string{`{}`, `{"lines":[2,5]}`}) {
		t.Errorf("sent %q", bodies)
	}

	runsRetryFailed = true
	if err := runRunsRetry(background(), []string{"31"}); err == nil || !strings.Contains(err.Error(), "pick one") {
		t.Errorf("--failed with --line: %v", err)
	}
}

// --line cancels each line named once, and says which; a refusal stops it
// after saying which were cancelled before.
func TestRunsCancelLines(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if r.URL.Path == "/api/runs/31/lines/7/cancel" {
			w.WriteHeader(http.StatusConflict)
			fmt.Fprint(w, `{"error": "line 7 of run 31 has already ended, with status succeeded, so there is nothing to cancel"}`)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	t.Setenv("MAESTRO_ORQ_URL", srv.URL)
	runsFlags(t, false, false, false)
	t.Cleanup(func() { runsCancelLines = nil })

	runsCancelLines = []int64{2, 5, 2}
	got, err := stdout(t, func() error { return runRunsCancel(background(), []string{"31"}) })
	if err != nil || !strings.Contains(got, "Cancelled lines 2 and 5 of run 31.") {
		t.Errorf("printed %q, %v", got, err)
	}
	if !reflect.DeepEqual(asked, []string{"/api/runs/31/lines/2/cancel", "/api/runs/31/lines/5/cancel"}) {
		t.Errorf("asked %q", asked)
	}

	runsCancelLines = []int64{2, 7, 9}
	got, err = stdout(t, func() error { return runRunsCancel(background(), []string{"31"}) })
	if err == nil || !strings.Contains(err.Error(), "already ended") || !strings.Contains(got, "Cancelled line 2 of run 31.") {
		t.Errorf("printed %q, %v", got, err)
	}
}

// A record is the server's answer as it is, every field kept, indented.
func TestRunsRecordKeepsEveryField(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"id":9,"commit":"abc","base_images":[{"image":"alpine"}],"line_detail":[]}`)
	}))
	defer srv.Close()
	t.Setenv("MAESTRO_ORQ_URL", srv.URL)
	maestroKey = "k"
	t.Cleanup(func() { maestroKey = "" })
	got, err := stdout(t, func() error { return runRunsRecord(background(), []string{"9"}) })
	if err != nil || !strings.Contains(got, `"base_images": [`) || !strings.Contains(got, `"commit": "abc"`) {
		t.Errorf("printed %q, %v", got, err)
	}
}
