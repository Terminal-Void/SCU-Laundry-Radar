package config

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
	"laundry/internal/domain"
)

type School struct {
	ID       string   `yaml:"id" json:"id"`
	Name     string   `yaml:"name" json:"name"`
	Campuses []Campus `yaml:"campuses" json:"campuses"`
}

type Campus struct {
	ID        string     `yaml:"id" json:"id"`
	Name      string     `yaml:"name" json:"name"`
	Buildings []Building `yaml:"buildings" json:"buildings"`
}

type Building struct {
	ID    string `yaml:"id" json:"id"`
	Name  string `yaml:"name" json:"name"`
	Rooms []Room `yaml:"rooms" json:"rooms"`
}

// Room is the smallest independently selectable area. Its sources need not
// share an operator, a point ID or the same upstream grouping convention.
type Room struct {
	ID      string    `yaml:"id" json:"id"`
	Name    string    `yaml:"name" json:"name"`
	Sources []Binding `yaml:"sources" json:"-"`
}

type Binding struct {
	Provider string `yaml:"provider"`
	Point    string `yaml:"point"`
	Group    string `yaml:"group"`
	Operator string `yaml:"operator"`
}

func (b Binding) OperatorName() string {
	if name := strings.TrimSpace(b.Operator); name != "" {
		return name
	}
	switch b.Provider {
	case "haile":
		return "海乐生活"
	case "mock":
		return "模拟数据"
	default:
		return b.Provider
	}
}

// SourceLabel is suitable for a school-wide badge only when unambiguous.
func (s School) SourceLabel() (string, bool) {
	var label string
	demo, mixed := false, false
	for _, campus := range s.Campuses {
		for _, building := range campus.Buildings {
			for _, room := range building.Rooms {
				for _, b := range room.Sources {
					operator := b.OperatorName()
					mixed = mixed || label != "" && label != operator
					demo = demo || b.Provider == "mock"
					label = operator
				}
			}
		}
	}
	if mixed || demo {
		return "", demo
	}
	return label, demo
}

var validID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

func Load(dir string) ([]School, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil || len(paths) == 0 {
		return nil, fmt.Errorf("no school configuration in %s", dir)
	}
	var schools []School
	seen := map[string]bool{}
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		var school School
		d := yaml.NewDecoder(f)
		d.KnownFields(true)
		err = d.Decode(&school)
		if err == nil && d.Decode(new(School)) != io.EOF {
			err = errors.New("expected one school per file")
		}
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if seen[school.ID] {
			return nil, fmt.Errorf("duplicate school: %s", school.ID)
		}
		if _, err := school.Sources(); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		seen[school.ID] = true
		schools = append(schools, school)
	}
	return schools, nil
}

// Sources validates the physical directory and schedules each upstream point once.
func (s School) Sources() ([]domain.Source, error) {
	var sources []domain.Source
	groups := make(map[domain.Source]map[string]bool)
	seen := map[string]bool{}
	check := func(kind, id, name string, children int) bool {
		key := kind + ":" + id
		if !validID.MatchString(id) || strings.TrimSpace(name) == "" || children == 0 || seen[key] {
			return false
		}
		seen[key] = true
		return true
	}
	if !check("school", s.ID, s.Name, len(s.Campuses)) {
		return nil, fmt.Errorf("invalid school %q", s.ID)
	}
	for _, c := range s.Campuses {
		if !check("campus", c.ID, c.Name, len(c.Buildings)) {
			return nil, fmt.Errorf("invalid campus %q", c.ID)
		}
		for _, b := range c.Buildings {
			if !check("building", b.ID, b.Name, len(b.Rooms)) {
				return nil, fmt.Errorf("invalid building %q", b.ID)
			}
			for _, r := range b.Rooms {
				if !check("room", r.ID, r.Name, len(r.Sources)) {
					return nil, fmt.Errorf("invalid room %q", r.ID)
				}
				for _, binding := range r.Sources {
					if !validID.MatchString(binding.Provider) || strings.TrimSpace(binding.Point) == "" {
						return nil, fmt.Errorf("invalid source in %s", r.ID)
					}
					source := domain.Source{School: s.ID, Provider: binding.Provider, Point: binding.Point}
					if groups[source] == nil {
						groups[source] = map[string]bool{}
						sources = append(sources, source)
					}
					g := groups[source]
					if g[""] || g[binding.Group] || (binding.Group == "" && len(g) > 0) {
						return nil, fmt.Errorf("overlapping bindings in %s", r.ID)
					}
					g[binding.Group] = true
				}
			}
		}
	}
	return sources, nil
}
