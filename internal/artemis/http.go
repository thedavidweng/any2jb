package artemis

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func runJSON[T any](ctx context.Context, c Client, args ...string) (T, error) {
	var result T
	out, err := c.run(ctx, args...)
	if err != nil {
		return result, err
	}
	if err := decode(out, &result); err != nil {
		return result, err
	}
	return result, nil
}

func runHostJSON[T any](ctx context.Context, c Client, host string, args ...string) (T, error) {
	var result T
	hostArgs, err := c.hostArgs(host)
	if err != nil {
		return result, err
	}
	return runJSON[T](ctx, c, append(args, hostArgs...)...)
}

// Status reports the launcher banner.
func (c Client) Status(ctx context.Context, host string) (Status, error) {
	status, err := runHostJSON[Status](ctx, c, host, "status", "--json")
	if err != nil {
		return Status{}, err
	}
	if !status.OK || !Recognized(status.Banner) {
		return Status{}, ErrNotArtemis
	}
	return status, nil
}

// Health reports the launcher banner plus the Lua, platform and engine probes.
func (c Client) Health(ctx context.Context, host string) (Health, error) {
	health, err := runHostJSON[Health](ctx, c, host, "health", "--json")
	if err != nil {
		return Health{}, err
	}
	if !health.OK || !Recognized(health.Banner) || health.Lua == "" || health.Platform == "" {
		return Health{}, ErrNotArtemis
	}
	return health, nil
}

// Probe checks whether the launcher can rename a save file atomically.
func (c Client) Probe(ctx context.Context, host string) (Probe, error) {
	return runHostJSON[Probe](ctx, c, host, "probe")
}

// Discover scans one private /24 for Artemis launchers.
func (c Client) Discover(ctx context.Context, subnet string) ([]Found, error) {
	prefix := strings.TrimSuffix(strings.TrimSpace(subnet), ".")
	parts := strings.Split(prefix, ".")
	if len(parts) != 3 {
		return nil, errors.New("discovery needs a private subnet prefix such as 192.168.1")
	}
	for _, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 || number > 255 || strconv.Itoa(number) != part {
			return nil, errors.New("discovery needs a private subnet prefix such as 192.168.1")
		}
	}
	// A scan is only ever local: the subnet must address the private LAN.
	if err := ConsoleAddress(prefix+".1", false); err != nil {
		return nil, fmt.Errorf("%w: discovery stays on the local private network", ErrAddress)
	}
	args := append([]string{"discover", "--json", "--subnet", prefix}, c.portArgs()...)
	return runJSON[[]Found](ctx, c, args...)
}

// Stat reports existence and size of one launcher save file.
func (c Client) Stat(ctx context.Context, host, savePath string) (FileStat, error) {
	hostArgs, err := c.hostArgs(host)
	if err != nil {
		return FileStat{}, err
	}
	path, err := ReadPath(savePath)
	if err != nil {
		return FileStat{}, err
	}
	return runJSON[FileStat](ctx, c, append([]string{"stat", "--json", "--path", path}, hostArgs...)...)
}

// Get downloads one launcher save file to an absolute destination and returns
// the verified size and SHA-256.
func (c Client) Get(ctx context.Context, request GetRequest) (Download, error) {
	hostArgs, err := c.hostArgs(request.Host)
	if err != nil {
		return Download{}, err
	}
	path, err := ReadPath(request.Path)
	if err != nil {
		return Download{}, err
	}
	if !filepath.IsAbs(request.Out) {
		return Download{}, errors.New("the download destination must be an absolute path")
	}
	if info, err := os.Stat(filepath.Dir(request.Out)); err != nil || !info.IsDir() {
		return Download{}, fmt.Errorf("the download folder %s is not a directory", filepath.Dir(request.Out))
	}
	if _, err := os.Lstat(request.Out); err == nil && !request.Overwrite {
		return Download{}, fmt.Errorf("%s already exists; choose another destination", request.Out)
	}
	args := []string{"get", "--json", "--path", path, "--out", request.Out}
	if request.SHA256 != "" {
		args = append(args, "--sha256", request.SHA256)
	}
	if request.Size > 0 {
		args = append(args, "--size", strconv.FormatInt(request.Size, 10))
	}
	download, err := runJSON[Download](ctx, c, append(args, hostArgs...)...)
	if err != nil {
		return Download{}, err
	}
	if download.Size < 0 || len(download.SHA256) != 64 {
		return Download{}, fmt.Errorf("%w: the download reply is incomplete", ErrProtocol)
	}
	return download, nil
}

