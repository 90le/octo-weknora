package types

import "strings"

// ActionKind enumerates the normalized image-pipeline actions. Under the
// unified action framework every image step is one of these; the dispatch loop
// treats them uniformly so adding an action is a registry entry, not a new
// if/else branch.
type ActionKind string

const (
	// ActionCaption asks the model for a short description of the image.
	ActionCaption ActionKind = "caption"
	// ActionObservation asks the model to observe the registered attributes
	// (contain.text, contain.data_visual, ...). It is the only action that
	// feeds a later decision — the OCR policy reads its result.
	ActionObservation ActionKind = "observation"
	// ActionOCR extracts the text the image carries, when the policy wants it.
	ActionOCR ActionKind = "ocr"
	// ActionPreprocess straightens and crops a photographed page before OCR
	// reads it. Unlike the others it is not a model call: it replaces the bytes
	// the following actions see, and a fallback leaves them untouched.
	ActionPreprocess ActionKind = "preprocess"
)

// PreprocessMode is the page-straightening switch.
//
//	off  - never straighten; the image is read exactly as it was stored
//	auto - straighten a page when the geometry engine judges it worth fixing
//
// There is no "force". Upstream has one because its "auto" asks the model
// whether a page looks crooked, and "force" skips that question. Here the
// engine already makes that judgement per page — it returns a verdict for "no
// text", "could not fit a content quad" and "the aligned lines are still
// scattered", and the caller keeps its original bytes on any of them. A
// "force" state could only mean ignoring those verdicts, which replaces a
// clean page with a bad crop; a state that can only make output worse is not
// worth offering.
//
// The default is off. A knowledge base saved before this switch existed has no
// stored value, and turning a new subprocess on for every image of every
// existing base is not something an upgrade should decide on its own.
type PreprocessMode string

const (
	// PreprocessOff leaves the image exactly as it was read.
	PreprocessOff PreprocessMode = "off"
	// PreprocessAuto straightens a page the geometry engine accepts, and keeps
	// the original bytes for one it declines.
	PreprocessAuto PreprocessMode = "auto"
)

// NormalizePreprocessMode maps a stored or submitted value onto the closed set.
// Empty and unknown values become PreprocessOff, so a knowledge base saved
// before this switch existed keeps reading its images exactly as before.
func NormalizePreprocessMode(mode PreprocessMode) PreprocessMode {
	if PreprocessMode(strings.TrimSpace(string(mode))) == PreprocessAuto {
		return PreprocessAuto
	}
	return PreprocessOff
}

// Enabled reports whether an image should be sent through the geometry engine.
func (m PreprocessMode) Enabled() bool {
	return NormalizePreprocessMode(m) == PreprocessAuto
}

// PipelineMode labels which image pipeline a trace row ran under. It is
// recorded on the per-image subspan input so a reader of the processing trace
// can tell an attribute-observed run from the caption+OCR fallback: reading the
// stored image_info alone cannot, because a run that observed the attributes
// and then skipped OCR looks exactly like one that never observed anything.
type PipelineMode string

const (
	// PipelineObservationDriven observes the registered attributes first, then
	// OCRs only when the attribute policy says so.
	PipelineObservationDriven PipelineMode = "observation_driven"
	// PipelineCaptionOCR is the upstream path: caption every image, then OCR
	// every image, with no observation and no policy.
	PipelineCaptionOCR PipelineMode = "caption_ocr"
)

// PipelineModeFor maps the attribute-observation switch to its trace label, so
// the label and the action table below can never disagree about which pipeline
// a task ran under.
func PipelineModeFor(attrsEnabled bool) PipelineMode {
	if attrsEnabled {
		return PipelineObservationDriven
	}
	return PipelineCaptionOCR
}

// DefaultEnabledActions returns the per-action default-on flags for a pipeline
// mode. Observation mode observes and captions by default and lets the OCR
// decision gate OCR; caption+OCR mode captions and OCRs every image. This is
// the single source of default action membership — a new action is enabled
// here, never scattered across call sites.
//
// Note the deliberate parallel with DefaultImageActions: this is which actions
// run at all, that one is the attribute -> work policy that gates OCR.
func DefaultEnabledActions(attrsEnabled bool) map[ActionKind]bool {
	if attrsEnabled {
		return map[ActionKind]bool{
			ActionCaption:     true,
			ActionObservation: true,
			ActionOCR:         false,
			ActionPreprocess:  false,
		}
	}
	return map[ActionKind]bool{
		ActionCaption:     true,
		ActionObservation: false,
		ActionOCR:         true,
		ActionPreprocess:  false,
	}
}
