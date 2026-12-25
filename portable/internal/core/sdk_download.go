package core

import (
	"context"
	"crypto/sha1" // Google supplies SHA-1 for SDK archives in the HTTPS repository indexes.
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func sdkAllowedURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if strings.HasPrefix(host, ".") || strings.Contains(host, "..") {
		return false
	}
	return host == "dl.google.com" || host == "dl-ssl.google.com" || strings.HasSuffix(host, ".gvt1.com")
}

var sdkHTTP = &http.Client{
	Timeout: 6 * time.Hour,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 8 || !sdkAllowedURL(req.URL) {
			return errors.New("Google 下载服务器重定向异常")
		}
		return nil
	},
}

func sdkGet(ctx context.Context, address string, offset int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil || !sdkAllowedURL(req.URL) || req.URL.Host != "dl.google.com" || !strings.HasPrefix(address, sdkRepo) {
		return nil, errors.New("无效的 Google 官方仓库地址")
	}
	req.Header.Set("Accept-Encoding", "identity")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := sdkHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if enc := resp.Header.Get("Content-Encoding"); enc != "" && !strings.EqualFold(enc, "identity") {
		resp.Body.Close()
		return nil, errors.New("服务器返回了意外的传输编码")
	}
	return resp, nil
}

func sdkRetry(ctx context.Context, fn func() error) error {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt != 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err = fn()
		if err == nil {
			return nil
		}
	}
	return err
}

func sdkMetadata(ctx context.Context, address string) ([]byte, error) {
	if address != sdkRepo+"repository2-3.xml" && address != sdkImages+"sys-img2-3.xml" && address != sdkAOSPImages+"sys-img2-3.xml" {
		return nil, errors.New("无效的 Google SDK 目录地址")
	}
	var data []byte
	err := sdkRetry(ctx, func() error {
		reqCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		resp, err := sdkGet(reqCtx, address, 0)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK || resp.ContentLength > sdkMaxXML || resp.Header.Get("Content-Range") != "" {
			return fmt.Errorf("Google SDK 目录响应异常，HTTP %d", resp.StatusCode)
		}
		data, err = io.ReadAll(io.LimitReader(resp.Body, sdkMaxXML+1))
		if err != nil {
			return err
		}
		if len(data) == 0 || len(data) > sdkMaxXML || (resp.ContentLength >= 0 && int64(len(data)) != resp.ContentLength) {
			return errors.New("Google SDK 目录大小异常")
		}
		return nil
	})
	return data, err
}

// sdkReader keeps copying, extraction and verification interruptible.
type sdkReader struct {
	ctx context.Context
	r   io.Reader
}

func (r sdkReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(b)
}

func sdkVerify(ctx context.Context, name string, pkg Package) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	digest := sha1.New()
	n, err := io.CopyBuffer(digest, sdkReader{ctx, io.LimitReader(f, pkg.Size+1)}, make([]byte, 1<<20))
	if err != nil {
		return err
	}
	if n != pkg.Size || hex.EncodeToString(digest.Sum(nil)) != pkg.sha1 {
		return errors.New("文件与 Google SDK 目录中的大小或 SHA-1 校验值不一致")
	}
	return nil
}

