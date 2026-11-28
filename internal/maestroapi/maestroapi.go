package maestroapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"maestro-cli/internal/netfail"
)

// Server, when set, says which server to talk to: the CLI's choice among
// its --server, MAESTRO_ORQ_URL and the server it signed in to. Without it,
// MAESTRO_ORQ_URL. There is no default server: "" when nothing names one.
var Server func() string

type verifyKeyResponse struct {
	Valid bool   `json:"valid"`
	Email string `json:"email"`
	// Error says why the key isn't valid.
	Error string `json:"error"`
}

type CLILogin struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// CLILoginResult is one poll answer. Status is pending, approved, denied, or
// expired; Key and Email are only set once, on approved.
type CLILoginResult struct {
	Status string `json:"status"`
	Key    string `json:"key"`
	Email  string `json:"email"`
}

type BuildRequest struct {
	Forge, Host, Owner, Repo, Ref, Server string
	// Files are built in place of the repo's.
	Files LocalFiles
}

// LocalFiles are files sent from where the CLI runs in place of the repo's:
// maestro.toml, the generator it names (GeneratorName is the script's own
// name, for when it names none) and, for a build, the Dockerfile.
type LocalFiles struct {
	Config        string `json:"config,omitempty"`
	Generator     string `json:"generator,omitempty"`
	GeneratorName string `json:"generator_name,omitempty"`
	Dockerfile    string `json:"dockerfile,omitempty"`
}

// Empty says whether no file is sent.
func (l LocalFiles) Empty() bool {
	return l.Config == "" && l.Generator == "" && l.Dockerfile == ""
}

// StreamEvent is one line of the /api/builds NDJSON response: either a
// stream chunk, or (only on the final line) a status.
type StreamEvent struct {
	Stream  string `json:"stream,omitempty"`
	Status  string `json:"status,omitempty"`
	BuildID int64  `json:"build_id,omitempty"` // 0 from a server that doesn't say
	ImageID string `json:"image_id,omitempty"`
	Error   string `json:"error,omitempty"`
	// LocalFiles are the files the server built in place of the repo's;
	// a server too old for them leaves it out.
	LocalFiles []string `json:"local_files,omitempty"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// SentFile is a file sent from the CLI as the server keeps it: the name it
// stood in for and its SHA-256, empty for one sent before the server kept
// what was sent.
type SentFile struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256,omitempty"`
}

