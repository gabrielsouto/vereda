package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofrs/flock"
)

const assetMarker = ".vereda-plugin-assets"

// PublishAssets publica um plugin sob webroot/plugins. Um pedido de link
// usa cópia quando não há uma origem em disco ou o sistema recusa o link.
func PublishAssets(ctx context.Context, webroot string, plugin Plugin, symlink bool) (string, error) {
	return withAssetTarget(ctx, webroot, plugin, func(root *os.Root, target string) (string, error) {
		existing, err := managedAssets(root, target, plugin)
		if err != nil {
			return "", err
		}
		if existing {
			return "", fmt.Errorf("app: remova a publicação anterior do plugin %q antes de publicar de novo", plugin.Name)
		}
		if symlink && plugin.AssetDirectory != "" {
			source, err := filepath.Abs(plugin.AssetDirectory)
			if err != nil {
				return "", err
			}
			info, err := os.Stat(source)
			if err != nil {
				return "", err
			}
			if !info.IsDir() {
				return "", fmt.Errorf("app: assets de %q exigem um diretório", plugin.Name)
			}
			if err := os.Symlink(source, filepath.Join(root.Name(), target)); err == nil {
				return "symlink", nil
			}
		}
		source := plugin.Assets
		if source == nil && plugin.AssetDirectory != "" {
			dir, err := os.OpenRoot(plugin.AssetDirectory)
			if err != nil {
				return "", err
			}
			defer dir.Close()
			source = dir.FS()
		}
		if source == nil {
			return "", fmt.Errorf("app: plugin %q não tem assets", plugin.Name)
		}
		pending, err := os.MkdirTemp(root.Name(), ".vereda-plugin-")
		if err != nil {
			return "", err
		}
		stage := filepath.Base(pending)
		defer root.RemoveAll(stage)
		if err := copyAssets(ctx, root, stage, source); err != nil {
			return "", err
		}
		if err := root.WriteFile(filepath.Join(stage, assetMarker), []byte(plugin.Name), 0o600); err != nil {
			return "", err
		}
		if err := root.Chmod(stage, 0o755); err != nil {
			return "", err
		}
		if err := root.Rename(stage, target); err != nil {
			return "", err
		}
		return "copy", nil
	})
}

// RemovePublishedAssets retira somente a publicação do plugin selecionado.
func RemovePublishedAssets(ctx context.Context, webroot string, plugin Plugin) error {
	_, err := withAssetTarget(ctx, webroot, plugin, func(root *os.Root, target string) (string, error) {
		existing, err := managedAssets(root, target, plugin)
		if err != nil || !existing {
			return "", err
		}
		info, err := root.Lstat(target)
		if err != nil {
			return "", err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return "", root.Remove(target)
		}
		return "", root.RemoveAll(target)
	})
	return err
}

func withAssetTarget(ctx context.Context, webroot string, plugin Plugin, run func(*os.Root, string) (string, error)) (_ string, err error) {
	if !pluginSegment.MatchString(plugin.Name) {
		return "", fmt.Errorf("app: nome de plugin inválido %q", plugin.Name)
	}
	root, err := os.OpenRoot(webroot)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := root.MkdirAll("plugins", 0o755); err != nil {
		return "", err
	}
	assets, err := root.OpenRoot("plugins")
	if err != nil {
		return "", err
	}
	defer assets.Close()
	target := strings.ToLower(plugin.Name)
	lock := flock.New(filepath.Join(assets.Name(), "."+target+".lock"), flock.SetPermissions(0o600))
	locked, err := lock.TryLockContext(ctx, 30*time.Millisecond)
	if err != nil {
		return "", err
	}
	if !locked {
		return "", fmt.Errorf("app: publicação bloqueada para %q", plugin.Name)
	}
	defer func() { err = errors.Join(err, lock.Unlock()) }()
	return run(assets, target)
}

func managedAssets(root *os.Root, target string, plugin Plugin) (bool, error) {
	info, err := root.Lstat(target)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch {
	case info.IsDir():
		marker := filepath.Join(target, assetMarker)
		markerInfo, err := root.Lstat(marker)
		if err == nil && markerInfo.Mode().IsRegular() {
			data, err := root.ReadFile(marker)
			if err == nil && string(data) == plugin.Name {
				return true, nil
			}
		}
	case info.Mode()&fs.ModeSymlink != 0 && plugin.AssetDirectory != "":
		source, err := filepath.Abs(plugin.AssetDirectory)
		if err != nil {
			return false, err
		}
		destination, err := root.Readlink(target)
		if err == nil && filepath.Clean(destination) == source {
			return true, nil
		}
	}
	return false, fmt.Errorf("app: publicação %q já existe e não está sob controle do plugin", target)
}

func copyAssets(ctx context.Context, root *os.Root, stage string, source fs.FS) error {
	return fs.WalkDir(source, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		for _, part := range strings.Split(name, "/") {
			if strings.HasPrefix(part, ".") {
				if entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
		}
		path, err := filepath.Localize(name)
		if err != nil {
			return err
		}
		path = filepath.Join(stage, path)
		if entry.IsDir() {
			return root.Mkdir(path, 0o755)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		in, err := source.Open(name)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, in)
		return errors.Join(err, out.Close())
	})
}
