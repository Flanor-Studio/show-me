package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
)

const portableLimit = 16 * 1024 * 1024

type asset struct {
	Path  string `json:"path"`
	Hash  string `json:"sha256"`
	Bytes int64  `json:"bytes"`
	MIME  string `json:"mime"`
}

type reportStats struct {
	Verdict          string `json:"verdict"`
	FilesChanged     int    `json:"filesChanged"`
	Additions        int    `json:"additions"`
	Deletions        int    `json:"deletions"`
	UntrackedCount   int    `json:"untrackedCount"`
	ChecksPassed     int    `json:"checksPassed"`
	ChecksFailed     int    `json:"checksFailed"`
	ChecksSkipped    int    `json:"checksSkipped"`
	ChecksCollected  int    `json:"checksCollected"`
	MetricsImproved  int    `json:"metricsImproved"`
	MetricsRegressed int    `json:"metricsRegressed"`
}

func (s reportStats) CheckTotal() int {
	return s.ChecksPassed + s.ChecksFailed + s.ChecksSkipped
}

type metadata struct {
	Title           string      `json:"title"`
	Summary         string      `json:"summary,omitempty"`
	CreatedAt       string      `json:"createdAt"`
	RendererVersion string      `json:"rendererVersion"`
	Git             *gitInfo    `json:"git"`
	Session         object      `json:"session,omitzero"`
	Stats           reportStats `json:"stats"`
	Assets          []asset     `json:"assets"`
}

type report struct {
	metadata
	Sources  object
	Template string
	Base     string
	Sections []*section
}

type section struct {
	Spec      object
	Kind      string
	Media     []mediaSide
	Diagrams  []diagramSide
	Diff      diffData
	Nodes     []*treeNode
	Truncated bool
	Worktrees [][]string
	Checks    []checkView
}

type mediaSide struct {
	Label, Asset, Note, CapturedAt string
	Dimensions                     *dimensions
}

type diagramSide struct {
	Label, Format, Source, Note string
	Path                        string
	SVG                         template.HTML
}

type checkView struct {
	Spec  object
	Asset string
}

type patchView struct {
	Text  string
	Large bool
	Hunks int
	Views []template.HTML
}

var mimeByKind = map[string]map[string]string{
	"image": {
		".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
		".webp": "image/webp", ".avif": "image/avif",
	},
	"video": {".mp4": "video/mp4", ".webm": "video/webm", ".ogv": "video/ogg"},
	"audio": {
		".mp3": "audio/mpeg", ".wav": "audio/wav", ".ogg": "audio/ogg", ".oga": "audio/ogg",
		".m4a": "audio/mp4", ".flac": "audio/flac",
	},
}

var slugRuns = regexp.MustCompile(`[^a-z0-9]+`)

type reportOutput struct {
	Path         string
	PortablePath string
	Title        string
	Verdict      string
	Sections     int
	Assets       int
	FilesChanged int
	Additions    int
	Deletions    int
}