// Build is one `maestro build`, whether or not it still has its image.
// Status is running, success or error.
type Build struct {
	ID         int64    `json:"id"`
	Forge      string   `json:"forge"`
	Host       string   `json:"host"`
	Repo       string   `json:"repo"`
	Ref        string   `json:"ref"`
	Status     string   `json:"status"`
	ImageID    string   `json:"image_id,omitempty"`
	Error      string   `json:"error,omitempty"`
	LocalFiles []string `json:"local_files,omitempty"`
	// SentFiles are the same with the SHA-256 of each; left out by a
	// server from before.
	SentFiles  []SentFile `json:"sent_files,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt time.Time  `json:"finished_at"`
}

type Image struct {
	ID        string    `json:"id"`
	Tag       string    `json:"tag"`
	BuildID   int64     `json:"build_id"`
	Repo      string    `json:"repo"`
	Ref       string    `json:"ref"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

// Run is one `maestro run`: a container per line, spread
// over the machines. Status is queued, running, succeeded, failed or
// cancelled.
type Run struct {
	ID   int64 `json:"id"`
	User struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"user"`
	BuildID  int64    `json:"build_id"`
	Repo     string   `json:"repo"`
	Ref      string   `json:"ref"`
	Status   string   `json:"status"`
	Machines []string `json:"machines"`
	Outputs  []string `json:"outputs"`
	// OutputsLayout is per-line, each line's outputs apart, or shared, every
	// line's in one tree; empty from a server from before.
	OutputsLayout string `json:"outputs_layout,omitempty"`
	// LocalFiles are those sent from the CLI its lines came from.
	LocalFiles []string `json:"local_files,omitempty"`
	// SentFiles are the same with the SHA-256 of each; left out by a
	// server from before.
	SentFiles []SentFile `json:"sent_files,omitempty"`
	// BuildSentFiles are those sent to its build, with the SHA-256 of each.
	BuildSentFiles []SentFile     `json:"build_sent_files,omitempty"`
	Lines          map[string]int `json:"lines"`
	CreatedAt      time.Time      `json:"created_at"`
	Detail         []RunLine      `json:"line_detail"`

	// RetryOf is the run whose lines it runs again; 0 for a run of its own.
	RetryOf int64 `json:"retry_of,omitempty"`
	// OrqVersion is the version of the server that made its build and ran
	// its generator; empty for a build from before it was kept.
	OrqVersion string `json:"orq_version,omitempty"`
	// Kept is whether it was kept from expiring, and ExpiresAt when the
	// server deletes it; zero when it doesn't.
	Kept      bool      `json:"kept,omitempty"`
	ExpiresAt time.Time `json:"expires_at,omitzero"`
	// Network is whether its containers may reach the network; nil from a
	// server from before, whose containers always could.
	Network *bool `json:"network,omitempty"`
	// DeletedAt is when its files were deleted, leaving it as a record;
	// zero while it isn't.
	DeletedAt time.Time `json:"deleted_at,omitzero"`
}

// RunLine is one container of a run. Status is queued (in its user's
// queue), assigned (waiting for room on Machine), starting, running,
// succeeded, failed (non-zero exit), error (it couldn't run) or cancelled;
// a server from before the three queues may say staged, between queued and
// assigned. Active is whether it isn't over.
type RunLine struct {
	Line       int64     `json:"line"`
	Args       []string  `json:"args"`
	Status     string    `json:"status"`
	Active     bool      `json:"active"`
	Machine    string    `json:"machine"`
	ExitCode   *int      `json:"exit_code"`
	Error      string    `json:"error"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	// OrqVersion is the version of the server that assigned and started
	// it; empty before then, or from a server from before.
	OrqVersion string `json:"orq_version,omitempty"`
	// Time is the most seconds it may run: its time in maestro.toml, or
	// the server's limit. 0 is no limit, and nil a server from before
	// lines had a time.
	Time *int64 `json:"time"`
	// Logs names the streams there are logs of: stdout and stderr, or
	// combined for a line kept before the two were kept apart. Nil from a
	// server that only knows them together.
	Logs  []string  `json:"logs"`
	Files []RunFile `json:"files"`
}

// The streams of a line's logs, as RunLine.Logs names them.
const (
	LogStdout   = "stdout"
	LogStderr   = "stderr"
	LogCombined = "combined"
)

type RunFile struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	Missing bool   `json:"missing"`
	// SHA256 is its digest when the server copied it out of its container;
	// empty for a file kept before, or from a server from before.
	SHA256 string `json:"sha256,omitempty"`
}

// Settings are maestro-orq's server-wide settings. Scheduler is nil from
// a server from before it had one.
type Settings struct {
	ImagesPerUser int `json:"images_per_user"`
	// UserMaxCPUs is the most cores a user's lines assigned, starting and
	// running may take together; 0 means no ceiling.
	UserMaxCPUs int64 `json:"user_max_cpus"`
	// RunRetentionDays is how many days after its last line ended a run
	// is deleted; 0 means never.
	RunRetentionDays int64      `json:"run_retention_days"`
	Scheduler        *Scheduler `json:"scheduler"`
	// Limits are the value of each of LimitList, by key; both are empty
	// from a server from before.
	Limits    map[string]int64 `json:"limits,omitempty"`
	LimitList []Limit          `json:"limit_list,omitempty"`
}

// Limit is one of the numbers an administrator sets, as the server
// describes it.
type Limit struct {
	Key     string `json:"key"`
	Unit    string `json:"unit"`
	Default int64  `json:"default"`
	Min     int64  `json:"min"`
	Max     int64  `json:"max"`
	Env     string `json:"env,omitempty"`
	Group   string `json:"group"`
	What    string `json:"what"`
}

