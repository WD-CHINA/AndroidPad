package core

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Extract into a new sibling of the destination. The final rename cannot
// merge with an existing installation and stays on the same filesystem.
func sdkUnpack(ctx context.Context, archive, sdk string, c sdkComponent) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	source, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer source.Close()
	dir, name := path.Split(c.dir)
	parent := sdk
	if err = sdkDirectory(parent); err != nil {
		return err
	}
	for _, segment := range strings.Split(strings.TrimSuffix(dir, "/"), "/") {
		if segment != "" {
			parent = filepath.Join(parent, segment)
			if err = sdkDirectory(parent); err != nil {
				return err
			}
		}
	}
	stage, err := os.MkdirTemp(parent, ".androidpad-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = sdkExtract(ctx, source.File, stage, name); err != nil {
		return err
	}
	content := filepath.Join(stage, name)
	if err = c.check(content); err != nil {
		return err
	}
	if info, err := os.Lstat(filepath.Join(content, "source.properties")); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("安装包缺少有效的 source.properties")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	target := filepath.Join(parent, name)
	if _, err = os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("目录 %s 已存在，已保留原内容", target)
	}
	return os.Rename(content, target)
}

func sdkLocal(name, root string) bool {
	if !utf8.ValidString(name) || strings.ContainsAny(name, "\\:\x00") || path.Clean(name) != name ||
		!filepath.IsLocal(filepath.FromSlash(name)) || !(name == root || strings.HasPrefix(name, root+"/")) {
		return false
	}
	for _, s := range strings.Split(name, "/") {
		if strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") {
			return false
		}
	}
	return true
}

type sdkLink struct{ name, target string }

func sdkExtract(ctx context.Context, files []*zip.File, stage, root string) error {
	if len(files) == 0 || len(files) > 150000 {
		return errors.New("SDK 压缩包文件数量异常")
	}
	var links []sdkLink
	var expanded uint64
	const maxSize uint64 = 32 << 30
	buf := make([]byte, 256<<10)
	for _, item := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := strings.TrimSuffix(item.Name, "/")
		if !sdkLocal(name, root) || (name == root && !item.Mode().IsDir()) {
			return fmt.Errorf("SDK 压缩包路径不安全，%q", item.Name)
		}
		if item.UncompressedSize64 > maxSize-expanded {
			return errors.New("SDK 压缩包解压后过大")
		}
		expanded += item.UncompressedSize64
		dest := filepath.Join(stage, filepath.FromSlash(name))
		if item.Mode().IsDir() {
			if err := os.MkdirAll(dest, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		switch item.Mode().Type() {
		case os.ModeSymlink:
			target, err := sdkReadLink(item, root)
			if err != nil {
				return err
			}
			links = append(links, sdkLink{dest, target})
		case 0:
			if err := sdkExtractFile(ctx, item, dest, buf); err != nil {
				return err
			}
		default:
			return fmt.Errorf("SDK 压缩包包含不受支持的文件类型，%q", name)
		}
	}
	// Create links last, so an earlier ZIP entry can never redirect a file write.
	for _, link := range links {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := os.Symlink(filepath.FromSlash(link.target), link.name); err != nil {
			return err
		}
	}
	return nil
}

func sdkReadLink(item *zip.File, root string) (string, error) {
	invalid := fmt.Errorf("SDK 压缩包包含不安全的链接，%q", item.Name)
	if item.UncompressedSize64 > 4096 {
		return "", invalid
	}
	in, err := item.Open()
	if err != nil {
		return "", err
	}
	defer in.Close()
	data, err := io.ReadAll(io.LimitReader(in, 4097))
	if err != nil {
		return "", err
	}
	target := string(data)
	// Only leading parent components are allowed. A later ".." could follow
	// another link before walking up, invalidating a lexical containment test.
	if len(data) > 4096 || target == "" || path.IsAbs(target) || strings.ContainsAny(target, "\\:\x00") {
		return "", invalid
	}
	depth := strings.Count(path.Dir(item.Name), "/")
	named := false
	for _, piece := range strings.Split(target, "/") {
		switch piece {
		case "", ".":
		case "..":
			if named || depth == 0 {
				return "", invalid
			}
			depth--
		default:
			named = true
		}
	}
	if !named || !sdkLocal(path.Join(path.Dir(item.Name), target), root) {
		return "", invalid
	}
	return target, nil
}

func sdkExtractFile(ctx context.Context, item *zip.File, dest string, buf []byte) error {
	in, err := item.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	mode := os.FileMode(0644)
	if item.Mode()&0111 != 0 {
		mode = 0755
	}
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	n, err := io.CopyBuffer(out, sdkReader{ctx, io.LimitReader(in, int64(item.UncompressedSize64)+1)}, buf)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if n != int64(item.UncompressedSize64) {
		return io.ErrUnexpectedEOF
	}
	return closeErr
}
