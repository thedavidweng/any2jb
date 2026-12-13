package plugins

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const copyBufferSize = 32 * 1024

func fetchVerifiedFile(ctx context.Context, cacheDir, cacheName, downloadURL, wantSHA256 string) (string, error) {
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return "", err
	}
	cached := filepath.Join(cacheDir, cacheName)
	if info, err := os.Lstat(cached); err == nil {
		if info.Mode().IsRegular() && verifyFileDigest(cached, wantSHA256) == nil {
			return cached, nil
		}
		if err := os.Remove(cached); err != nil {
			return "", err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("plugin download %s: %s", cacheName, resp.Status)
	}
	tmp, err := os.CreateTemp(cacheDir, ".plugin-dl-")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	sum := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(tmp, sum), resp.Body)
	closeErr := tmp.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return "", err
	}
	got := hex.EncodeToString(sum.Sum(nil))
	if got != wantSHA256 {
		return "", fmt.Errorf("digest mismatch for %s: got %s, want %s", cacheName, got, wantSHA256)
	}
	if err := os.Rename(tmp.Name(), cached); err != nil {
		return "", err
	}
	return cached, nil
}

func extractTarGzMember(archivePath, suffix, dest string, mode os.FileMode) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		clean := "/" + strings.TrimLeft(hdr.Name, "./")
		if !strings.HasSuffix(clean, suffix) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return err
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, tr)
		return errors.Join(copyErr, out.Close())
	}
	return fmt.Errorf("archive %s missing %s", filepath.Base(archivePath), suffix)
}

func extractZipTree(archivePath, prefix, dest string, mapRel func(rel string) (destRel string, keep bool)) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer zr.Close()
	seen := map[string]bool{}
	madeDirs := map[string]bool{}
	buf := make([]byte, copyBufferSize)
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		rel, ok := strings.CutPrefix(zf.Name, prefix)
		if !ok || !fs.ValidPath(rel) || strings.Contains(rel, `\`) {
			return fmt.Errorf("invalid zip entry %q", zf.Name)
		}
		destRel, keep := rel, true
		if mapRel != nil {
			destRel, keep = mapRel(rel)
		}
		if !keep {
			continue
		}
		if !fs.ValidPath(destRel) || strings.Contains(destRel, `\`) {
			return fmt.Errorf("invalid zip target %q", destRel)
		}
		if zf.Mode()&os.ModeSymlink != 0 || !zf.Mode().IsRegular() {
			return fmt.Errorf("non-regular zip entry %q", rel)
		}
		if seen[destRel] {
			return fmt.Errorf("duplicate zip entry %q", destRel)
		}
		seen[destRel] = true
		target := filepath.Join(dest, filepath.FromSlash(destRel))
		targetDir := filepath.Dir(target)
		if !madeDirs[targetDir] {
			if err := os.MkdirAll(targetDir, 0o700); err != nil {
				return err
			}
			madeDirs[targetDir] = true
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o400)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.CopyBuffer(out, rc, buf)
		if err := errors.Join(copyErr, out.Close(), rc.Close()); err != nil {
			return err
		}
	}
	return nil
}

func copyReadOnlyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	return errors.Join(copyErr, out.Close())
}

func verifyFileDigest(filePath, wantSHA256 string) error {
	info, err := os.Lstat(filePath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("non-regular file %s", filePath)
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != wantSHA256 {
		return fmt.Errorf("digest mismatch for %s: got %s, want %s", filepath.Base(filePath), got, wantSHA256)
	}
	return nil
}

func readFileDigest(filePath string) ([]byte, string, error) {
	info, err := os.Lstat(filePath)
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() {
		return nil, "", fmt.Errorf("non-regular file %s", filePath)
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(data)
	return data, hex.EncodeToString(sum[:]), nil
}

func verifyDirectoryTree(dir string, wantFiles int, wantTreeSHA256 string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	type item struct{ name, digest string }
	var items []item
	sum := sha256.New()
	buf := make([]byte, copyBufferSize)
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("non-regular file %s", name)
		}
		f, err := root.Open(name)
		if err != nil {
			return err
		}
		sum.Reset()
		_, copyErr := io.CopyBuffer(sum, f, buf)
		closeErr := f.Close()
		if err := errors.Join(copyErr, closeErr); err != nil {
			return err
		}
		items = append(items, item{name: name, digest: hex.EncodeToString(sum.Sum(nil))})
		return nil
	})
	if err != nil {
		return err
	}
	if len(items) != wantFiles {
		return fmt.Errorf("tree file count mismatch: got %d, want %d", len(items), wantFiles)
	}
	slices.SortFunc(items, func(a, b item) int { return strings.Compare(a.name, b.name) })
	tree := sha256.New()
	zero := []byte{0}
	newline := []byte{'\n'}
	for _, it := range items {
		_, _ = tree.Write([]byte(it.name))
		_, _ = tree.Write(zero)
		_, _ = tree.Write([]byte(it.digest))
		_, _ = tree.Write(newline)
	}
	if got := hex.EncodeToString(tree.Sum(nil)); got != wantTreeSHA256 {
		return fmt.Errorf("tree digest mismatch: got %s, want %s", got, wantTreeSHA256)
	}
	return nil
}