// Eval runs Lua on the console. It refuses to start Node without explicit
// consent to execute arbitrary code.
func (c Client) Eval(ctx context.Context, request EvalRequest) (EvalResult, error) {
	if !request.ConfirmedArbitraryCode {
		return EvalResult{}, fmt.Errorf("%w: running Lua on the console needs ConfirmedArbitraryCode", ErrConsent)
	}
	hostArgs, err := c.hostArgs(request.Host)
	if err != nil {
		return EvalResult{}, err
	}
	code := request.Code
	if code == "" {
		if request.File == "" {
			return EvalResult{}, errors.New("enter Lua code to run")
		}
		info, err := os.Lstat(request.File)
		if err != nil || !info.Mode().IsRegular() {
			return EvalResult{}, fmt.Errorf("%s is not a regular Lua source file", request.File)
		}
		if info.Size() > BodyLimit {
			return EvalResult{}, ErrTooLarge
		}
		source, err := os.ReadFile(request.File)
		if err != nil {
			return EvalResult{}, err
		}
		code = string(source)
	}
	if strings.TrimSpace(code) == "" {
		return EvalResult{}, errors.New("enter Lua code to run")
	}
	if len(code) > BodyLimit {
		return EvalResult{}, ErrTooLarge
	}
	// The source travels in a private file, never in the process arguments.
	source, cleanup, err := c.privateFile("eval", []byte(code))
	if err != nil {
		return EvalResult{}, err
	}
	defer cleanup()
	parsed, err := runJSON[EvalResult](ctx, c, append([]string{"eval", "--json", "--file", source}, hostArgs...)...)
	if err != nil {
		return EvalResult{}, err
	}
	if !parsed.OK {
		return EvalResult{}, fmt.Errorf("%w: %s", ErrLua, parsed.Result)
	}
	return parsed, nil
}

// Put uploads one file into the launcher save. It refuses to start Node without
// explicit consent, and backs the target up before any byte is written.
func (c Client) Put(ctx context.Context, request PutRequest) (Upload, error) {
	if !request.ConfirmedMutation {
		return Upload{}, fmt.Errorf("%w: uploading a save file needs ConfirmedMutation", ErrConsent)
	}
	hostArgs, err := c.hostArgs(request.Host)
	if err != nil {
		return Upload{}, err
	}
	path, err := SavePath(request.Path)
	if err != nil {
		return Upload{}, err
	}
	info, err := os.Lstat(request.In)
	if err != nil || !info.Mode().IsRegular() {
		return Upload{}, fmt.Errorf("%s is not a regular upload source file", request.In)
	}
	if info.Size() > BodyLimit {
		return Upload{}, ErrTooLarge
	}
	backup, err := c.backupFile(ctx, hostArgs, path, "upload")
	if err != nil {
		return Upload{}, fmt.Errorf("the pre-upload backup failed: %w", err)
	}
	args := []string{"put", "--json", "--path", path, "--in", request.In}
	if request.Force {
		args = append(args, "--force")
	}
	if request.Atomic {
		args = append(args, "--atomic")
	}
	upload, err := runJSON[Upload](ctx, c, append(args, hostArgs...)...)
	if err != nil {
		return Upload{}, fmt.Errorf("the upload failed; the pre-upload backup is %s: %w", backup.Dir, err)
	}
	if !upload.Verified || len(upload.SHA256) != 64 {
		return Upload{}, fmt.Errorf("%w: the upload was not verified by read-back", ErrIntegrity)
	}
	upload.Backup = backup.Dir
	return upload, nil
}

