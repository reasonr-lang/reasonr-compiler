package model

import (
	"strconv"
	"strings"
)

// File is a file value (plan 0028): the file's identifier in the files
// store, its media type, size and name. At run time it is a string
// id|media|size|name.
type File struct {
	ID    string
	Media string
	Size  int64
	Name  string
}

// FileSigned separates a file's id from the signature of the link it was
// shown with (id~signature): a client passes a shown file back that way,
// and the engine checks the signature and keeps the id (plan 0028).
const FileSigned = "~"

// FileValue is the string of a file value.
func FileValue(id, media string, size int64, name string) string {
	return id + "|" + media + "|" + strconv.FormatInt(size, 10) + "|" + name
}

// ParseFile reads the string of a file value.
func ParseFile(s string) (File, bool) {
	parts := strings.SplitN(s, "|", 4)
	if len(parts) != 4 || parts[0] == "" {
		return File{}, false
	}
	size, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || size < 0 {
		return File{}, false
	}
	return File{ID: parts[0], Media: parts[1], Size: size, Name: parts[3]}, true
}

// FileLimit is @file(kind: image, max: 10MB) of a field or a parameter
// (plan 0049): the kind of its media type and its largest size. The upload
// endpoint checks it when the upload names the parameter (?for=…), and the
// command checks the stored file's value.
type FileLimit struct {
	Kind string `json:"kind,omitempty"` // image, pdf; "" or any — any media type
	Max  int64  `json:"max,omitempty"`  // bytes; 0 — the engine's own limit
}

// Allows reports whether a file of the media type and size is within the limits.
func (l *FileLimit) Allows(media string, size int64) bool {
	if l == nil {
		return true
	}
	return (l.Max <= 0 || size <= l.Max) && l.Media(media)
}

// Media reports whether a media type is of the kind.
func (l *FileLimit) Media(media string) bool {
	if l == nil {
		return true
	}
	media, _, _ = strings.Cut(strings.ToLower(strings.TrimSpace(media)), ";")
	switch l.Kind {
	case "image":
		return strings.HasPrefix(media, "image/")
	case "pdf":
		return media == "application/pdf"
	}
	return true
}

// ParseSize reads a size literal: 512KB, 10MB, 1GB (binary units).
func ParseSize(s string) (int64, bool) {
	for _, u := range []struct {
		suffix string
		mul    int64
	}{{"KB", 1 << 10}, {"MB", 1 << 20}, {"GB", 1 << 30}} {
		if n, ok := strings.CutSuffix(s, u.suffix); ok {
			v, err := strconv.ParseInt(strings.ReplaceAll(n, "_", ""), 10, 64)
			return v * u.mul, err == nil && v > 0 && v <= (1<<62)/u.mul
		}
	}
	return 0, false
}

// FileLimitOf is the limits of a file field or parameter named by path:
// Type.field or Type.Method.param, the type by its full name
// (Context.Type). ok is false when the path names no file; a file without
// @file has nil limits.
func (s *Schema) FileLimitOf(path string) (l *FileLimit, ok bool) {
	of := func(f *FieldInfo) (*FileLimit, bool) {
		t := &f.Type
		for t.Elem != nil && (t.Kind == KindList || t.Kind == KindSet) {
			t = t.Elem
		}
		return t.File, t.Format == FormatFile
	}
	i := strings.LastIndexByte(path, '.')
	if i < 0 {
		return nil, false
	}
	owner, name := path[:i], path[i+1:]
	if ti := s.Lookup(owner); ti != nil {
		if f := ti.Field(name); f != nil {
			return of(f)
		}
	}
	j := strings.LastIndexByte(owner, '.')
	if j < 0 {
		return nil, false
	}
	if ti := s.Lookup(owner[:j]); ti != nil {
		if mi := ti.Method(owner[j+1:]); mi != nil {
			for k := range mi.Params {
				if mi.Params[k].Name == name {
					return of(&mi.Params[k])
				}
			}
		}
	}
	return nil, false
}
