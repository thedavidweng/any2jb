package artemis

import (
	"errors"
	"net/netip"
	"strings"

	"github.com/thedavidweng/any2jb/internal/manifest"
)

// The Artemis launcher serves its own HTTP API on port 8080 and accepts at most
// 28,672 bytes of request body, which mac2jb v0.8.2 enforces before any upload
// or Lua request leaves the Mac.
const (
	DefaultPort = 8080
	BodyLimit   = 0x7000
)

// NodeBinary is the verified Node sidecar that runs pinned plugin scripts.
type NodeBinary string

// httpTool is the pinned Artemis HTTP CLI inside the savekit plugin.
const httpTool = "vendor/ns2-savekit/research/current/tools/artemis-http.cjs"

// Sentinels report the class of a refused or failed Artemis request.
var (
	ErrAddress    = errors.New("enter the console's private IPv4 address")
	ErrSavePath   = errors.New("use a flat save:/ name with letters, numbers, ., _ or -; launcher files are protected")
	ErrTooLarge   = errors.New("the Artemis launcher accepts at most 28,672 bytes per request")
	ErrConsent    = errors.New("explicit confirmation is required")
	ErrNotArtemis = errors.New("the console is not running a supported Artemis launcher")
	ErrConnect    = errors.New("cannot reach the Artemis launcher")
	ErrTimeout    = errors.New("the Artemis launcher did not answer in time")
	ErrLua        = errors.New("Lua returned an error")
	ErrHTTP       = errors.New("the Artemis launcher returned an HTTP error")
	ErrIntegrity  = errors.New("the transfer failed its integrity check")
	ErrProtocol   = errors.New("unexpected Artemis launcher response")
	ErrRefused    = errors.New("the Artemis launcher refused the request")
	ErrUsage      = errors.New("unsupported Artemis request")
)

// toolKinds maps the pinned tool's failure codes onto this package's sentinels.
var toolKinds = map[string]error{
	"ECONN": ErrConnect, "ETIMEDOUT": ErrTimeout, "ELUA": ErrLua, "EHTTP": ErrHTTP,
	"ESIZE": ErrIntegrity, "EHASH": ErrIntegrity, "ESTILL": ErrIntegrity,
	"EPROTO": ErrProtocol, "EPROTECTED": ErrRefused, "EEXIST": ErrRefused,
	"ENOENT": ErrRefused, "EPATH": ErrRefused, "EUSAGE": ErrUsage,
	"ERANGE": ErrUsage, "EATOMIC": ErrRefused,
}

// ToolError is one failed Artemis tool run. Unwrap reports the class of failure
// so a caller can tell an unreachable console from a refused write.
type ToolError struct {
	Kind    string
	Exit    int
	Message string
}

func (e *ToolError) Error() string {
	if e.Kind == "" {
		return "the Artemis HTTP tool failed: " + e.Message
	}
	return "the Artemis HTTP tool failed [" + e.Kind + "]: " + e.Message
}

func (e *ToolError) Unwrap() error { return toolKinds[e.Kind] }

// protectedFiles are the launcher's own files; reads may inspect them, writes
// never replace them.
var protectedFiles = map[string]bool{
	"core.lua": true, "inject.iet": true, "inject.lua": true, "http.lua": true,
	"proggy.ttf": true, "save9999.dat": true, "saveg.dat": true, "system.dat": true,
}

// ConsoleAddress accepts only a private-LAN IPv4 console address. mac2jb v0.8.2
// requires the Mac and the console on the same local network; loopback and
// link-local answers are never a console the user confirmed. allowLoopback
// selects a local fixture.
func ConsoleAddress(host string, allowLoopback bool) error {
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.Is4() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
		return ErrAddress
	}
	if ip.IsLoopback() {
		if allowLoopback {
			return nil
		}
		return ErrAddress
	}
	if !ip.IsPrivate() {
		return ErrAddress
	}
	return nil
}

// SavePath validates a launcher save path that will be written, and returns the
// canonical save:/ form.
func SavePath(input string) (string, error) { return parseSavePath(input, true) }

// ReadPath validates a launcher save path that will only be read.
func ReadPath(input string) (string, error) { return parseSavePath(input, false) }

