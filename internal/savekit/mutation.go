package savekit

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Mutation source limits, mirroring the pinned upstream staging policy.
const (
	maxWriteFile  = 64 << 20
	maxWriteTotal = 256 << 20
	maxWriteFiles = 2048
)

// ExportFile is one file of a verified export or preview: console path with a
// leading slash, size and SHA-256 of its bytes.
type ExportFile struct {
	Path   string
	Size   int64
	SHA256 string
}

// Export is a verified save export's identity and file record.
type Export struct {
	Dir     string
	TitleID string
	UID     string
	Archive Archive
	Files   []ExportFile
}

// ReadExport verifies an export folder and returns its identity and files.
func ReadExport(dir string) (Export, error) {
	m, err := verifyAndLoadExport(dir)
	if err != nil {
		return Export{}, err
	}
	return exportFromManifest(dir, m)
}

func exportFromManifest(dir string, m exportManifest) (Export, error) {
	export := Export{
		Dir: dir, TitleID: m.ProgramID, UID: m.UID,
		Archive: Archive{
			Space: uint32(m.Space), Type: uint32(m.Type),
			Rank: uint32(m.Rank), Index: uint32(m.Index),
		},
	}
	if m.TitleID != "" {
		if m.ProgramID != "" && m.TitleID != m.ProgramID {
			return Export{}, errors.New("the save export has conflicting program IDs")
		}
		export.TitleID = m.TitleID
	}
	if !titlePattern.MatchString(export.TitleID) || !uidPattern.MatchString(export.UID) {
		return Export{}, errors.New("the save export has an invalid identity")
	}
	if len(m.Entries) > 0 {
		export.Files = make([]ExportFile, len(m.Entries))
		for i, entry := range m.Entries {
			export.Files[i] = ExportFile(entry)
		}
	}
	return export, nil
}

// MatchesTarget verifies the export's identity against the confirmed
// operation target: title, account and archive rank and index. A device save
// records an all-zero account, which matches its title's target.
func (e Export) MatchesTarget(request Request) error {
	if e.TitleID != request.TitleID {
		return fmt.Errorf("the save belongs to title %s, not the confirmed %s", e.TitleID, request.TitleID)
	}
	if e.UID != request.UID && e.UID != strings.Repeat("0", 32) {
		return errors.New("the save belongs to a different account than confirmed")
	}
	want := Archive{Space: 1, Type: 1}
	if request.Archive != nil {
		want = *request.Archive
	}
	if e.Archive.Space != want.Space || e.Archive.Type != want.Type ||
		e.Archive.Rank != want.Rank || e.Archive.Index != want.Index {
		return fmt.Errorf("the save archive (space %d type %d rank %d index %d) differs from the confirmed target",
			e.Archive.Space, e.Archive.Type, e.Archive.Rank, e.Archive.Index)
	}
	return nil
}

// Preview is the confirmed record of what one operation will change, bound to
// the request by its digest.
type Preview struct {
	Files   []ExportFile
	Bytes   int64
	Digest  string
	TitleID string
	UID     string
	Archive Archive
}

