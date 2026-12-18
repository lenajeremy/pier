// Package bundle packs a folder for pier deploy and unpacks it on the
// server: a gzipped tar of regular files and folders, nothing else. A GitHub
// source archive may also hold links that stay inside the repository.
package bundle

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// Limits on what an upload may unpack to.
const (
	MaxFiles = 50_000
	MaxBytes = 2 << 30 // 2 GB unpacked
)

// skip is always left out of an upload: version control, installed
// dependencies (the build installs its own), and Pier's own link file.
var skip = map[string]bool{".git": true, "node_modules": true, ".pier": true, ".DS_Store": true}

// Files lists what to upload from dir, as slash-separated relative paths.
// In a git checkout it's every file git would keep (tracked, or new and not
// ignored); elsewhere it's every file, minus the skip list.
func Files(dir string) ([]string, error) {
	if out, err := exec.Command("git", "-C", dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output(); err == nil {
		var files []string
		for _, f := range strings.Split(string(out), "\x00") {
			if f == "" || skipped(f) {
				continue
			}
			if fi, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(f))); err == nil && fi.Mode().IsRegular() {
				files = append(files, f)
			}
		}
		return files, nil
	}
	var files []string
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if rel == "." {
			return nil
		}
		if skip[e.Name()] || isEnvFile(e.Name()) {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if e.Type().IsRegular() {
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return files, err
}

func skipped(rel string) bool {
	for _, part := range strings.Split(rel, "/") {
		if skip[part] || isEnvFile(part) {
			return true
		}
	}
	return false
}

func isEnvFile(name string) bool {
	return name == ".env" || (strings.HasPrefix(name, ".env.") && name != ".env.example")
}

// Pack writes files from dir to w as a gzipped tar, and returns how many
// bytes they hold.
func Pack(w io.Writer, dir string, files []string) (int64, error) {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	var total int64
	for _, f := range files {
		p := filepath.Join(dir, filepath.FromSlash(f))
		fi, err := os.Stat(p)
		if err != nil {
			return total, err
		}
		h := &tar.Header{Name: f, Mode: int64(fi.Mode().Perm()), Size: fi.Size(), ModTime: fi.ModTime(), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(h); err != nil {
			return total, err
		}
		src, err := os.Open(p)
		if err != nil {
			return total, err
		}
		n, err := io.Copy(tw, src)
		src.Close()
		if err != nil {
			return total, err
		}
		total += n
	}
	if err := tw.Close(); err != nil {
		return total, err
	}
	return total, gz.Close()
}

// ErrUnsafe means an upload tried to write outside its folder, or held
// something other than files, folders and links that stay inside it.
var ErrUnsafe = errors.New("the upload holds a path Pier won't unpack")

// Untar unpacks a gzipped tar from archive into dir. Only regular files and
// folders are written, every path must stay inside dir, and the totals are
// capped, so an upload can't reach the rest of the server.
func Untar(archive, dir string) error { return unpack(archive, dir, false) }

// UntarGitHub removes the enclosing directory in a GitHub source archive.
// It also recreates the repository's symbolic links, as a git push does, when
// their targets are relative and stay inside dir.
func UntarGitHub(archive, dir string) error { return unpack(archive, dir, true) }

func unpack(archive, dir string, github bool) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("not a gzipped tar: %w", err)
	}
	// Every write goes through root, which refuses to follow a link out of
	// dir, so a chain of links can't carry a later entry outside it.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	tr := tar.NewReader(gz)
	var prefix string
	var links []string
	var files int
	var total int64
	// The service's umask keeps its files from other users, but an image is
	// built with the modes these have, and its process may be another user.
	made := map[string]bool{}
	mkdir := func(target string) error {
		if err := root.MkdirAll(target, 0o755); err != nil {
			return err
		}
		for d := target; d != "." && !made[d]; d = filepath.Dir(d) {
			if err := root.Chmod(d, 0o755); err != nil {
				return err
			}
			made[d] = true
		}
		return nil
	}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return checkLinks(root, links)
		}
		if err != nil {
			return err
		}
		// GitHub puts the commit ID in a global PAX metadata header before
		// the enclosing directory. It does not represent a filesystem entry.
		if github && h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		name := path.Clean("/" + h.Name)[1:] // rooted clean drops any ..
		if name == "" || name != strings.TrimPrefix(path.Clean(h.Name), "./") {
			return fmt.Errorf("%w: %s", ErrUnsafe, h.Name)
		}
		if github {
			top, rest, _ := strings.Cut(name, "/")
			if prefix == "" {
				prefix = top
			}
			if top != prefix {
				return ErrUnsafe
			}
			if rest == "" {
				if h.Typeflag != tar.TypeDir {
					return ErrUnsafe
				}
				continue
			}
			name = rest
		}
		target := filepath.FromSlash(name)
		switch {
		case h.Typeflag == tar.TypeDir:
			if err := mkdir(target); err != nil {
				return err
			}
		case h.Typeflag == tar.TypeReg:
			if files++; files > MaxFiles {
				return fmt.Errorf("the upload has more than %d files", MaxFiles)
			}
			if total += h.Size; total > MaxBytes {
				return fmt.Errorf("the upload unpacks to more than %d GB", MaxBytes>>30)
			}
			if err := mkdir(filepath.Dir(target)); err != nil {
				return err
			}
			mode := fs.FileMode(h.Mode)&0o755 | 0o644
			out, err := root.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			_, err = io.CopyN(out, tr, h.Size)
			if cerr := out.Chmod(mode); err == nil {
				err = cerr
			}
			out.Close()
			if err != nil {
				return err
			}
		case h.Typeflag == tar.TypeSymlink && github:
			if files++; files > MaxFiles {
				return fmt.Errorf("the upload has more than %d files", MaxFiles)
			}
			if !linkInside(name, h.Linkname) {
				return fmt.Errorf("%w: %s links outside the repository", ErrUnsafe, h.Name)
			}
			if err := mkdir(filepath.Dir(target)); err != nil {
				return err
			}
			if err := root.Symlink(filepath.FromSlash(h.Linkname), target); err != nil {
				return err
			}
			links = append(links, target)
		default:
			return fmt.Errorf("%w: %s is a link or device", ErrUnsafe, h.Name)
		}
	}
}

// linkInside reports whether a link at name, with a relative target, points
// at a path inside the tree. An absolute target would mean something else on
// the server than it did in the repository.
func linkInside(name, target string) bool {
	if target == "" || path.IsAbs(target) || filepath.IsAbs(target) {
		return false
	}
	to := path.Join(path.Dir(name), target)
	return to != ".." && !strings.HasPrefix(to, "../")
}

// checkLinks follows every link once the tree is whole. Reading a target as
// text misses a link that leaves the tree through another link, or leads
// back to itself; root does not. A link to a file the repository doesn't
// hold is left for the build to report, as it is for a git push.
func checkLinks(root *os.Root, links []string) error {
	for _, link := range links {
		if _, err := root.Stat(link); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: the link %s can't be followed inside the repository", ErrUnsafe, filepath.ToSlash(link))
		}
	}
	return nil
}