// Scheduler is how waiting lines are chosen and given machines: the three
// policies and their parameters. User and Dispatcher are fifo, lcfs, siro
// or pq; Machine may also fit lines in what a machine has free. A server
// from before the three queues sends Select, Allocate and StagedCapacity
// (per group) in place of Dispatcher.
type Scheduler struct {
	User           string  `json:"user"`
	Dispatcher     string  `json:"dispatcher,omitempty"`
	Machine        string  `json:"machine"`
	Select         string  `json:"select,omitempty"`
	Allocate       string  `json:"allocate,omitempty"`
	StagedCapacity int     `json:"staged_capacity,omitempty"`
	Depth          int     `json:"depth"`
	CPUWeight      float64 `json:"cpu_weight"`
	MemoryWeight   float64 `json:"memory_weight"`
	AgingWeight    float64 `json:"aging_weight"`
	ShareWeight    float64 `json:"share_weight"`
	HorizonMinutes float64 `json:"horizon_minutes"`
	Share          string  `json:"share"`
	HalfLifeHours  float64 `json:"half_life_hours"`
	// WindowHours is 0 from a server from before the window.
	WindowHours float64      `json:"window_hours,omitempty"`
	Seed        uint64       `json:"seed"`
	Weights     []UserWeight `json:"weights"`
}

type UserWeight struct {
	User   int64   `json:"user_id"`
	CPUs   float64 `json:"cpus"`
	Memory float64 `json:"memory"`
}

// Machine is a host containers can run on. Status is ready when
// maestro-orq could reach its Podman just now, unreachable otherwise.
type Machine struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// CPUs and MemoryMB are what Podman reports the machine has (0 until
	// maestro-orq reaches it), of which ReserveCPUs and ReserveMemoryMB are
	// kept back from lines.
	CPUs            int64  `json:"cpus"`
	MemoryMB        int64  `json:"memory"`
	ReserveCPUs     int64  `json:"reserve_cpus"`
	ReserveMemoryMB int64  `json:"reserve_memory"`
	Status          string `json:"status"`
	PodmanVersion   string `json:"podman_version"`
}

func StartCLILogin(ctx context.Context) (*CLILogin, error) {
	var login CLILogin
	if err := postJSON(ctx, "/api/cli/login", nil, http.StatusCreated, &login); err != nil {
		return nil, err
	}
	if login.DeviceCode == "" || login.UserCode == "" {
		return nil, fmt.Errorf("maestro-orq returned an incomplete login")
	}
	return &login, nil
}

