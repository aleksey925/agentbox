package download

import (
	"archive/tar"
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
	"strings"
	"time"
)

const UserAgent = "agentbox/1.0"

var Client = &http.Client{
	Timeout: 5 * time.Minute,
}

var MaxArtifactBytes int64 = 1 << 30

const maxChecksumsBytes = 1 << 20

func FetchLatestGitHubTag(ctx context.Context, owner, repo string) (string, error) {
	url := "https://github.com/" + owner + "/" + repo + "/releases/latest"

	client := &http.Client{
		Timeout: 5 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", UserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusFound && resp.StatusCode != http.StatusMovedPermanently {
		return "", fmt.Errorf("unexpected status: %s", resp.Status)
	}

	location := resp.Header.Get("Location")
	if location == "" {
		return "", errors.New("no redirect location")
	}

	parts := strings.Split(location, "/tag/")
	if len(parts) != 2 {
		return "", fmt.Errorf("unexpected redirect URL: %s", location)
	}

	return parts[1], nil
}

type progressReader struct {
	reader     io.Reader
	downloaded int64
	total      int64
	progress   func(downloaded, total int64)
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.reader.Read(p)
	if n > 0 {
		pr.downloaded += int64(n)
		if pr.progress != nil {
			pr.progress(pr.downloaded, pr.total)
		}
	}
	switch err {
	case nil:
		return n, nil
	case io.EOF:
		return n, io.EOF
	default:
		return n, fmt.Errorf("read: %w", err)
	}
}

func FetchChecksum(ctx context.Context, checksumsURL, assetName string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, checksumsURL, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", UserAgent)

	resp, err := Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch checksums: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to fetch checksums: %s", resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxChecksumsBytes))
	if err != nil {
		return "", fmt.Errorf("read checksums: %w", err)
	}

	for line := range strings.SplitSeq(string(body), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		if strings.TrimPrefix(fields[1], "*") == assetName {
			return fields[0], nil
		}
	}

	return "", fmt.Errorf("checksum for %s not found", assetName)
}

func downloadAsset(
	ctx context.Context,
	assetURL, expectedSHA256 string,
	progress func(downloaded, total int64),
) (io.Reader, func(), error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, http.NoBody)
	if err != nil {
		return nil, nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", UserAgent)

	resp, err := Client.Do(req) //nolint:bodyclose // closed via the returned cleanup (streaming) or the defer below (verified)
	if err != nil {
		return nil, nil, fmt.Errorf("http get: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, nil, fmt.Errorf("failed to download asset: %s", resp.Status)
	}

	pr := &progressReader{
		reader:   resp.Body,
		total:    resp.ContentLength,
		progress: progress,
	}

	if expectedSHA256 == "" {
		return pr, func() { resp.Body.Close() }, nil
	}

	defer resp.Body.Close()

	tmp, err := os.CreateTemp("", "agentbox-download-*")
	if err != nil {
		return nil, nil, fmt.Errorf("create temp file: %w", err)
	}
	cleanup := func() {
		tmp.Close()
		os.Remove(tmp.Name())
	}

	hasher := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(pr, MaxArtifactBytes+1))
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("download asset: %w", err)
	}
	if n > MaxArtifactBytes {
		cleanup()
		return nil, nil, fmt.Errorf("asset exceeds %d bytes", MaxArtifactBytes)
	}

	got := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(got, expectedSHA256) {
		cleanup()
		return nil, nil, fmt.Errorf("checksum mismatch: expected %s, got %s", expectedSHA256, got)
	}

	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("seek temp file: %w", err)
	}

	return tmp, cleanup, nil
}

func DownloadBinary(
	ctx context.Context,
	assetURL, destPath, expectedSHA256 string,
	progress func(downloaded, total int64),
) error {
	if expectedSHA256 == "" {
		return errors.New("checksum is required")
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return fmt.Errorf("create dest dir: %w", err)
	}

	verified, cleanup, err := downloadAsset(ctx, assetURL, expectedSHA256, progress)
	if err != nil {
		return err
	}
	defer cleanup()

	tmpPath := destPath + ".tmp"
	out, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	if _, err := io.Copy(out, verified); err != nil {
		out.Close()
		os.Remove(tmpPath)
		return fmt.Errorf("copy to file: %w", err)
	}
	if err := out.Close(); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("close file: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("chmod: %w", err)
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("rename: %w", err)
	}
	return nil
}

func DownloadAndExtractTarGz(
	ctx context.Context,
	assetURL, destDir, binaryInArchive, destBinaryName, expectedSHA256 string,
	progress func(downloaded, total int64),
) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return fmt.Errorf("create dest dir: %w", err)
	}

	archive, cleanup, err := downloadAsset(ctx, assetURL, expectedSHA256, progress)
	if err != nil {
		return err
	}
	defer cleanup()

	gzr, err := gzip.NewReader(archive)
	if err != nil {
		return fmt.Errorf("create gzip reader: %w", err)
	}
	defer gzr.Close()

	tr := tar.NewReader(io.LimitReader(gzr, MaxArtifactBytes+1))

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar header: %w", err)
		}

		if hdr.Typeflag != tar.TypeReg {
			continue
		}

		name := filepath.Base(hdr.Name)
		if name == binaryInArchive {
			destPath := filepath.Join(destDir, destBinaryName)
			out, err := os.Create(destPath)
			if err != nil {
				return fmt.Errorf("create file: %w", err)
			}

			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				os.Remove(destPath)
				return fmt.Errorf("copy to file: %w", err)
			}
			out.Close()

			if err := os.Chmod(destPath, 0o755); err != nil {
				os.Remove(destPath)
				return fmt.Errorf("chmod: %w", err)
			}
			return nil
		}
	}

	return fmt.Errorf("binary '%s' not found in archive", binaryInArchive)
}

