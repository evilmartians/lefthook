// Package updater contains the self-update implementation for the lefthook executable.
package updater

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/schollz/progressbar/v3"

	"github.com/evilmartians/lefthook/v2/internal/logger"
	"github.com/evilmartians/lefthook/v2/internal/version"
)

const (
	timeout                       = 120 * time.Second
	latestReleaseURL              = "https://api.github.com/repos/evilmartians/lefthook/releases/latest"
	checksumsFilename             = "lefthook_checksums.txt"
	checksumFields                = 2
	modExecutable     os.FileMode = 0o755
)

var (
	errNoAsset        = errors.New("couldn't find an asset to download. Please submit an issue to https://github.com/evilmartians/lefthook")
	errInvalidHashsum = errors.New("SHA256 sums differ, it's not safe to use the downloaded binary.\nIf you have problems upgrading lefthook please submit an issue to https://github.com/evilmartians/lefthook")
	errUpdateFailed   = errors.New("update failed")

	osNames = map[string]string{
		"windows": "Windows",
		"darwin":  "MacOS",
		"linux":   "Linux",
		"freebsd": "Freebsd",
		"openbsd": "Openbsd",
	}

	archNames = map[string]string{
		"amd64": "x86_64",
		"arm64": "arm64",
		"386":   "i386",
	}
)

type release struct {
	TagName string `json:"tag_name"`
	Assets  []asset
}

type asset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
}

type Options struct {
	Yes     bool
	Force   bool
	ExePath string
}

type Updater struct {
	logger     *logger.Logger
	client     *http.Client
	releaseURL string
}

func New(logger *logger.Logger) *Updater {
	return &Updater{
		logger:     logger,
		client:     &http.Client{Timeout: timeout},
		releaseURL: latestReleaseURL,
	}
}

func (u *Updater) SelfUpdate(ctx context.Context, opts Options) error { //nolint:gocyclo
	rel, ferr := u.fetchLatestRelease(ctx)
	if ferr != nil {
		return fmt.Errorf("couldn't fetch latest release: %w", ferr)
	}

	latestVersion := strings.TrimPrefix(rel.TagName, "v")

	if latestVersion == version.Version(false) && !opts.Force {
		u.logger.Info("up to date: ", latestVersion)
		return nil
	}

	wantedAsset := fmt.Sprintf("lefthook_%s_%s_%s", latestVersion, osNames[runtime.GOOS], archNames[runtime.GOARCH])
	if runtime.GOOS == "windows" {
		wantedAsset += ".exe"
	}

	u.logger.Debugf("Searching assets for %s", wantedAsset)

	var downloadURL string
	var checksumURL string
	for i := range rel.Assets {
		asset := rel.Assets[i]
		if len(downloadURL) == 0 && asset.Name == wantedAsset {
			downloadURL = asset.DownloadURL
			if len(checksumURL) > 0 {
				break
			}
		}

		if len(checksumURL) == 0 && asset.Name == checksumsFilename {
			checksumURL = asset.DownloadURL
			if len(downloadURL) > 0 {
				break
			}
		}
	}

	if len(downloadURL) == 0 {
		u.logger.Warnf("Couldn't find the right asset to download. Wanted: %s", wantedAsset)
		return errNoAsset
	}

	if len(checksumURL) == 0 {
		u.logger.Warn("Couldn't find checksums")
	}

	if !opts.Yes {
		fmt.Printf("Update lefthook to %s? %s ", latestVersion, "[Y/n]") //nolint:forbidigo
		ans, _, err := bufio.NewReader(os.Stdin).ReadRune()
		if err != nil {
			u.logger.Errorf("Failed to read the answer: %s", err)
			return nil
		}

		if ans != '\n' && ans != 'y' && ans != 'Y' {
			u.logger.Debug("Update rejected")
			return nil
		}
	}

	lefthookExePath := opts.ExePath
	if realPath, serr := filepath.EvalSymlinks(lefthookExePath); serr == nil {
		lefthookExePath = realPath
	}

	destPath := lefthookExePath + "." + latestVersion
	defer func() {
		if _, dErr := os.Stat(destPath); !errors.Is(dErr, fs.ErrNotExist) {
			if dErr = os.Remove(destPath); dErr != nil {
				u.logger.Warnf("Could not remove %s: %s", destPath, dErr)
			}
		}
	}()

	ok, err := u.download(ctx, wantedAsset, downloadURL, checksumURL, destPath)
	if err != nil {
		return err
	}
	if !ok {
		return errInvalidHashsum
	}

	backupPath := lefthookExePath + ".bak"
	defer func() {
		if _, dErr := os.Stat(backupPath); !errors.Is(dErr, fs.ErrNotExist) {
			if dErr = os.Remove(backupPath); dErr != nil {
				u.logger.Warnf("Could not remove %s: %s", backupPath, dErr)
			}
		}
	}()

	u.logger.Debugf("mv %s %s", lefthookExePath, backupPath)
	if err = os.Rename(lefthookExePath, backupPath); err != nil {
		return fmt.Errorf("failed to backup lefthook executable: %w", err)
	}

	u.logger.Debugf("mv %s %s", destPath, lefthookExePath)
	err = os.Rename(destPath, lefthookExePath)
	if err != nil {
		u.logger.Errorf("Failed to replace the lefthook executable: %s", err)
		if err = os.Rename(backupPath, lefthookExePath); err != nil {
			return fmt.Errorf("failed to recover from backup: %w", err)
		}

		return errUpdateFailed
	}

	u.logger.Debugf("chmod +x %s", lefthookExePath)
	if err = os.Chmod(lefthookExePath, modExecutable); err != nil {
		u.logger.Errorf("Failed to set executable file mode: %s", err)
		if err = os.Rename(backupPath, lefthookExePath); err != nil {
			return fmt.Errorf("failed to recover from backup: %w", err)
		}

		return errUpdateFailed
	}

	return nil
}

