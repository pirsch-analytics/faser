package favicon

import (
	"context"
	"fmt"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/emvi/logbuch"
	"github.com/pirsch-analytics/faser/pkg/server"
)

const scaleTimeout = 5 * time.Second

var sizes = []int{
	16,
	32,
	64,
	96,
	128,
	196,
}

func scale(ctx context.Context, hostname, filename string, size int) string {
	size = getValidSize(size)
	dir := server.Config().Cache.Dir
	srcPath := filepath.Join(dir, hostname, filename)
	newFilename := getFilenameForSize(filename, size)
	targetPath := filepath.Join(dir, hostname, newFilename)
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(filename)), ".")
	ctx, cancel := context.WithTimeout(ctx, scaleTimeout)
	defer cancel()

	// explicitly set the input and output format, so that ImageMagick doesn't guess it from the (untrusted) content
	cmd := exec.CommandContext(ctx, "magick",
		ext+":"+srcPath,
		"-resize",
		fmt.Sprintf("%dx%d>", size, size),
		ext+":"+targetPath)
	stdout, err := cmd.CombinedOutput()

	if err != nil {
		logbuch.Error("Error resizing favicon", logbuch.Fields{
			"err":    err,
			"src":    srcPath,
			"target": targetPath,
			"size":   size,
			"stdout": string(stdout),
		})
		return ""
	}

	return newFilename
}

func getFilenameForSize(filename string, size int) string {
	ext := strings.ToLower(path.Ext(filename))
	filenameWithoutExt := filename[:len(filename)-len(ext)]
	return filenameWithoutExt + "-" + strconv.Itoa(size) + ext
}

func scalableType(ext string) bool {
	ext = strings.ToLower(ext)
	return ext == ".ico" || ext == ".png" || ext == ".gif" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp" || ext == ".bmp"
}

func getValidSize(size int) int {
	for _, s := range sizes {
		if size <= s {
			size = s
			break
		}
	}

	if size > sizes[len(sizes)-1] {
		size = sizes[len(sizes)-1]
	}

	return size
}
