// Package store keeps marble runs and owned material in a directory.
//
// gravi uses an SQLite database (~/.gravi.db). knikkerbaan stores the
// original notation files instead, so nothing is lost and runs stay readable:
//
//	<dir>/runs/<id>.txt          one marble run per file
//	<dir>/material/<owner>.txt   owned material per person
//	<dir>/main                   name of the main user
package store

import (
	"crypto/md5"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/knikkerbaan/inventory"
	"github.com/robinvdvleuten/knikkerbaan/notation"
)

// Store is a directory with runs and material.
type Store struct{ Dir string }

// DefaultDir returns $KNIKKERBAAN_HOME, or ~/.local/share/knikkerbaan.
func DefaultDir() string {
	if d := os.Getenv("KNIKKERBAAN_HOME"); d != "" {
		return d
	}
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "knikkerbaan")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".knikkerbaan"
	}
	return filepath.Join(home, ".local", "share", "knikkerbaan")
}

// Open returns the store in dir, creating it when needed.
func Open(dir string) (*Store, error) {
	for _, sub := range []string{"runs", "material"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{Dir: dir}, nil
}

// Entry is a stored run.
type Entry struct {
	ID      int
	Path    string
	Content string
	Result  *notation.Result
}

// Run returns the parsed run (nil when it has no valid data).
func (e *Entry) Run() *notation.Run { return e.Result.Run }

var reRunFile = regexp.MustCompile(`^(\d+)\.txt$`)

// Runs returns all stored runs ordered by id.
func (s *Store) Runs() ([]*Entry, error) {
	files, err := os.ReadDir(filepath.Join(s.Dir, "runs"))
	if err != nil {
		return nil, err
	}
	var out []*Entry
	for _, f := range files {
		m := reRunFile.FindStringSubmatch(f.Name())
		if m == nil {
			continue
		}
		id, _ := strconv.Atoi(m[1])
		e, err := s.load(id)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *Store) path(id int) string {
	return filepath.Join(s.Dir, "runs", fmt.Sprintf("%d.txt", id))
}

func (s *Store) load(id int) (*Entry, error) {
	p := s.path(id)
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	return &Entry{ID: id, Path: p, Content: string(b), Result: notation.Parse(string(b), p)}, nil
}

// ErrNotFound is returned for an unknown run id.
var ErrNotFound = errors.New("no run with that id")

// Get returns the run with the given id.
func (s *Store) Get(id int) (*Entry, error) {
	e, err := s.load(id)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %d", ErrNotFound, id)
	}
	return e, err
}

// Digest identifies a run by its header like gravi (name, date, author, source).
func Digest(r *notation.Run) string {
	fields := map[string]string{"name": r.Name, "date": r.Date, "author": r.Author, "source": r.Source}
	keys := []string{"author", "date", "name", "source"}
	str := ""
	for _, k := range keys {
		str += fields[k]
	}
	sum := md5.Sum([]byte(str))
	return strings.TrimRight(base64.StdEncoding.EncodeToString(sum[:]), "=")
}

// Find returns the stored run with the same header, or nil.
func (s *Store) Find(r *notation.Run) (*Entry, error) {
	all, err := s.Runs()
	if err != nil {
		return nil, err
	}
	d := Digest(r)
	for _, e := range all {
		if e.Run() != nil && Digest(e.Run()) == d {
			return e, nil
		}
	}
	return nil, nil
}

// Save stores a run. With replace an existing run with the same header is
// overwritten, otherwise a new id is used. It returns the id.
func (s *Store) Save(content string, r *notation.Run, replace bool) (int, error) {
	if replace && r != nil {
		e, err := s.Find(r)
		if err != nil {
			return 0, err
		}
		if e != nil {
			return e.ID, os.WriteFile(e.Path, []byte(content), 0o644)
		}
	}
	all, err := s.Runs()
	if err != nil {
		return 0, err
	}
	id := 1
	if len(all) > 0 {
		id = all[len(all)-1].ID + 1
	}
	return id, os.WriteFile(s.path(id), []byte(content), 0o644)
}

// Delete removes a run.
func (s *Store) Delete(id int) error {
	err := os.Remove(s.path(id))
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %d", ErrNotFound, id)
	}
	return err
}

var reSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	s = strings.Trim(reSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if s == "" {
		s = "self"
	}
	return s
}

// SaveMaterial stores the material of one owner. If it is marked as main
// user (or it is the first owner) it becomes the main user.
func (s *Store) SaveMaterial(m *inventory.Material) error {
	owners, err := s.Owners()
	if err != nil {
		return err
	}
	p := filepath.Join(s.Dir, "material", slug(m.Owner)+".txt")
	if err := os.WriteFile(p, []byte(m.Format()), 0o644); err != nil {
		return err
	}
	if m.Main || len(owners) == 0 {
		return os.WriteFile(filepath.Join(s.Dir, "main"), []byte(m.Owner+"\n"), 0o644)
	}
	return nil
}

// Owners returns the names of people with registered material.
func (s *Store) Owners() ([]string, error) {
	files, err := filepath.Glob(filepath.Join(s.Dir, "material", "*.txt"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		m, _ := inventory.ParseMaterial(string(b))
		out = append(out, m.Owner)
	}
	sort.Strings(out)
	return out, nil
}

// Material returns the material of an owner; an empty owner means the main
// user. Without registered material one Starter Set is assumed.
func (s *Store) Material(owner string) (*inventory.Material, error) {
	if owner == "" {
		b, err := os.ReadFile(filepath.Join(s.Dir, "main"))
		if err != nil {
			return inventory.StarterSet(), nil
		}
		owner = strings.TrimSpace(string(b))
	}
	owners, err := s.Owners()
	if err != nil {
		return nil, err
	}
	var match []string
	for _, o := range owners {
		if strings.EqualFold(o, owner) {
			match = []string{o}
			break
		}
		if strings.Contains(strings.ToLower(o), strings.ToLower(owner)) {
			match = append(match, o)
		}
	}
	if len(match) == 0 {
		return nil, fmt.Errorf("no material registered for %q", owner)
	}
	if len(match) > 1 {
		return nil, fmt.Errorf("ambiguous owner %q: %s", owner, strings.Join(match, ", "))
	}
	b, err := os.ReadFile(filepath.Join(s.Dir, "material", slug(match[0])+".txt"))
	if err != nil {
		return nil, err
	}
	m, _ := inventory.ParseMaterial(string(b))
	return m, nil
}
