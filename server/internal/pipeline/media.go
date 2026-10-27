package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	d "server-greate/internal/domain/runtime"
)

// executeMedia produces a durable image or video file before completing its fenced job.
func (w *Worker) executeMedia(ctx context.Context, job d.Job) (json.RawMessage, string, error) {
	if w.media == nil || w.media.Files == nil {
		return nil, "", errors.New("media worker is not configured")
	}
	var input d.GenerationInput
	if err := json.Unmarshal(job.Input, &input); err != nil {
		return nil, "", err
	}
	simulated := false
	usesSimulatedImages := false
	captionsBurned := false
	switch job.Kind {
	case d.Image:
		if w.media.Images == nil {
			return nil, "", errors.New("image generator is not configured")
		}
		// A user retry gets a fresh provider task while repeated work within one attempt keeps its key.
		requestID := fmt.Sprintf("%s:%d", job.ID, job.Attempts)
		var data []byte
		var err error
		if len(input.ReferenceImageJobIDs) == 0 {
			data, err = w.media.Images.Generate(ctx, input.Prompt, requestID)
		} else {
			generator, ok := w.media.Images.(interface {
				GenerateWithReferences(context.Context, string, string, [][]byte) ([]byte, error)
			})
			if !ok || w.media.Jobs == nil {
				return nil, "", errors.New("image reference editing is not configured")
			}
			references := make([][]byte, 0, len(input.ReferenceImageJobIDs))
			for _, id := range input.ReferenceImageJobIDs {
				imageJob, lookupErr := w.media.Jobs.Job(ctx, job.Owner, job.ProjectID, id)
				if lookupErr != nil {
					return nil, "", lookupErr
				}
				if imageJob.Kind != d.Image || imageJob.Status != d.Succeeded || imageJob.InputRevisionID != job.InputRevisionID {
					return nil, "", errors.New("reference image is unavailable")
				}
				path, pathErr := w.media.Files.Path(imageJob)
				if pathErr != nil {
					return nil, "", pathErr
				}
				jpegData, prepareErr := compactReferenceImage(path)
				if prepareErr != nil {
					return nil, "", prepareErr
				}
				references = append(references, jpegData)
			}
			data, err = generator.GenerateWithReferences(ctx, input.Prompt, requestID, references)
		}
		if err != nil {
			var statusError interface{ StatusCode() int }
			if errors.As(err, &statusError) && statusError.StatusCode() == 503 {
				log.Printf("image provider unavailable for job %s: %v", job.ID, err)
				return nil, "", d.Fail("image_provider_unavailable", "图片服务当前没有可用通道，请稍后重试")
			}
			return nil, "", err
		}
		if err = w.media.Files.Save(ctx, job, data); err != nil {
			return nil, "", err
		}
		if marker, ok := w.media.Images.(interface{ Simulated() bool }); ok {
			simulated = marker.Simulated()
		}
	case d.Video:
		if w.media.Videos == nil || w.media.Jobs == nil {
			return nil, "", errors.New("video renderer is not configured")
		}
		paths := make([]string, 0, len(input.ImageJobIDs))
		for _, id := range input.ImageJobIDs {
			image, err := w.media.Jobs.Job(ctx, job.Owner, job.ProjectID, id)
			if err != nil {
				return nil, "", err
			}
			if image.Kind != d.Image || image.Status != d.Succeeded || image.InputRevisionID != job.InputRevisionID {
				return nil, "", errors.New("video source image is unavailable")
			}
			var sourceResult struct {
				Simulated bool `json:"simulated"`
			}
			_ = json.Unmarshal(image.Result, &sourceResult)
			usesSimulatedImages = usesSimulatedImages || sourceResult.Simulated
			path, err := w.media.Files.Path(image)
			if err != nil {
				return nil, "", err
			}
			paths = append(paths, path)
		}
		output, err := w.media.Files.Path(job)
		if err != nil {
			return nil, "", err
		}
		durations := make([]int, len(paths))
		captions := make([]string, len(paths))
		captionsBurned = len(input.Frames) == len(paths)
		for index := range durations {
			durations[index] = input.SecondsPerImage
			if len(input.Frames) == len(paths) {
				durations[index] = input.Frames[index].DurationSeconds
				captions[index] = input.Frames[index].Subtitle
				captionsBurned = captionsBurned && captions[index] != ""
			}
		}
		if err = w.media.Videos.RenderFrames(ctx, paths, durations, captions, output); err != nil {
			return nil, "", err
		}
	default:
		return nil, "", errors.New("unsupported media job")
	}
	result, err := json.Marshal(map[string]any{"fileUrl": fmt.Sprintf("/api/v1/projects/%s/generation-runs/%s/file", job.ProjectID, job.ID), "mediaType": map[string]string{d.Image: "image/png", d.Video: "video/mp4"}[job.Kind], "inputRevisionId": job.InputRevisionID, "simulated": simulated, "usesSimulatedImages": usesSimulatedImages, "captionsBurned": captionsBurned})
	return result, "", err
}