func PollCLILogin(ctx context.Context, deviceCode string) (*CLILoginResult, error) {
	var result CLILoginResult
	body := struct {
		DeviceCode string `json:"device_code"`
	}{deviceCode}
	if err := postJSON(ctx, "/api/cli/login/poll", body, http.StatusOK, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// TriggerBuild POSTs to /api/builds and invokes onLine for each streamed
// output chunk as it arrives. It blocks until the build finishes or ctx is
// cancelled, returning the final status event.
//
// forgeToken is the read-only token maestro-orq clones with. It is empty for
// a public repo, which needs none.
func TriggerBuild(ctx context.Context, maestroKey, forgeToken string, req BuildRequest, onLine func(string)) (*StreamEvent, error) {
	body, err := json.Marshal(struct {
		Forge  string      `json:"forge"`
		Host   string      `json:"host"`
		Owner  string      `json:"owner"`
		Repo   string      `json:"repo"`
		Ref    string      `json:"ref"`
		Server string      `json:"server,omitempty"`
		Files  *LocalFiles `json:"files,omitempty"`
	}{req.Forge, req.Host, req.Owner, req.Repo, req.Ref, req.Server, filesOrNil(req.Files)})
	if err != nil {
		return nil, fmt.Errorf("encoding request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, BaseURL()+"/api/builds", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+maestroKey)
	if forgeToken != "" {
		httpReq.Header.Set("X-Forge-Token", forgeToken)
	}
	if forgeToken != "" && req.Forge == "github" {
		// What a maestro-orq older than multi-forge support reads.
		httpReq.Header.Set("X-GitHub-Token", forgeToken)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	// No client timeout: builds can run for many minutes. Cancel via ctx instead.
	client := &http.Client{}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, unreachable(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var errResp errorResponse
		json.NewDecoder(resp.Body).Decode(&errResp)
		if errResp.Error == "" {
			return nil, fmt.Errorf("maestro-orq responded with %s", resp.Status)
		}
		return nil, fmt.Errorf("maestro-orq: %s", errResp.Error)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024) // build log lines can be long

	var final StreamEvent
	for scanner.Scan() {
		var evt StreamEvent
		if err := json.Unmarshal(scanner.Bytes(), &evt); err != nil {
			continue
		}
		if evt.Status != "" {
			final = evt
			continue
		}
		onLine(evt.Stream)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading build stream: %w", err)
	}
	if final.Status == "" {
		return nil, fmt.Errorf("build stream ended unexpectedly without a final status")
	}
	return &final, nil
}

// StartRun queues a run of a build. With files, its lines come from them in
// place of the build's: the server clones the repo again for them, with
// forgeToken when it's private, and runs the generator, which takes longer.
func StartRun(ctx context.Context, maestroKey string, buildID int64, files LocalFiles, forgeToken string) (*Run, error) {
	var run Run
	body := struct {
		BuildID int64       `json:"build_id"`
		Files   *LocalFiles `json:"files,omitempty"`
	}{buildID, filesOrNil(files)}
	timeout, header := defaultTimeout, http.Header{}
	if !files.Empty() {
		timeout = localFilesTimeout
		if forgeToken != "" {
			header.Set("X-Forge-Token", forgeToken)
		}
	}
	if err := do(ctx, maestroKey, http.MethodPost, "/api/runs", body, http.StatusCreated, &run, timeout, header); err != nil {
		return nil, err
	}
	return &run, nil
}

// filesOrNil leaves files out of a request that sends none, so that a
// request is what it was before there were files to send.
func filesOrNil(files LocalFiles) *LocalFiles {
	if files.Empty() {
		return nil
	}
	return &files
}

func GetRun(ctx context.Context, maestroKey string, id int64) (*Run, error) {
	var run Run
	if err := doWithKey(ctx, maestroKey, http.MethodGet, runPath(id), nil, http.StatusOK, &run); err != nil {
		return nil, err
	}
	return &run, nil
}

// RunRecord writes a run as the server answers it, every field it sends
// whether or not Run has it: the run's record.
func RunRecord(ctx context.Context, maestroKey string, id int64, w io.Writer) error {
	return download(ctx, maestroKey, runPath(id), w)
}

func GetSettings(ctx context.Context, maestroKey string) (*Settings, error) {
	var settings Settings
	if err := doWithKey(ctx, maestroKey, http.MethodGet, "/api/settings", nil, http.StatusOK, &settings); err != nil {
		return nil, err
	}
	return &settings, nil
}

func BaseURL() string {
	if Server != nil {
		return strings.TrimRight(Server(), "/")
	}
	return strings.TrimRight(os.Getenv("MAESTRO_ORQ_URL"), "/")
}

func VerifyKey(ctx context.Context, key string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, BaseURL()+"/api/keys/verify", nil)
	if err != nil {
		return "", fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", unreachable(err)
	}
	defer resp.Body.Close()

	var result verifyKeyResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decoding response: %w", err)
	}
	if !result.Valid {
		if result.Error != "" {
			return "", errors.New(result.Error)
		}
		return "", fmt.Errorf("invalid maestro key")
	}
	return result.Email, nil
}

// Key is one of the caller's Maestro keys, shown by its prefix.
type Key struct {
	Prefix    string    `json:"prefix"`
	CreatedAt time.Time `json:"created_at"`
	// ExpiresAt is zero when the server's keys don't expire.
	ExpiresAt time.Time `json:"expires_at,omitzero"`
}

// ListKeys returns the caller's Maestro keys, newest first.
func ListKeys(ctx context.Context, maestroKey string) ([]Key, error) {
	var keys []Key
	if err := doWithKey(ctx, maestroKey, http.MethodGet, "/api/keys", nil, http.StatusOK, &keys); err != nil {
		return nil, err
	}
	return keys, nil
}

// RevokeKey revokes the caller's key that starts with prefix.
func RevokeKey(ctx context.Context, maestroKey, prefix string) error {
	return doWithKey(ctx, maestroKey, http.MethodDelete, "/api/keys/"+url.PathEscape(prefix), nil, http.StatusNoContent, nil)
}

// RevokeCurrentKey revokes maestroKey itself.
func RevokeCurrentKey(ctx context.Context, maestroKey string) error {
	return do(ctx, maestroKey, http.MethodDelete, "/api/keys/current", nil, http.StatusNoContent, nil, 10*time.Second, nil)
}

func ListImages(ctx context.Context, maestroKey string) ([]Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, BaseURL()+"/api/images", nil)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+maestroKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, unreachable(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var errResp errorResponse
		json.NewDecoder(resp.Body).Decode(&errResp)
		if errResp.Error == "" {
			return nil, fmt.Errorf("maestro-orq responded with %s", resp.Status)
		}
		return nil, fmt.Errorf("maestro-orq: %s", errResp.Error)
	}

	var images []Image
	if err := json.NewDecoder(resp.Body).Decode(&images); err != nil {
		return nil, fmt.Errorf("decoding response: %w", err)
	}
	return images, nil
}

// ListBuilds returns every build of the caller's, newest first.
func ListBuilds(ctx context.Context, maestroKey string) ([]Build, error) {
	var builds []Build
	if err := doWithKey(ctx, maestroKey, http.MethodGet, "/api/builds", nil, http.StatusOK, &builds); err != nil {
		return nil, err
	}
	return builds, nil
}

// ListRuns returns the caller's runs, newest first; with all, everyone's,
// which only an administrator is given.
func ListRuns(ctx context.Context, maestroKey string, all bool) ([]Run, error) {
	path := "/api/runs"
	if all {
		path += "?all=true"
	}
	var runs []Run
	if err := doWithKey(ctx, maestroKey, http.MethodGet, path, nil, http.StatusOK, &runs); err != nil {
		return nil, err
	}
	return runs, nil
}

func CancelRun(ctx context.Context, maestroKey string, id int64) error {
	return doWithKey(ctx, maestroKey, http.MethodPost, runPath(id)+"/cancel", nil, http.StatusNoContent, nil)
}

// CancelRunLine cancels one line of a run and leaves the others.
func CancelRunLine(ctx context.Context, maestroKey string, id, line int64) error {
	return doWithKey(ctx, maestroKey, http.MethodPost, fmt.Sprintf("%s/lines/%d/cancel", runPath(id), line), nil, http.StatusNoContent, nil)
}

// RetryRun queues a new run of a run's build with the lines named, or with
// none named those that failed, ended in an error or were cancelled.
func RetryRun(ctx context.Context, maestroKey string, id int64, lines []int64) (*Run, error) {
	var run Run
	body := struct {
		Lines []int64 `json:"lines,omitempty"`
	}{lines}
	if err := doWithKey(ctx, maestroKey, http.MethodPost, runPath(id)+"/retry", body, http.StatusCreated, &run); err != nil {
		return nil, err
	}
	return &run, nil
}

// KeepRun keeps a run from expiring, or with keep false lets it expire
// again, and returns the run.
func KeepRun(ctx context.Context, maestroKey string, id int64, keep bool) (*Run, error) {
	method := http.MethodPost
	if !keep {
		method = http.MethodDelete
	}
	var run Run
	if err := doWithKey(ctx, maestroKey, method, runPath(id)+"/keep", nil, http.StatusOK, &run); err != nil {
		return nil, err
	}
	return &run, nil
}

func DeleteRun(ctx context.Context, maestroKey string, id int64) error {
	return doWithKey(ctx, maestroKey, http.MethodDelete, runPath(id), nil, http.StatusNoContent, nil)
}

// LogOptions say which of a line's logs to read, and how.
type LogOptions struct {
	Stream string // LogStdout, LogStderr or LogCombined
	// Tail is the last lines of a line that runs; 0 is all of them.
	Tail int
	// Follow, for a line that runs, goes on until it exits. A server from
	// before follow answers what there is so far, and ends.
	Follow bool
}

// RunLogs writes one stream of what a line's container printed to w: live
// while it runs, and the copy kept once it finished.
func RunLogs(ctx context.Context, maestroKey string, id, line int64, opts LogOptions, w io.Writer) error {
	query := url.Values{"stream": {opts.Stream}}
	if opts.Tail > 0 {
		query.Set("tail", strconv.Itoa(opts.Tail))
	}
	if opts.Follow {
		query.Set("follow", "true")
	}
	path := runPath(id) + "/lines/" + strconv.FormatInt(line, 10) + "/logs?" + query.Encode()
	return download(ctx, maestroKey, path, w)
}

// RunSent writes the content of a file sent from the CLI that a run's lines
// came from to w: the run's own, or else its build's.
func RunSent(ctx context.Context, maestroKey string, id int64, name string, w io.Writer) error {
	return download(ctx, maestroKey, runPath(id)+"/sent/"+url.PathEscape(name), w)
}

func DownloadRunFile(ctx context.Context, maestroKey string, id, line int64, file string, w io.Writer) error {
	segments := strings.Split(file, "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	path := runPath(id) + "/lines/" + strconv.FormatInt(line, 10) + "/files/" + strings.Join(segments, "/")
	return download(ctx, maestroKey, path, w)
}

func RemoveImage(ctx context.Context, maestroKey string, buildID int64) error {
	return doWithKey(ctx, maestroKey, http.MethodDelete, "/api/images/"+strconv.FormatInt(buildID, 10), nil, http.StatusNoContent, nil)
}

func ListMachines(ctx context.Context, maestroKey string) ([]Machine, error) {
	var machines []Machine
	if err := doWithKey(ctx, maestroKey, http.MethodGet, "/api/machines", nil, http.StatusOK, &machines); err != nil {
		return nil, err
	}
	return machines, nil
}

// unreachable words a request that got no answer from the Maestro server.
func unreachable(err error) error {
	host := BaseURL()
	if parsed, parseErr := url.Parse(host); parseErr == nil && parsed.Host != "" {
		host = parsed.Host
	}
	return netfail.Explain(host, err)
}

func postJSON(ctx context.Context, path string, body any, wantStatus int, out any) error {
	var encoded []byte
	if body != nil {
		var err error
		if encoded, err = json.Marshal(body); err != nil {
			return fmt.Errorf("encoding request: %w", err)
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, BaseURL()+path, bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return unreachable(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != wantStatus {
		var errResp errorResponse
		json.NewDecoder(resp.Body).Decode(&errResp)
		if resp.StatusCode == http.StatusNotFound && errResp.Error == "" {
			return fmt.Errorf("this Maestro server does not support `maestro login`")
		}
		if errResp.Error == "" {
			return fmt.Errorf("maestro-orq responded with %s", resp.Status)
		}
		return fmt.Errorf("maestro-orq: %s", errResp.Error)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decoding response: %w", err)
	}
	return nil
}

func runPath(id int64) string {
	return "/api/runs/" + strconv.FormatInt(id, 10)
}

// download copies a response body to w. There is no overall timeout: files
// can be large. Cancel through ctx.
func download(ctx context.Context, maestroKey, path string, w io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, BaseURL()+path, nil)
	if err != nil {
		return fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+maestroKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return unreachable(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var errResp errorResponse
		json.NewDecoder(resp.Body).Decode(&errResp)
		if errResp.Error == "" {
			return fmt.Errorf("maestro-orq responded with %s", resp.Status)
		}
		return fmt.Errorf("maestro-orq: %s", errResp.Error)
	}
	if _, err := io.Copy(w, resp.Body); err != nil {
		return fmt.Errorf("downloading: %w", err)
	}
	return nil
}

// doWithKey sends body (if any) as JSON, authenticated with the Maestro key,
// and decodes the response into out unless out is nil.
// How long a request may take: most, and a run that sent files, for which
// the server clones the repo and runs its generator.
const (
	defaultTimeout    = 60 * time.Second
	localFilesTimeout = 4 * time.Minute
)

func doWithKey(ctx context.Context, maestroKey, method, path string, body any, wantStatus int, out any) error {
	return do(ctx, maestroKey, method, path, body, wantStatus, out, defaultTimeout, nil)
}

// do is doWithKey with its timeout, and header added to the request.
func do(ctx context.Context, maestroKey, method, path string, body any, wantStatus int, out any, timeout time.Duration, header http.Header) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encoding request: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, BaseURL()+path, reader)
	if err != nil {
		return fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+maestroKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, values := range header {
		req.Header[name] = values
	}

	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return unreachable(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != wantStatus {
		var errResp errorResponse
		json.NewDecoder(resp.Body).Decode(&errResp)
		if resp.StatusCode == http.StatusNotFound && errResp.Error == "" {
			return fmt.Errorf("this Maestro server is too old for that; update it")
		}
		if errResp.Error == "" {
			return fmt.Errorf("maestro-orq responded with %s", resp.Status)
		}
		return fmt.Errorf("maestro-orq: %s", errResp.Error)
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decoding response: %w", err)
	}
	return nil
}