// Remove deletes one launcher save file. It refuses to start Node without
// explicit consent, and backs the file up before the delete.
func (c Client) Remove(ctx context.Context, request RemoveRequest) (Deletion, error) {
	if !request.ConfirmedMutation {
		return Deletion{}, fmt.Errorf("%w: deleting a save file needs ConfirmedMutation", ErrConsent)
	}
	hostArgs, err := c.hostArgs(request.Host)
	if err != nil {
		return Deletion{}, err
	}
	path, err := SavePath(request.Path)
	if err != nil {
		return Deletion{}, err
	}
	backup, err := c.backupFile(ctx, hostArgs, path, "delete")
	if err != nil {
		return Deletion{}, fmt.Errorf("the pre-delete backup failed: %w", err)
	}
	deletion, err := runJSON[Deletion](ctx, c, append([]string{"rm", "--json", "--path", path}, hostArgs...)...)
	if err != nil {
		return Deletion{}, fmt.Errorf("the delete failed; the pre-delete backup is %s: %w", backup.Dir, err)
	}
	if !deletion.Deleted {
		return Deletion{}, fmt.Errorf("%w: the launcher did not confirm the delete", ErrProtocol)
	}
	deletion.Backup = backup.Dir
	return deletion, nil
}

// Backup copies explicit launcher files into a private folder and returns the
// verified manifest. An empty request.Dir selects a fresh 0700 folder under
// <Support>/artemis/backups.
func (c Client) Backup(ctx context.Context, request BackupRequest) (Backup, error) {
	hostArgs, err := c.hostArgs(request.Host)
	if err != nil {
		return Backup{}, err
	}
	names := make([]string, 0, len(request.Files))
	for _, file := range request.Files {
		path, err := ReadPath(file)
		if err != nil {
			return Backup{}, err
		}
		names = append(names, strings.TrimPrefix(path, "save:/"))
	}
	dir := request.Dir
	if dir == "" {
		dir, err = c.freshBackupFolder("backup")
	} else {
		if !filepath.IsAbs(dir) {
			return Backup{}, errors.New("the backup folder must be an absolute path")
		}
		err = os.MkdirAll(dir, 0o700)
	}
	if err != nil {
		return Backup{}, err
	}
	return c.backupInto(ctx, hostArgs, dir, names)
}

// backupFile is the mandatory pre-mutation backup of one launcher save file.
func (c Client) backupFile(ctx context.Context, hostArgs []string, path, prefix string) (Backup, error) {
	name, err := ReadPath(path)
	if err != nil {
		return Backup{}, err
	}
	dir, err := c.freshBackupFolder(prefix)
	if err != nil {
		return Backup{}, err
	}
	return c.backupInto(ctx, hostArgs, dir, []string{strings.TrimPrefix(name, "save:/")})
}

func (c Client) backupInto(ctx context.Context, hostArgs []string, dir string, names []string) (Backup, error) {
	args := []string{"backup", "--json", "--out", dir}
	if len(names) > 0 {
		args = append(args, "--files", strings.Join(names, ","))
	}
	manifest, err := runJSON[BackupManifest](ctx, c, append(args, hostArgs...)...)
	if err != nil {
		return Backup{}, err
	}
	made := Backup{Dir: dir, Manifest: manifest}
	if made.Manifest.Scope != "explicit-files" || made.Manifest.Complete {
		return Backup{}, fmt.Errorf("%w: the backup is not an explicit-file backup", ErrProtocol)
	}
	for _, entry := range made.Manifest.Entries {
		if len(entry.SHA256) != 64 || entry.Size < 0 {
			return Backup{}, fmt.Errorf("%w: the backup manifest is incomplete", ErrProtocol)
		}
	}
	return made, nil
}