func parseSavePath(input string, write bool) (string, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" || len(trimmed) > 200 {
		return "", ErrSavePath
	}
	name := strings.TrimPrefix(trimmed, "save:/")
	if name == "" || strings.HasPrefix(name, "/") || strings.Contains(name, "..") ||
		strings.ContainsAny(name, `/\`) || (write && protectedFiles[name]) {
		return "", ErrSavePath
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '.', r == '_', r == '-':
		default:
			return "", ErrSavePath
		}
	}
	return "save:/" + name, nil
}

// Recognized reports whether a /status body came from an Artemis launcher.
func Recognized(banner string) bool {
	if strings.HasPrefix(banner, "nora2hax/seedsow HTTP server\n") {
		return true
	}
	for _, game := range []string{"seedsow", "nora", "nora2", "hamidashi"} {
		if strings.HasPrefix(banner, "n2h HTTP server ("+game+")\n") {
			return true
		}
	}
	return false
}

// Status is the launcher banner and its HTTP status.
type Status struct {
	OK     bool   `json:"ok"`
	Code   int    `json:"status"`
	Banner string `json:"banner"`
	Raw    string `json:"raw"`
}

// Health is the launcher banner plus the Lua, platform and engine probes.
type Health struct {
	OK       bool   `json:"ok"`
	Code     int    `json:"status"`
	Banner   string `json:"banner"`
	Lua      string `json:"lua"`
	Platform string `json:"platform"`
	Engine   string `json:"engine"`
	Raw      string `json:"raw"`
}

// FileStat reports whether one launcher save file exists and its size.
type FileStat struct {
	Exists bool  `json:"exists"`
	Size   int64 `json:"size"`
}

// Download is one verified launcher save download.
type Download struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Upload is one read-back verified launcher save upload.
type Upload struct {
	Path        string `json:"path"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	LocalSHA256 string `json:"localSha256"`
	Verified    bool   `json:"verified"`
	Atomic      bool   `json:"atomic"`
	// Backup is the pre-upload backup folder, always taken before the write.
	Backup string `json:"-"`
}

// Deletion is one confirmed launcher save delete.
type Deletion struct {
	Path    string `json:"path"`
	Deleted bool   `json:"deleted"`
	Reply   string `json:"reply"`
	// Backup is the pre-delete backup folder, always taken before the delete.
	Backup string `json:"-"`
}

// EvalResult is the parsed reply of one /eval request.
type EvalResult struct {
	OK     bool     `json:"ok"`
	Status string   `json:"status"`
	Result string   `json:"result"`
	Output []string `json:"output"`
	Raw    string   `json:"raw"`
}

// RenameProbe is the launcher's answer to an os.rename probe.
type RenameProbe struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason"`
}

// Probe reports whether the launcher can rename a save file atomically.
type Probe struct {
	Rename        RenameProbe `json:"rename"`
	ServerBodyCap int         `json:"serverBodyCap"`
}

// Found is one Artemis launcher that answered a subnet scan.
type Found struct {
	Host   string `json:"host"`
	Banner string `json:"banner"`
}

// BackupEntry records one explicit-file backup member.
type BackupEntry struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// BackupManifest describes an explicit-file backup. The upstream HTTP server has
// no listing endpoint, so a backup is never a complete archive.
type BackupManifest struct {
	Transport string        `json:"transport"`
	Source    string        `json:"source"`
	Scope     string        `json:"scope"`
	Complete  bool          `json:"complete"`
	Note      string        `json:"note"`
	Files     int           `json:"files"`
	Bytes     int64         `json:"bytes"`
	Entries   []BackupEntry `json:"entries"`
}

// Backup is one explicit-file backup folder and its verified manifest.
type Backup struct {
	Dir      string         `json:"dir"`
	Manifest BackupManifest `json:"manifest"`
}

// GetRequest downloads one launcher save file.
type GetRequest struct {
	Host, Path, Out string
	// SHA256 and Size, when set, are verified against the downloaded bytes.
	SHA256 string
	Size   int64
	// Overwrite replaces an existing destination file.
	Overwrite bool
}

// EvalRequest runs Lua on the console. Arbitrary code needs explicit consent.
type EvalRequest struct {
	Host string
	// Code or File supplies the Lua source; Code wins when both are set.
	Code string
	File string
	// ConfirmedArbitraryCode is the user's explicit consent to run code.
	ConfirmedArbitraryCode bool
}

// PutRequest uploads one file into the launcher save. Writing needs explicit
// consent and always backs the target up first.
type PutRequest struct {
	Host, Path, In string
	Force          bool
	Atomic         bool
	// ConfirmedMutation is the user's explicit consent to change console data.
	ConfirmedMutation bool
}

// RemoveRequest deletes one launcher save file. Deleting needs explicit consent
// and always backs the target up first.
type RemoveRequest struct {
	Host, Path string
	// ConfirmedMutation is the user's explicit consent to change console data.
	ConfirmedMutation bool
}

// BackupRequest copies explicit launcher files into a private folder. An empty
// Dir selects a fresh 0700 folder under <Support>/artemis/backups.
type BackupRequest struct {
	Host  string
	Files []string
	Dir   string
}

// Client runs the pinned Artemis HTTP CLI from the verified savekit plugin.
// Every request is validated before Node starts, and nothing is retried here: a
// write must never be replayed blindly.
type Client struct {
	Node     NodeBinary
	ToolRoot string
	Manifest *manifest.Manifest
	// Support is the private app support root; temporary Lua sources and the
	// default backup folder live beneath it.
	Support string
	// Port is the launcher HTTP port; zero selects 8080.
	Port int
	// AllowLoopback permits 127.0.0.0/8 for local fixtures.
	AllowLoopback bool
}
