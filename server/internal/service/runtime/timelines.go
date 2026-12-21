package runtime

import (
	"context"
	"errors"
	d "server-greate/internal/domain/runtime"
)

type timelineStore interface {
	ReadTimeline(context.Context, string, string, string, string) (d.Timeline, error)
	WriteTimeline(context.Context, string, string, string, string, d.Timeline) (int, error)
}

// Timeline authorizes a node snapshot and validates the same media references used by video exports.
func (s *Service) Timeline(ctx context.Context, owner, pid, rev, node string, update *d.Timeline) (d.Timeline, error) {
	var zero d.Timeline
	head, err := s.authorize(ctx, owner, pid)
	if err != nil {
		return zero, err
	}
	if head != rev || node == "" {
		return zero, d.Fail("conflict", "节点或当前作品版本无效")
	}
	in := d.GenerationInput{Mode: d.Video, NodeID: node, InputRevisionID: rev, SecondsPerImage: 4}
	if err = s.validateNodeScope(ctx, pid, rev, in); err != nil {
		return zero, err
	}
	store, ok := s.repo.(timelineStore)
	if !ok {
		return zero, errors.New("timeline storage unavailable")
	}
	if update == nil {
		return store.ReadTimeline(ctx, owner, pid, rev, node)
	}
	if update.Version < 0 || update.Audio.Edit == nil {
		return zero, d.Fail("invalid", "剪辑工程格式无效")
	}
	in.Frames = update.Frames
	in.Audio = &update.Audio
	for _, f := range in.Frames {
		in.ImageJobIDs = append(in.ImageJobIDs, f.ImageJobID)
	}
	if err = s.validateGeneration(ctx, owner, pid, rev, in); err != nil {
		return zero, err
	}
	version, err := store.WriteTimeline(ctx, owner, pid, rev, node, *update)
	return d.Timeline{Version: version}, err
}
