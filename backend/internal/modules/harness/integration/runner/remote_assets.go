package runner

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"regexp"
	"strings"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// assetModePattern is the shape of a file or folder mode an asset may name.
var assetModePattern = regexp.MustCompile(`^[0-7]{3,4}$`)

// writeRemoteAssets places assets on target, a remote machine whose user home
// is home. An asset whose path or folder is not clean and strictly inside
// the home, or whose mode is not octal, makes it return ErrRemoteAssets before
// anything is written. Assets are written one at a time, without a hash
// file: they are rewritten on every run.
func writeRemoteAssets(ctx context.Context, target harnessruntime.Target, home string, assets []provisioning.RuntimeAsset) error {
	resolved := make([]provisioning.RuntimeAsset, len(assets))
	for i, asset := range assets {
		resolved[i] = asset.Resolved()
		if !insideRemoteHome(home, resolved[i].Path) || !insideRemoteHome(home, resolved[i].Directory) ||
			!assetModePattern.MatchString(resolved[i].Mode) || !assetModePattern.MatchString(resolved[i].DirectoryMode) {
			return ErrRemoteAssets
		}
	}
	for _, asset := range resolved {
		cmd := target.Command(ctx, "sh", "-c", writeAssetScript, "write-asset", asset.Directory, asset.DirectoryMode, asset.Path, asset.Mode)
		cmd.Stdin = bytes.NewReader(asset.Content)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%w: %v", ErrRemoteAssets, err)
		}
	}
	return nil
}

// insideRemoteHome reports whether p is a clean absolute path strictly below
// home, with no NUL or line break.
func insideRemoteHome(home, p string) bool {
	return path.IsAbs(p) && path.Clean(p) == p && !strings.ContainsAny(p, "\x00\r\n") &&
		path.IsAbs(home) && strings.HasPrefix(p, strings.TrimSuffix(home, "/")+"/")
}
