package service

import (
	"context"

	"github.com/Tencent/WeKnora/internal/types"
)

// ActionRound is one dispatch step: a set of actions executed together. The
// dispatch layer may physically merge co-scheduled actions (observation and
// caption share one VLM call); the set is what the loop reasons about.
type ActionRound struct {
	Actions []types.ActionKind
}

// Contains reports whether the round schedules the given action.
func (r ActionRound) Contains(k types.ActionKind) bool {
	for _, a := range r.Actions {
		if a == k {
			return true
		}
	}
	return false
}

// selectImageActionRounds turns the payload switches into the initial plan.
// Observation mode opens with an observation+caption round and lets the result
// processor append an OCR round; caption+OCR mode schedules caption and OCR as
// independent rounds (caption first, then OCR) with no observation. Default
// action membership lives in types.DefaultEnabledActions; the whole-task
// switches (EnableCaption/EnableOCR) only gate caption and OCR on top of it.
//
// Page straightening, when switched on, is a round of its own ahead of
// everything else: it rewrites the bytes every later action sees, so it has to
// run before the first model call and cannot share a round with one.
func selectImageActionRounds(p *types.ImageMultimodalPayload) []ActionRound {
	on := types.DefaultEnabledActions(p.ImageAttrsEnabled)
	if !p.EnableCaption {
		on[types.ActionCaption] = false
	}
	if !p.EnableOCR {
		on[types.ActionOCR] = false
	}
	// Straightening only pays off when something reads the page afterwards, and
	// it never runs by default — the payload's mode is the only thing that
	// turns it on. DefaultEnabledActions leaves it off for exactly that reason;
	// this is where the switch is read.
	readsThePage := on[types.ActionOCR] || on[types.ActionObservation]
	on[types.ActionPreprocess] = p.PreprocessMode.Enabled() && readsThePage

	var rounds []ActionRound
	if on[types.ActionPreprocess] {
		rounds = append(rounds, ActionRound{Actions: []types.ActionKind{types.ActionPreprocess}})
	}

	if p.ImageAttrsEnabled {
		// Observation and caption share one VLM call in attribute mode.
		r := ActionRound{}
		if on[types.ActionCaption] {
			r.Actions = append(r.Actions, types.ActionCaption)
		}
		if on[types.ActionObservation] {
			r.Actions = append(r.Actions, types.ActionObservation)
		}
		if len(r.Actions) == 0 {
			return rounds
		}
		return append(rounds, r)
	}

	if on[types.ActionCaption] {
		rounds = append(rounds, ActionRound{Actions: []types.ActionKind{types.ActionCaption}})
	}
	if on[types.ActionOCR] {
		rounds = append(rounds, ActionRound{Actions: []types.ActionKind{types.ActionOCR}})
	}
	return rounds
}

// prepareImagePipeline maps tasks queued before the registry existed, then
// runs Octo's optional geometry step on the in-memory copy. The gallery,
// digest and vector continue to use the stored image.
func (s *ImageMultimodalService) prepareImagePipeline(ctx context.Context, r *runContext) {
	p := *r.payload
	smart := r.pipelineID == string(types.ImagePipelineSmartOCR)
	if p.ImagePipelineID == "" && r.params == nil && (p.EnableCaption || p.EnableOCR) {
		if smart {
			r.params = map[string]any{smartFieldKeyCaptureCaption: p.EnableCaption, smartFieldKeyAllowOCR: p.EnableOCR}
		} else {
			r.params = map[string]any{captionFieldKeyEnableCaption: p.EnableCaption, captionFieldKeyEnableOCR: p.EnableOCR}
		}
	}
	if !p.PreprocessMode.Enabled() {
		return
	}
	p.ImageAttrsEnabled = smart
	p.EnableOCR = r.BoolParam(captionFieldKeyEnableOCR)
	if rounds := selectImageActionRounds(&p); len(rounds) > 0 && rounds[0].Contains(types.ActionPreprocess) {
		s.runImagePreprocess(ctx, &r.imageBytes, r.out)
	}
}