func sdkDownload(ctx context.Context, cache string, pkg Package, progress func(string, int64, int64)) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	partial := filepath.Join(cache, "androidpad-"+pkg.sha1+".part")
	// Copy a retained partial once into a private file. Do not append to or
	// truncate a pre-existing cache entry that could have multiple hard links.
	tmp, err := os.CreateTemp(cache, filepath.Base(partial)+"-")
	if err != nil {
		return "", err
	}
	stage := tmp.Name()
	keep := false
	defer func() {
		tmp.Close()
		if !keep {
			_ = os.Remove(stage)
		}
	}()
	// An abrupt process exit can leave a private stage instead of the normal
	// checkpoint. Resume the longest valid local candidate, then verify all bytes.
	candidate := partial
	var retained int64
	entries, err := os.ReadDir(cache)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		// macOS v2.1 stored both complete and interrupted downloads as ZIPs.
		legacy := runtime.GOOS == "darwin" && entry.Name() == pkg.Key+"-"+pkg.sha1+".zip"
		if !legacy && entry.Name() != filepath.Base(partial) && !strings.HasPrefix(entry.Name(), filepath.Base(partial)+"-") {
			continue
		}
		if file, err := entry.Info(); err == nil && file.Mode().IsRegular() && file.Size() > retained && file.Size() <= pkg.Size {
			candidate = filepath.Join(cache, entry.Name())
			retained = file.Size()
		}
	}
	if info, statErr := os.Lstat(candidate); statErr == nil {
		if !info.Mode().IsRegular() || (runtime.GOOS == "darwin" && !macOwned(candidate, false)) {
			return "", errors.New("缓存路径不是独立的普通文件")
		}
		if info.Size() > 0 && info.Size() <= pkg.Size {
			previous, err := os.Open(candidate)
			if err != nil {
				return "", err
			}
			src, err := previous.Stat()
			if err == nil && os.SameFile(info, src) {
				_, err = io.Copy(tmp, sdkReader{ctx, io.LimitReader(previous, info.Size())})
			}
			previous.Close()
			if err != nil {
				return "", err
			}
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", statErr
	}

	err = sdkRetry(ctx, func() error {
		info, err := tmp.Stat()
		if err != nil {
			return err
		}
		size := info.Size()
		progress(pkg.Title, size, pkg.Size)
		if size < pkg.Size {
			if err = sdkTransfer(ctx, tmp, pkg, size, progress); err != nil {
				return err
			}
		}
		if err = tmp.Sync(); err != nil {
			return err
		}
		progress("正在校验 "+pkg.Title, pkg.Size, pkg.Size)
		if err = sdkVerify(ctx, stage, pkg); err != nil && ctx.Err() == nil {
			if resetErr := tmp.Truncate(0); resetErr != nil {
				return resetErr
			}
			if _, resetErr := tmp.Seek(0, io.SeekStart); resetErr != nil {
				return resetErr
			}
			_ = os.Remove(candidate)
		}
		return err
	})
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		// Preserve an interrupted transfer, but never replace a longer partial.
		if fresh, e := os.Stat(stage); e == nil && fresh.Size() > 0 {
			old, e := os.Lstat(partial)
			if errors.Is(e, os.ErrNotExist) || (e == nil && old.Mode().IsRegular() && fresh.Size() > old.Size()) {
				_ = os.Rename(stage, partial)
			}
		}
		return "", err
	}
	_ = os.Remove(candidate)
	keep = true
	return stage, nil
}

func sdkTransfer(ctx context.Context, file *os.File, pkg Package, offset int64, progress func(string, int64, int64)) error {
	reqCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Keep long image downloads alive while bytes arrive, including over slow links.
	stall := time.AfterFunc(90*time.Second, cancel)
	defer stall.Stop()
	resp, err := sdkGet(reqCtx, pkg.url, offset)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	contentRange := resp.Header.Get("Content-Range")
	switch resp.StatusCode {
	case http.StatusPartialContent:
		if offset == 0 || contentRange != fmt.Sprintf("bytes %d-%d/%d", offset, pkg.Size-1, pkg.Size) {
			return errors.New("下载续传范围不匹配")
		}
	case http.StatusOK:
		if contentRange != "" {
			return errors.New("下载响应范围异常")
		}
		// A server may ignore Range and return the full archive.
		offset = 0
	default:
		return fmt.Errorf("Google SDK 下载响应异常，HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != pkg.Size-offset {
		return errors.New("下载大小与 SDK 目录不符")
	}
	if _, err = file.Seek(offset, io.SeekStart); err != nil {
		return err
	}
	buffer := make([]byte, 256<<10)
	last := time.Time{}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, readErr := resp.Body.Read(buffer)
		if n > 0 {
			stall.Reset(90 * time.Second)
			if int64(n) > pkg.Size-offset {
				return errors.New("服务器返回的文件超出预期大小")
			}
			// A 200 response can be interrupted before the first byte. Preserve
			// our old checkpoint until a valid replacement chunk arrives.
			if offset == 0 {
				if err = file.Truncate(0); err != nil {
					return err
				}
			}
			if _, err = file.Write(buffer[:n]); err != nil {
				return err
			}
			offset += int64(n)
			if time.Since(last) > 150*time.Millisecond || offset == pkg.Size {
				progress(pkg.Title, offset, pkg.Size)
				last = time.Now()
			}
		}
		if readErr == io.EOF {
			if offset != pkg.Size {
				return io.ErrUnexpectedEOF
			}
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}