func collectReport(data any, input string, source []byte, cwd string, portable bool, progress func(string)) (reportOutput, error) {
	var empty reportOutput
	step := func(msg string) {
		if progress != nil {
			progress(msg)
		}
	}
	step("Validating manifest…")
	manifest, err := parseManifest(data)
	if err != nil {
		return empty, err
	}
	created := time.Now().UTC().Format(timestampLayout)
	title := manifest.text("title")
	slug := slugRuns.ReplaceAllString(strings.ToLower(title), "-")
	slug = strings.Trim(slug[:min(len(slug), 56)], "-")
	if slug == "" {
		slug = "report"
	}
	root := filepath.Join(cwd, ".showme")
	reports := filepath.Join(root, "reports")
	if err := os.MkdirAll(reports, 0755); err != nil {
		return empty, err
	}
	prefix := created[:10] + "-" + slug + "-"
	stage, err := os.MkdirTemp(root, ".stage-"+prefix)
	if err != nil {
		return empty, err
	}
	defer os.RemoveAll(stage)
	if err := os.Mkdir(filepath.Join(stage, "assets"), 0755); err != nil {
		return empty, err
	}

	result := report{
		Sources:  manifest.obj("sources"),
		Template: manifest.text("template"),
		metadata: metadata{
			Title: title, Summary: manifest.text("summary"), CreatedAt: created,
			RendererVersion: version, Git: gitContext(cwd), Session: manifest.obj("session"), Assets: []asset{},
		},
	}
	store := evidenceStore{directory: stage, portable: portable, assets: &result.Assets}
	var graphics reportGraphics
	defer graphics.Close()
	result.Base = cwd
	if input != "" {
		result.Base = filepath.Dir(input)
	}
	sectionSpecs := manifest.list("sections")
	for i, spec := range sectionSpecs {
		obj := spec.(object)
		step(fmt.Sprintf("Collecting evidence (%d/%d): %s…", i+1, len(sectionSpecs), obj.text("type")))
		section, err := resolveSection(obj, result.Base, cwd, result.Git, &store, &graphics)
		if err != nil {
			return empty, err
		}
		result.Sections = append(result.Sections, section)
	}
	result.Stats = computeStats(result)

	manifestName := "manifest.yaml"
	if strings.EqualFold(filepath.Ext(input), ".json") {
		manifestName = "manifest.json"
	}
	if input == "" {
		source, err = marshal(manifest)
		if err != nil {
			return empty, err
		}
	}
	meta, err := marshal(result.metadata)
	if err != nil {
		return empty, err
	}
	if err := os.WriteFile(filepath.Join(stage, manifestName), source, 0644); err != nil {
		return empty, err
	}
	if err := os.WriteFile(filepath.Join(stage, "metadata.json"), meta, 0644); err != nil {
		return empty, err
	}
	step("Rendering HTML report…")
	if err := renderReport(result, stage, "index.html", false); err != nil {
		return empty, err
	}
	if portable {
		step("Writing portable bundle…")
		if err := renderReport(result, stage, "portable.html", true); err != nil {
			return empty, err
		}
	}

	directory := filepath.Join(reports, strings.TrimPrefix(filepath.Base(stage), ".stage-"))
	step("Publishing report and refreshing hub…")
	err = locked(filepath.Join(root, ".publish.lock"), func() error {
		if _, err := os.Lstat(directory); !errors.Is(err, os.ErrNotExist) {
			if err == nil {
				return fmt.Errorf("report directory already exists: %s", directory)
			}
			return err
		}
		if err := os.Rename(stage, directory); err != nil {
			return err
		}
		if _, err := refreshHub(root); err != nil {
			return errors.Join(err, os.RemoveAll(directory))
		}
		return nil
	})
	if err != nil {
		return empty, err
	}
	out := reportOutput{
		Path:         filepath.Join(directory, "index.html"),
		Title:        result.Title,
		Verdict:      result.Stats.Verdict,
		Sections:     len(result.Sections),
		Assets:       len(result.Assets),
		FilesChanged: result.Stats.FilesChanged,
		Additions:    result.Stats.Additions,
		Deletions:    result.Stats.Deletions,
	}
	if portable {
		out.PortablePath = filepath.Join(directory, "portable.html")
	}
	return out, nil
}

type evidenceStore struct {
	directory string
	portable  bool
	bytes     int64
	assets    *[]asset
	media     map[string]string
}

func (e *evidenceStore) save(extension, mime string, source io.Reader) (string, error) {
	name := fmt.Sprintf("assets/%d%s", len(*e.assets)+1, extension)
	dest, err := os.Create(filepath.Join(e.directory, filepath.FromSlash(name)))
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	if e.portable {
		source = io.LimitReader(source, portableLimit-e.bytes+1)
	}
	size, err := io.Copy(io.MultiWriter(dest, hash), source)
	closeErr := dest.Close()
	if err := errors.Join(err, closeErr); err != nil {
		return "", err
	}
	e.bytes += size
	if e.portable && e.bytes > portableLimit {
		return "", errors.New("Portable export is limited to 16 MiB of evidence")
	}
	*e.assets = append(*e.assets, asset{name, fmt.Sprintf("%x", hash.Sum(nil)), size, mime})
	return name, nil
}

func regularFile(path, kind, ref string) (*os.File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("Expected a regular %s file: %s", kind, ref)
	}
	return os.Open(path)
}

func (e *evidenceStore) saveFile(path, kind, ref, ext, mime string) (string, error) {
	file, err := regularFile(path, kind, ref)
	if err != nil {
		return "", err
	}
	defer file.Close()
	return e.save(ext, mime, file)
}

