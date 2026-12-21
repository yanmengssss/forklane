package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	d "server-greate/internal/domain/runtime"
)

// renderMediaVideo isolates FFmpeg scratch files per attempt and removes them before the upload starts.
func (w *Worker) renderMediaVideo(ctx context.Context, job d.Job, input d.GenerationInput, ancestors map[string]bool) (data []byte, simulated, burned bool, err error) {
	if err = ctx.Err(); err != nil {
		return nil, false, false, err
	}
	work, err := os.MkdirTemp("", "forklane-render-*")
	if err != nil {
		return nil, false, false, err
	}
	defer func() {
		if cleanupErr := os.RemoveAll(work); cleanupErr != nil {
			err = errors.Join(err, cleanupErr)
		}
	}()
	paths := make([]string, len(input.ImageJobIDs))
	for index, id := range input.ImageJobIDs {
		if err := ctx.Err(); err != nil {
			return nil, false, false, err
		}
		image, err := w.media.Jobs.Job(ctx, job.Owner, job.ProjectID, id)
		if err != nil {
			return nil, false, false, err
		}
		if image.Kind != d.Image || image.Status != d.Succeeded || !ancestors[image.InputRevisionID] {
			return nil, false, false, errors.New("video source image is unavailable")
		}
		var sourceResult struct {
			Simulated bool `json:"simulated"`
		}
		_ = json.Unmarshal(image.Result, &sourceResult)
		simulated = simulated || sourceResult.Simulated
		paths[index] = filepath.Join(work, fmt.Sprintf("source-%02d.png", index))
		if err := w.stageVideoFrame(ctx, image, paths[index]); err != nil {
			return nil, false, false, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, false, false, err
	}
	output := filepath.Join(work, "video.mp4")
	durations := make([]int, len(paths))
	captions := make([]string, len(paths))
	captionsBurned := len(input.Frames) == len(paths)
	for index := range durations {
		durations[index] = input.SecondsPerImage
		if len(input.Frames) == len(paths) {
			durations[index] = input.Frames[index].DurationSeconds
			captions[index] = input.Frames[index].Subtitle
			captionsBurned = captionsBurned && captions[index] != ""
		}
	}
	if input.Audio != nil && input.Audio.Edit != nil {
		editor, ok := w.media.Videos.(interface {
			RenderEdit(context.Context, string, []string, []d.VideoFrame, *d.VideoAudio, string) error
		})
		if !ok {
			return nil, false, false, errors.New("当前 Worker 不支持多轨剪辑")
		}
		captionsBurned = false
		for _, c := range input.Audio.Edit.Tracks {
			if c.Kind == "subtitle" && !c.Muted && c.Text != "" {
				captionsBurned = true
			}
		}
		err = editor.RenderEdit(ctx, job.Owner, paths, input.Frames, input.Audio, output)
	} else if timelineRenderer, ok := w.media.Videos.(interface {
		RenderTimeline(context.Context, []string, []d.VideoFrame, *d.VideoAudio, string) error
	}); ok && len(input.Frames) == len(paths) {
		err = timelineRenderer.RenderTimeline(ctx, paths, input.Frames, input.Audio, output)
	} else if audioRenderer, ok := w.media.Videos.(interface {
		RenderFramesWithAudio(context.Context, []string, []int, []string, *d.VideoAudio, string) error
	}); ok {
		err = audioRenderer.RenderFramesWithAudio(ctx, paths, durations, captions, input.Audio, output)
	} else {
		err = w.media.Videos.RenderFrames(ctx, paths, durations, captions, output)
	}
	if err != nil {
		return nil, false, false, err
	}
	if err := ctx.Err(); err != nil {
		return nil, false, false, err
	}
	data, err = os.ReadFile(output)
	return data, simulated, captionsBurned, err
}

// stageVideoFrame streams one source to a private FFmpeg input, closing both handles on all exits.
func (w *Worker) stageVideoFrame(ctx context.Context, job d.Job, path string) (err error) {
	source, _, err := w.media.Files.Open(ctx, job)
	if err != nil {
		return err
	}
	defer source.Close()
	frame, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := frame.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	if _, err = io.Copy(frame, source); err != nil {
		return err
	}
	return ctx.Err()
}
