package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	creative "server-greate/internal/domain/creative"
	d "server-greate/internal/domain/runtime"
)

// resolveStyleAnchor loads the project's art-direction styleAnchor when a deliverable reader is available.
func (w *Worker) resolveStyleAnchor(ctx context.Context, job d.Job) string {
	if w.media == nil || w.media.Jobs == nil {
		return ""
	}
	reader, ok := w.media.Jobs.(interface {
		LatestCreativeDocument(context.Context, string, string, string) (creative.Deliverable, error)
	})
	if !ok {
		return ""
	}
	doc, err := reader.LatestCreativeDocument(ctx, job.Owner, job.ProjectID, "art-direction")
	if err != nil {
		return ""
	}
	return extractStyleAnchor(doc.Content)
}

// executeMedia publishes an image or video only after object storage confirms its key.
func (w *Worker) executeMedia(ctx context.Context, job d.Job) (json.RawMessage, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if w.media == nil || w.media.Files == nil {
		return nil, "", errors.New("media worker is not configured")
	}
	var input d.GenerationInput
	if err := json.Unmarshal(job.Input, &input); err != nil {
		return nil, "", err
	}
	ancestors := map[string]bool{job.InputRevisionID: true}
	if reader, ok := w.media.Jobs.(interface {
		AncestorRevisions(context.Context, string, string, string) (map[string]bool, error)
	}); ok {
		var err error
		ancestors, err = reader.AncestorRevisions(ctx, job.Owner, job.ProjectID, job.InputRevisionID)
		if err != nil {
			return nil, "", err
		}
	}
	var data []byte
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
		styleAnchor := w.resolveStyleAnchor(ctx, job)
		var err error
		if len(input.ReferenceImageJobIDs) == 0 {
			prompt := composeImagePrompt(input.Prompt, styleAnchor, nil)
			data, err = w.media.Images.Generate(ctx, prompt, requestID)
		} else {
			generator, ok := w.media.Images.(interface {
				GenerateWithReferences(context.Context, string, string, [][]byte) ([]byte, error)
			})
			if !ok || w.media.Jobs == nil {
				return nil, "", errors.New("image reference editing is not configured")
			}
			budget := referenceByteBudget(len(input.ReferenceImageJobIDs))
			references := make([][]byte, 0, len(input.ReferenceImageJobIDs))
			descriptors := make([]referenceDescriptor, 0, len(input.ReferenceImageJobIDs))
			for idx, id := range input.ReferenceImageJobIDs {
				if err := ctx.Err(); err != nil {
					return nil, "", err
				}
				imageJob, lookupErr := w.media.Jobs.Job(ctx, job.Owner, job.ProjectID, id)
				if lookupErr != nil {
					return nil, "", lookupErr
				}
				if imageJob.Kind != d.Image || imageJob.Status != d.Succeeded || !ancestors[imageJob.InputRevisionID] {
					return nil, "", errors.New("reference image is unavailable")
				}
				jpegData, prepareErr := w.loadReference(ctx, imageJob, budget)
				if prepareErr != nil {
					return nil, "", prepareErr
				}
				references = append(references, jpegData)
				isBaseShot := input.PreserveComposition && input.SourceMediaID != "" && imageJob.ID == input.SourceMediaID
				descriptors = append(descriptors, describeReferenceJob(idx+1, imageJob, isBaseShot))
			}
			if err := ctx.Err(); err != nil {
				return nil, "", err
			}
			prompt := composeImagePrompt(input.Prompt, styleAnchor, descriptors)
			data, err = generator.GenerateWithReferences(ctx, prompt, requestID, references)
		}
		if err != nil {
			var statusError interface{ StatusCode() int }
			if errors.As(err, &statusError) && statusError.StatusCode() == 503 {
				log.Printf("image provider unavailable for job %s: %v", job.ID, err)
				return nil, "", d.Fail("image_provider_unavailable", "图片服务当前没有可用通道，请稍后重试")
			}
			return nil, "", err
		}
		if marker, ok := w.media.Images.(interface{ Simulated() bool }); ok {
			simulated = marker.Simulated()
		}
	case d.Video:
		if w.media.Videos == nil || w.media.Jobs == nil {
			return nil, "", errors.New("video renderer is not configured")
		}
		var err error
		data, usesSimulatedImages, captionsBurned, err = w.renderMediaVideo(ctx, job, input, ancestors)
		if err != nil {
			return nil, "", err
		}
	default:
		return nil, "", errors.New("unsupported media job")
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if len(data) == 0 {
		return nil, "", errors.New("generated media is empty")
	}
	objectKey, err := w.media.Files.Save(ctx, job, data)
	if err != nil {
		return nil, "", err
	}
	if err = ctx.Err(); err != nil {
		return nil, "", err
	}
	if strings.TrimSpace(objectKey) == "" {
		return nil, "", errors.New("media upload returned an empty object key")
	}
	result, err := json.Marshal(map[string]any{
		"objectKey":           objectKey,
		"fileUrl":             fmt.Sprintf("/api/v1/projects/%s/generation-runs/%s/file", job.ProjectID, job.ID),
		"mediaType":           map[string]string{d.Image: "image/png", d.Video: "video/mp4"}[job.Kind],
		"inputRevisionId":     job.InputRevisionID,
		"simulated":           simulated,
		"usesSimulatedImages": usesSimulatedImages,
		"captionsBurned":      captionsBurned,
	})
	return result, "", err
}

// loadReference decodes and compresses one authorized object without creating a local image.
func (w *Worker) loadReference(ctx context.Context, image d.Job, budget int) ([]byte, error) {
	input, _, err := w.media.Files.Open(ctx, image)
	if err != nil {
		return nil, err
	}
	defer input.Close()
	return compactReferenceImageWithBudget(input, budget)
}
