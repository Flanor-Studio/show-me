package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type hubEntry struct {
	metadata
	Link, Branch, Search string
	path                 string
}

func rebuildHub(root string) (string, int, error) {
	var count int
	err := locked(filepath.Join(root, ".publish.lock"), func() error {
		var err error
		count, err = refreshHub(root)
		return err
	})
	return filepath.Join(root, "index.html"), count, err
}

func loadReportEntries(root string) ([]hubEntry, error) {
	dir := filepath.Join(root, "reports")
	dirs, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var entries []hubEntry
	for _, item := range dirs {
		if !item.IsDir() {
			continue
		}
		path := filepath.Join(dir, item.Name())
		if _, err := os.Stat(filepath.Join(path, "index.html")); err != nil {
			continue
		}
		content, err := os.ReadFile(filepath.Join(path, "metadata.json"))
		if err != nil {
			continue
		}
		entry := hubEntry{path: filepath.Join(path, "index.html")}
		if err := json.Unmarshal(content, &entry.metadata); err != nil {
			continue
		}
		href := url.URL{Path: "reports/" + item.Name() + "/index.html"}
		entry.Link = href.String()
		if entry.Title == "" {
			entry.Title = item.Name()
		}
		if entry.Stats.Verdict == "" {
			entry.Stats.Verdict = "unverified"
		}
		if entry.Git != nil && entry.Git.Branch != nil {
			entry.Branch = *entry.Git.Branch
		}
		entry.Search = strings.ToLower(strings.Join(nonempty(entry.Title, entry.Summary, entry.Branch, entry.Stats.Verdict, entry.CreatedAt), " "))
		entries = append(entries, entry)
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].CreatedAt > entries[j].CreatedAt })
	return entries, nil
}

func refreshHub(root string) (int, error) {
	entries, err := loadReportEntries(root)
	if err != nil {
		return 0, err
	}
	body, err := renderTemplate("hub", struct {
		Entries []hubEntry
		Version string
	}{entries, version})
	if err != nil {
		return 0, err
	}
	html, err := documentHTML("Session Reports", "index.html", body)
	if err != nil {
		return 0, err
	}
	return len(entries), replaceFile(filepath.Join(root, "index.html"), html)
}