func (u *Updater) fetchLatestRelease(ctx context.Context) (*release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.releaseURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize a request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := u.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		httpErr := fmt.Errorf("response of the Github API was: %s", resp.Status)
		ms, perr := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64)
		if perr != nil {
			return nil, httpErr
		}

		return nil, errors.Join(httpErr, errors.New(time.Unix(ms, 0).Format("Try later on 02.01.2006, at 15:04:05")))
	}

	var rel release
	if err = errors.Join(json.NewDecoder(resp.Body).Decode(&rel), resp.Body.Close()); err != nil {
		return nil, fmt.Errorf("failed to parse the Github response: %w", err)
	}

	return &rel, nil
}

func (u *Updater) download(ctx context.Context, name, fileURL, checksumURL, path string) (bool, error) {
	u.logger.Debugf("Downloading %s to %s", fileURL, path)

	filereq, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
	if err != nil {
		return false, fmt.Errorf("failed to build download request: %w", err)
	}

	sumreq, err := http.NewRequestWithContext(ctx, http.MethodGet, checksumURL, nil)
	if err != nil {
		return false, fmt.Errorf("failed to build checksum download request: %w", err)
	}

	resp, err := u.client.Do(filereq)
	if err != nil {
		return false, fmt.Errorf("download request failed: %w", err)
	}
	defer func() {
		if cErr := resp.Body.Close(); cErr != nil {
			u.logger.Warnf("Could not close %s response body: %s", resp.Request.URL, cErr)
		}
	}()

	checksumResp, err := u.client.Do(sumreq)
	if err != nil {
		return false, fmt.Errorf("checksum download request failed: %w", err)
	}
	defer func() {
		if cErr := checksumResp.Body.Close(); cErr != nil {
			u.logger.Warnf("Could not close %s response body: %s", checksumResp.Request.URL, cErr)
		}
	}()

	bar := progressbar.DefaultBytes(resp.ContentLength+checksumResp.ContentLength, name)

	file, err := os.Create(path)
	if err != nil {
		return false, fmt.Errorf("failed to create destination path (%s): %w", path, err)
	}

	fileHasher := sha256.New()
	_, err = io.Copy(io.MultiWriter(file, fileHasher, bar), resp.Body)
	if err = errors.Join(err, file.Close()); err != nil {
		return false, fmt.Errorf("failed to download the file: %w", err)
	}

	hashsum := hex.EncodeToString(fileHasher.Sum(nil))

	scanner := bufio.NewScanner(checksumResp.Body)
	for scanner.Scan() {
		sums := strings.Fields(scanner.Text())
		if len(sums) < checksumFields {
			continue
		}

		u.logger.Debugf("Checking %s %s", sums[0], sums[1])
		if sums[1] == name {
			if sums[0] == hashsum {
				if err = bar.Finish(); err != nil {
					u.logger.Debugf("Progressbar error: %s", err)
				}

				u.logger.Debugf("Match %s %s", sums[0], sums[1])

				return true, nil
			} else {
				return false, nil
			}
		}
	}
	if err = scanner.Err(); err != nil {
		return false, fmt.Errorf("scan checksum response body: %w", err)
	}

	u.logger.Debugf("No matches found for %s %s", name, hashsum)

	return false, nil
}