func DownloadAndExtractTarGzAll(
	ctx context.Context,
	assetURL, destDir, expectedSHA256 string,
	stripComponents int,
	progress func(downloaded, total int64),
) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return fmt.Errorf("create dest dir: %w", err)
	}

	archive, cleanup, err := downloadAsset(ctx, assetURL, expectedSHA256, progress)
	if err != nil {
		return err
	}
	defer cleanup()

	gzr, err := gzip.NewReader(archive)
	if err != nil {
		return fmt.Errorf("create gzip reader: %w", err)
	}
	defer gzr.Close()

	root, err := os.OpenRoot(destDir)
	if err != nil {
		return fmt.Errorf("open dest dir: %w", err)
	}
	defer root.Close()

	tr := tar.NewReader(io.LimitReader(gzr, MaxArtifactBytes+1))
	extractor := &tarExtractor{
		root:            root,
		destDir:         destDir,
		cleanDestDir:    filepath.Clean(destDir) + string(os.PathSeparator),
		stripComponents: stripComponents,
	}

	err = extractor.extractAll(tr)
	if escaping := extractor.verifySymlinks(); err == nil {
		err = escaping
	}
	return err
}

type tarExtractor struct {
	root            *os.Root
	destDir         string
	cleanDestDir    string
	stripComponents int
	symlinks        []extractedSymlink
}

type extractedSymlink struct {
	path   string
	target string
}

func (e *tarExtractor) extractAll(tr *tar.Reader) error {
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read tar header: %w", err)
		}

		if err := e.extractTarEntry(tr, hdr); err != nil {
			return err
		}
	}
}

func (e *tarExtractor) extractTarEntry(tr *tar.Reader, hdr *tar.Header) error {
	stripped := stripPathComponents(hdr.Name, e.stripComponents)
	if stripped == "" {
		return nil
	}

	destPath := filepath.Join(e.destDir, stripped)
	if !strings.HasPrefix(destPath, e.cleanDestDir) && filepath.Clean(destPath) != filepath.Clean(e.destDir) {
		return fmt.Errorf("invalid file path in archive: %s", hdr.Name)
	}
	rootPath, err := filepath.Rel(e.destDir, destPath)
	if err != nil {
		return fmt.Errorf("invalid file path in archive: %s", hdr.Name)
	}

	switch hdr.Typeflag {
	case tar.TypeDir:
		if err := e.root.MkdirAll(rootPath, 0o755); err != nil {
			return fmt.Errorf("create dir: %w", err)
		}
	case tar.TypeReg:
		return e.writeTarFile(tr, hdr, rootPath)
	case tar.TypeSymlink:
		if filepath.IsAbs(hdr.Linkname) {
			return fmt.Errorf("symlink has absolute target: %s -> %s", hdr.Name, hdr.Linkname)
		}
		resolvedTarget := filepath.Join(filepath.Dir(destPath), hdr.Linkname) //nolint:gosec // checked next line
		if !strings.HasPrefix(resolvedTarget, e.cleanDestDir) && filepath.Clean(resolvedTarget) != filepath.Clean(e.destDir) {
			return fmt.Errorf("symlink target escapes archive root: %s -> %s", hdr.Name, hdr.Linkname)
		}
		if err := e.root.MkdirAll(filepath.Dir(rootPath), 0o755); err != nil {
			return fmt.Errorf("create parent dir: %w", err)
		}
		if err := e.root.Symlink(hdr.Linkname, rootPath); err != nil {
			return fmt.Errorf("create symlink: %w", err)
		}
		e.symlinks = append(e.symlinks, extractedSymlink{path: rootPath, target: hdr.Linkname})
	case tar.TypeXGlobalHeader:
		return nil
	default:
		return fmt.Errorf("unsupported tar entry type %d for %s", hdr.Typeflag, hdr.Name)
	}
	return nil
}

func (e *tarExtractor) verifySymlinks() error {
	var escaping error

	for _, link := range e.symlinks {
		probe := filepath.Dir(link.path) + string(os.PathSeparator) + link.target //nolint:gocritic // filepath.Join cleans the target, which is what hides the escape
		if _, err := e.root.Lstat(probe); err == nil || errors.Is(err, fs.ErrNotExist) {
			continue
		}

		_ = e.root.Remove(link.path)
		if escaping == nil {
			escaping = fmt.Errorf("symlink target escapes archive root: %s -> %s", link.path, link.target)
		}
	}

	return escaping
}

func (e *tarExtractor) writeTarFile(tr *tar.Reader, hdr *tar.Header, rootPath string) error {
	if err := e.root.MkdirAll(filepath.Dir(rootPath), 0o755); err != nil {
		return fmt.Errorf("create parent dir: %w", err)
	}

	out, err := e.root.Create(rootPath)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}

	if _, err := io.Copy(out, tr); err != nil {
		out.Close()
		_ = e.root.Remove(rootPath)
		return fmt.Errorf("copy to file: %w", err)
	}
	out.Close()

	mode := os.FileMode(uint32(hdr.Mode) & 0o777) //nolint:gosec // value bounded by mask
	if err := e.root.Chmod(rootPath, mode); err != nil {
		_ = e.root.Remove(rootPath)
		return fmt.Errorf("chmod: %w", err)
	}
	return nil
}

func stripPathComponents(name string, n int) string {
	if n <= 0 {
		return name
	}
	parts := strings.Split(strings.TrimPrefix(name, "/"), "/")
	if len(parts) <= n {
		return ""
	}
	return strings.Join(parts[n:], "/")
}