func previewDigest(files []ExportFile) string {
	hash := sha256.New()
	var number [20]byte
	var text [sha256.Size * 2]byte
	for _, file := range files {
		writePreviewString(hash, file.Path, text[:])
		_, _ = hash.Write([]byte{'\t'})
		_, _ = hash.Write(strconv.AppendInt(number[:0], file.Size, 10))
		_, _ = hash.Write([]byte{'\t'})
		writePreviewString(hash, file.SHA256, text[:])
		_, _ = hash.Write([]byte{'\n'})
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func writePreviewString(h hash.Hash, value string, buf []byte) {
	for len(value) > 0 {
		n := copy(buf, value)
		_, _ = h.Write(buf[:n])
		value = value[n:]
	}
}

// PreviewWrite scans a local save folder the way the pinned upstream staging
// does: regular files only, safe names, per-file and total size limits.
func PreviewWrite(folder string) (Preview, error) {
	if !filepath.IsAbs(folder) {
		return Preview{}, errors.New("choose an absolute local save folder")
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return Preview{}, err
	}
	defer root.Close()
	files := make([]ExportFile, 0, 64)
	names := make([]string, 0, 64)
	var total int64
	err = walkExportTree(folder, func(name string, entry fs.DirEntry) error {
		base := entry.Name()
		if base == ".DS_Store" || base == ".nx_save_meta.bin" || strings.HasPrefix(base, "._") ||
			(name == "manifest.json") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		for part := range strings.SplitSeq(name, "/") {
			if !SafeRootName(part) {
				return fmt.Errorf("the source contains an unsafe name: %s", name)
			}
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("the source contains a link or special file: %s", name)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Size() > maxWriteFile || len(files) >= maxWriteFiles {
			return fmt.Errorf("the source contains an unsupported file: %s", name)
		}
		total += info.Size()
		if total > maxWriteTotal {
			return errors.New("the selected save folder is too large for a single write")
		}
		names = append(names, name)
		files = append(files, ExportFile{
			Path: "/" + filepath.ToSlash(name),
			Size: info.Size(),
		})
		return nil
	})
	if err != nil {
		return Preview{}, err
	}
	if len(files) == 0 {
		return Preview{}, errors.New("the selected folder contains no save files")
	}
	digests, err := hashRootFiles(root, names, total, nil, nil)
	if err != nil {
		return Preview{}, err
	}
	for i := range files {
		files[i].SHA256 = digests[i]
	}
	slices.SortFunc(files, func(a, b ExportFile) int { return strings.Compare(a.Path, b.Path) })
	return Preview{Files: files, Bytes: total, Digest: previewDigest(files)}, nil
}

// PreviewRestore verifies a backup folder and previews the files a restore
// would put back, with the backup's identity.
func PreviewRestore(folder string) (Preview, error) {
	var total int64
	m, err := verifyAndLoadExportWithCheck(folder, func(m exportManifest) error {
		if len(m.Entries) == 0 || len(m.Entries) > maxWriteFiles {
			return errors.New("the selected backup has too many files for one restore")
		}
		total = 0
		for _, file := range m.Entries {
			if file.Size < 0 || file.Size > maxWriteFile {
				return fmt.Errorf("the selected backup has a file larger than 64 MiB: %s", file.Path)
			}
			total += file.Size
			if total > maxWriteTotal {
				return errors.New("the selected backup is too large for one restore")
			}
		}
		return nil
	})
	if err != nil {
		return Preview{}, err
	}
	export, err := exportFromManifest(folder, m)
	if err != nil {
		return Preview{}, err
	}
	files := export.Files
	slices.SortFunc(files, func(a, b ExportFile) int { return strings.Compare(a.Path, b.Path) })
	return Preview{
		Files: files, Bytes: total, Digest: previewDigest(files),
		TitleID: export.TitleID, UID: export.UID, Archive: export.Archive,
	}, nil
}

// PreviewDelete previews the one save-root file a delete removes.
func PreviewDelete(fileName string) Preview {
	files := []ExportFile{{Path: "/" + fileName}}
	hash := sha256.Sum256([]byte("delete\n/" + fileName + "\n"))
	return Preview{Files: files, Digest: hex.EncodeToString(hash[:])}
}

// CompareWritten verifies a fresh read-back export holds every written file
// with its written hash. Unrelated live files are expected and ignored.
func CompareWritten(readback Export, preview Preview) error {
	live := make(map[string]ExportFile, len(readback.Files))
	for _, file := range readback.Files {
		live[file.Path] = file
	}
	for _, written := range preview.Files {
		got, ok := live[written.Path]
		if !ok {
			return fmt.Errorf("the read-back save is missing the written file %s", written.Path)
		}
		if got.Size != written.Size || got.SHA256 != written.SHA256 {
			return fmt.Errorf("the read-back save differs from the written data: %s", written.Path)
		}
	}
	return nil
}

// CompareDeleted verifies a fresh read-back export no longer holds the deleted
// file and every other pre-operation file is intact.
func CompareDeleted(readback, backup Export, fileName string) error {
	target := "/" + fileName
	live := make(map[string]ExportFile, len(readback.Files))
	for _, file := range readback.Files {
		if file.Path == target {
			return errors.New("the deleted file is still present after commit: " + target)
		}
		live[file.Path] = file
	}
	if len(live) != len(backup.Files)-1 {
		return errors.New("the read-back save's file list changed beyond the deleted file")
	}
	for _, before := range backup.Files {
		if before.Path == target {
			continue
		}
		got, ok := live[before.Path]
		if !ok || got.Size != before.Size || got.SHA256 != before.SHA256 {
			return fmt.Errorf("another save file changed after deletion: %s", before.Path)
		}
	}
	return nil
}

// CompareExports verifies the live export matches the expected export exactly.
func CompareExports(live, expected Export) error {
	if len(live.Files) != len(expected.Files) {
		return errors.New("the live save's file list differs from the export")
	}
	byHash := make(map[string]ExportFile, len(live.Files))
	for _, file := range live.Files {
		byHash[file.Path] = file
	}
	for _, want := range expected.Files {
		got, ok := byHash[want.Path]
		if !ok || got.Size != want.Size || got.SHA256 != want.SHA256 {
			return fmt.Errorf("the live save differs from the export: %s", want.Path)
		}
	}
	return nil
}