func resolveSection(spec object, base, cwd string, git *gitInfo, store *evidenceStore, graphics *reportGraphics) (*section, error) {
	s := &section{Spec: spec, Kind: spec.text("type")}
	var err error
	switch s.Kind {
	case "image-compare", "video-compare", "audio-compare":
		kind := strings.TrimSuffix(s.Kind, "-compare")
		for _, name := range []string{"before", "after"} {
			side := mediaSide{Label: capitalize(name), Note: spec.text(name + "Note"), CapturedAt: spec.text(name + "CapturedAt")}
			if ref := spec.text(name); ref != "" {
				path := resolve(base, ref)
				extension := strings.ToLower(filepath.Ext(path))
				mime := mimeByKind[kind][extension]
				if mime == "" {
					return nil, fmt.Errorf("Unsupported %s format: %s", kind, ref)
				}
				// The same local media file shares the first evidence slot across sections.
				if store.media == nil {
					store.media = make(map[string]string)
				}
				side.Asset = store.media[path]
				if side.Asset == "" {
					side.Asset, err = store.saveFile(path, "media", ref, extension, mime)
					if err != nil {
						return nil, err
					}
					store.media[path] = side.Asset
				}
				if kind == "image" {
					side.Dimensions = probeImage(filepath.Join(store.directory, filepath.FromSlash(side.Asset)))
				}
			}
			s.Media = append(s.Media, side)
		}
	case "diagram", "diagram-compare":
		sides := []object{spec}
		labels := []string{""}
		if s.Kind == "diagram-compare" {
			sides, labels = []object{spec.obj("before"), spec.obj("after")}, []string{"Before", "After"}
		}
		for i, input := range sides {
			side := diagramSide{Label: labels[i], Format: input.text("format"), Note: input.text("note"), Source: input.text("code")}
			if side.Format != "" && side.Source == "" {
				ref := input.text("path")
				side.Path = resolve(base, ref)
				file, err := regularFile(side.Path, "diagram", ref)
				if err != nil {
					return nil, err
				}
				content, err := io.ReadAll(file)
				file.Close()
				if err != nil {
					return nil, err
				}
				side.Source = strings.ToValidUTF8(string(content), "�")
			}
			if side.Format != "" && (s.Kind == "diagram" || side.Source != "") {
				side.SVG, err = graphics.diagram(side.Format, side.Source)
				if err != nil {
					return nil, err
				}
			}
			s.Diagrams = append(s.Diagrams, side)
		}
	case "git-diff":
		s.Diff, err = gitDiff(git, spec.text("base"), spec.boolean("includeUntracked"), spec.boolean("includeUntrackedPatches"))
		if err != nil {
			return nil, err
		}
		for _, group := range s.Diff.Groups {
			for i := range group.Files {
				file := &group.Files[i]
				if file.Patch == "" {
					continue
				}
				file.Asset, err = store.save(".patch", "text/plain;charset=utf-8", strings.NewReader(file.Patch))
				if err != nil {
					return nil, err
				}
				file.View, err = graphics.patch(file.Patch)
				if err != nil {
					return nil, err
				}
				file.Patch = ""
			}
		}
	case "file-tree":
		s.Nodes, s.Truncated, err = fileTree(resolve(base, spec.text("path")), int(spec.number("depth")))
	case "worktrees":
		s.Worktrees, err = worktrees(cwd)
	case "test-results":
		var items []any
		if ref := spec.text("checksFile"); ref != "" {
			source, err := os.ReadFile(resolve(base, ref))
			if err != nil {
				return nil, err
			}
			items, err = parseChecks(source)
			if err != nil {
				return nil, err
			}
		}
		for _, item := range append(items, spec.list("items")...) {
			view := checkView{Spec: item.(object)}
			if ref := view.Spec.text("logFile"); ref != "" {
				view.Asset, err = store.saveFile(resolve(base, ref), "log", ref, ".log", "text/plain;charset=utf-8")
			} else if output := view.Spec.text("output"); len(output) > 2048 && len(utf16.Encode([]rune(output))) > 2048 {
				view.Asset, err = store.save(".log", "text/plain;charset=utf-8", strings.NewReader(output))
			}
			if err != nil {
				return nil, err
			}
			s.Checks = append(s.Checks, view)
		}
	}
	return s, err
}

func computeStats(r report) reportStats {
	s := reportStats{Verdict: r.Session.text("verdict")}
	for _, section := range r.Sections {
		switch section.Kind {
		case "git-diff":
			s.UntrackedCount += len(section.Diff.Untracked)
			for _, group := range section.Diff.Groups {
				s.FilesChanged += len(group.Files)
				for _, file := range group.Files {
					s.Additions += file.Additions
					s.Deletions += file.Deletions
				}
			}
		case "test-results":
			for _, item := range section.Checks {
				switch item.Spec.text("status") {
				case "passed":
					s.ChecksPassed++
				case "failed":
					s.ChecksFailed++
				default:
					s.ChecksSkipped++
				}
				if item.Spec.text("source") == "collected" {
					s.ChecksCollected++
				}
			}
		case "metrics":
			for _, raw := range section.Spec.list("items") {
				item := raw.(object)
				delta := item.number("after") - item.number("before")
				better := item.text("better")
				if delta == 0 || better == "neutral" {
					continue
				}
				if delta < 0 && better == "lower" || delta > 0 && better == "higher" {
					s.MetricsImproved++
				} else {
					s.MetricsRegressed++
				}
			}
		}
	}
	if s.ChecksFailed > 0 {
		s.Verdict = "failed"
	} else if s.Verdict == "" {
		s.Verdict = "unverified"
		if s.ChecksPassed > 0 {
			s.Verdict = "verified"
			if s.ChecksSkipped > 0 {
				s.Verdict = "partial"
			}
		}
	}
	return s
}
