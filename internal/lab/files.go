package lab

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"path"
	"strings"
)

const maxLinks = 8

// linkTarget resolves a symbolic link found at p.
func linkTarget(p, link string) string {
	if path.IsAbs(link) {
		return path.Clean(link)
	}
	return path.Join(path.Dir(p), link)
}

// reroot renames the entries of a "docker cp" archive, which are
// relative to p's parent, so that they are relative to "/".
func reroot(w io.Writer, r io.Reader, p string) (link string, err error) {
	parent := strings.TrimPrefix(path.Dir(p), "/")
	in, out := tar.NewReader(r), tar.NewWriter(w)
	for first := true; ; first = false {
		h, err := in.Next()
		if err == io.EOF {
			return link, out.Close()
		}
		if err != nil {
			return "", err
		}
		if first && h.Typeflag == tar.TypeSymlink {
			link = h.Linkname
		}
		h.Name = path.Join(parent, h.Name)
		if h.Typeflag == tar.TypeDir {
			h.Name += "/"
		}
		if h.Typeflag == tar.TypeLink {
			h.Linkname = path.Join(parent, h.Linkname)
		}
		if err := out.WriteHeader(h); err != nil {
			return "", err
		}
		if _, err := io.Copy(out, in); err != nil {
			return "", err
		}
	}
}

// copyPath copies p between containers, following symbolic links so
// that the thing a link points to arrives too.
func copyPath(ctx context.Context, from, to, p string, depth int) error {
	if depth > maxLinks {
		return fmt.Errorf("too many links at %s", p)
	}
	data, err := docker(ctx, nil, "cp", from+":"+p, "-")
	if err != nil {
		return err
	}
	var fixed bytes.Buffer
	link, err := reroot(&fixed, bytes.NewReader(data), p)
	if err != nil {
		return err
	}
	if _, err := docker(ctx, &fixed, "cp", "-", to+":/"); err != nil {
		return err
	}
	if link == "" {
		return nil
	}
	return copyPath(ctx, from, to, linkTarget(p, link), depth+1)
}

// hashPath returns a digest of the regular file behind p. ok is false
// when p is missing or is not a file.
func hashPath(ctx context.Context, id, p string) (sum [32]byte, ok bool) {
	for range maxLinks {
		data, err := docker(ctx, nil, "cp", id+":"+p, "-")
		if err != nil {
			return sum, false
		}
		in := tar.NewReader(bytes.NewReader(data))
		h, err := in.Next()
		if err != nil {
			return sum, false
		}
		switch h.Typeflag {
		case tar.TypeSymlink:
			p = linkTarget(p, h.Linkname)
		case tar.TypeReg:
			body, err := io.ReadAll(in)
			if err != nil {
				return sum, false
			}
			return sha256.Sum256(body), true
		default:
			return sum, false
		}
	}
	return sum, false
}
