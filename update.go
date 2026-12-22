package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	goversion "go/version"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const updateSizeLimit = 64 << 20

var stableReleaseTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func updateCommand(current string) error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	const repo = "Flanor-Studio/show-me"
	client := &http.Client{Timeout: 2 * time.Minute}
	sp := ui.StartSpinner("Checking for latest showme release…")
	message, err := updateReleaseWithProgress(client, "https://api.github.com/repos/"+repo+"/releases/latest",
		"https://github.com/"+repo+"/releases/download", path, current, sp.Update)
	if err != nil {
		sp.Fail("Update failed", err.Error())
		return err
	}
	sp.Done(message, "")
	if !ui.showLogs() {
		fmt.Fprintln(ui.out, message)
	}
	// Run the executable on disk so the skills come from the installed release.
	argv := []string{"__refresh-skills"}
	if ui.quiet {
		argv = append(argv, "--quiet")
	}
	refresh := exec.Command(path, argv...)
	refresh.Stderr = ui.errOut
	if err := refresh.Run(); err != nil {
		return fmt.Errorf("could not refresh all installed show-me skills: %w", err)
	}
	return nil
}

func updateRelease(client *http.Client, latestURL, downloadURL, path, current string) (string, error) {
	return updateReleaseWithProgress(client, latestURL, downloadURL, path, current, nil)
}

func updateReleaseWithProgress(client *http.Client, latestURL, downloadURL, path, current string, progress func(string)) (string, error) {
	step := func(msg string) {
		if progress != nil {
			progress(msg)
		}
	}
	arch := runtime.GOARCH
	switch arch {
	case "amd64":
		arch = "x64"
	case "arm64":
	default:
		return "", fmt.Errorf("no release for %s/%s", runtime.GOOS, arch)
	}
	name, extension := "showme", ".tar.gz"
	if runtime.GOOS == "windows" {
		name, extension = "showme.exe", ".zip"
	}
	asset := "showme-" + runtime.GOOS + "-" + arch + extension

	step("Fetching latest release metadata…")
	data, err := fetchUpdate(client, latestURL, 1<<20)
	if err != nil {
		return "", err
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := json.Unmarshal(data, &release); err != nil {
		return "", fmt.Errorf("read GitHub release: %w", err)
	}
	if !stableReleaseTag.MatchString(release.Tag) {
		return "", fmt.Errorf("unexpected stable release tag %q", release.Tag)
	}
	latest := strings.TrimPrefix(release.Tag, "v")
	currentBase, _, prerelease := strings.Cut(current, "-")
	order := goversion.Compare("go"+currentBase, "go"+latest)
	if order > 0 {
		return fmt.Sprintf("Installed showme %s is newer than the latest stable release (%s).", current, latest), nil
	}
	if order == 0 && !prerelease {
		return fmt.Sprintf("showme %s is already up to date.", current), nil
	}

	base := downloadURL + "/" + release.Tag + "/"
	step("Fetching SHA-256 checksums for " + release.Tag + "…")
	checksums, err := fetchUpdate(client, base+"checksums.txt", 64<<10)
	if err != nil {
		return "", err
	}
	var expected string
	for line := range strings.SplitSeq(string(checksums), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == asset {
			expected = fields[0]
			break
		}
	}
	if expected == "" {
		return "", fmt.Errorf("missing checksum for %s", asset)
	}
	step("Downloading " + asset + "…")
	archive, err := fetchUpdate(client, base+asset, updateSizeLimit)
	if err != nil {
		return "", err
	}
	step("Verifying SHA-256 checksum (" + formatBytes(int64(len(archive))) + ")…")
	if !strings.EqualFold(expected, fmt.Sprintf("%x", sha256.Sum256(archive))) {
		return "", fmt.Errorf("checksum mismatch for %s", asset)
	}
	step("Extracting " + asset + "…")
	binary, err := unpackUpdate(archive, name)
	if err != nil {
		return "", fmt.Errorf("extract %s: %w", asset, err)
	}

	step("Installing showme " + latest + "…")
	err = locked(path+".update.lock", func() error {
		actual, err := os.Stat(path)
		if err != nil {
			return err
		}
		installed, err := executableVersion(path)
		if err != nil {
			return fmt.Errorf("could not check the installed executable: %w", err)
		}
		if installed == latest {
			return nil
		}
		if installed != current {
			return errors.New("the installed executable changed during the update. Rerun showme update")
		}
		dir, err := os.MkdirTemp(filepath.Dir(path), ".showme-update-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		staged := filepath.Join(dir, name)
		if err := os.WriteFile(staged, binary, actual.Mode().Perm()); err != nil {
			return err
		}
		if err := os.Chmod(staged, actual.Mode().Perm()); err != nil {
			return err
		}
		downloaded, err := executableVersion(staged)
		if err != nil {
			return fmt.Errorf("could not run the downloaded executable: %w", err)
		}
		if downloaded != latest {
			return fmt.Errorf("downloaded executable reports %q, expected %s", downloaded, latest)
		}
		return replaceRunningExecutable(staged, path)
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Updated showme %s → %s at %s", current, latest, path), nil
}

func executableVersion(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "--version").Output()
	return strings.TrimSpace(string(output)), err
}

func fetchUpdate(client *http.Client, address string, limit int64) ([]byte, error) {
	response, err := client.Get(address)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", address, response.Status)
	}
	return readUpdateData(response.Body, limit)
}

func readUpdateData(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("update data exceeds the size limit")
	}
	return data, err
}

func unpackUpdate(archive []byte, name string) ([]byte, error) {
	if name == "showme.exe" {
		zipReader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		for _, entry := range zipReader.File {
			if entry.Name == name && entry.Mode().IsRegular() {
				file, err := entry.Open()
				if err != nil {
					return nil, err
				}
				defer file.Close()
				return readUpdateData(file, updateSizeLimit)
			}
		}
	} else {
		gz, err := gzip.NewReader(bytes.NewReader(archive))
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		tarReader := tar.NewReader(io.LimitReader(gz, updateSizeLimit))
		for {
			entry, err := tarReader.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, err
			}
			if entry.Name == name && entry.Typeflag == tar.TypeReg {
				return readUpdateData(tarReader, updateSizeLimit)
			}
		}
	}
	return nil, fmt.Errorf("archive is missing %s", name)
}
