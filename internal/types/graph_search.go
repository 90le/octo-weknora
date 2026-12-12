package types

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Internal candidate budgets are independent of the caller's response limits.
const (
	GraphSearchMaxSeeds          = 100
	GraphSearchMaxRows           = 512
	GraphSearchMaxEvidence       = 512
	GraphSearchMaxNameRunes      = 512
	GraphSearchMaxAttributeRunes = 1000
	GraphSearchMaxAttributes     = 20
	GraphSearchMaxContentRunes   = 2000
	GraphSearchTimeout           = 10 * time.Second
	GraphBrowseMaxNodes          = 500
	GraphBrowseMaxRows           = 1500
	GraphBrowseMaxEvidence       = 2048
	GraphFrontierMaxAnchors      = 24
)

// GraphAnchor identifies one document-scoped entity without exposing storage IDs.
type GraphAnchor struct {
	Name        string `json:"name"`
	KnowledgeID string `json:"knowledge_id"`
}

// GraphSearchRequest matches a case-sensitive entity-name substring. It does
// not run a model, generate embeddings or change the regular retrieval pipeline.
type GraphSearchRequest struct {
	// 默认查询、suggest、focus 和 detail 必填，overview 和 frontier 留空。
	Query          string        `json:"query" maxLength:"512"`
	Mode           string        `json:"mode,omitempty"`
	KnowledgeID    string        `json:"knowledge_id,omitempty"`
	RelatedName    string        `json:"related_name,omitempty"`
	SourceDocument string        `json:"source_document,omitempty"`
	RelationType   string        `json:"relation_type,omitempty"`
	Anchors        []GraphAnchor `json:"anchors,omitempty"`
	// 默认查询和 detail 最多 100 个节点，布局模式最多 500 个。
	MaxNodes int `json:"max_nodes" minimum:"0" maximum:"500" default:"50"`
	// 默认查询和 detail 最多 200 个关系，布局模式最多 1500 个。
	MaxRelations    int `json:"max_relations" minimum:"0" maximum:"1500" default:"100"`
	MaxSourceChunks int `json:"max_source_chunks" minimum:"0" maximum:"50" default:"20"`
}

// Normalize validates both HTTP and direct service callers. Zero means default.
func (r *GraphSearchRequest) Normalize() error {
	if len(r.SourceDocument) > 128 || utf8.RuneCountInString(r.RelationType) > 128 {
		return fmt.Errorf("invalid graph filter")
	}
	if r.Mode != "frontier" && len(r.Anchors) > 0 {
		return fmt.Errorf("anchors are only supported in frontier requests")
	}
	if r.Mode != "focus" && r.Mode != "detail" {
		r.Query = strings.TrimSpace(r.Query)
	}
	if !utf8.ValidString(r.Query) || utf8.RuneCountInString(r.Query) > GraphSearchMaxNameRunes {
		return fmt.Errorf("query must contain 1 to %d characters", GraphSearchMaxNameRunes)
	}
	switch r.Mode {
	case "":
		if r.Query == "" || r.KnowledgeID != "" || r.RelatedName != "" {
			return fmt.Errorf("a query is required")
		}
	case "overview", "suggest":
		if (r.Mode == "overview") != (r.Query == "") || r.KnowledgeID != "" || r.RelatedName != "" {
			return fmt.Errorf("invalid overview or suggestion request")
		}
	case "focus", "detail":
		if strings.TrimSpace(r.Query) == "" || strings.TrimSpace(r.KnowledgeID) == "" ||
			len(r.KnowledgeID) > 128 || (r.Mode == "focus" && r.RelatedName != "") ||
			utf8.RuneCountInString(r.RelatedName) > GraphSearchMaxNameRunes {
			return fmt.Errorf("a valid entity name and document ID are required")
		}
	case "frontier":
		if r.Query != "" || r.KnowledgeID != "" || r.RelatedName != "" ||
			len(r.Anchors) == 0 || len(r.Anchors) > GraphFrontierMaxAnchors {
			return fmt.Errorf("one to %d graph anchors are required", GraphFrontierMaxAnchors)
		}
		for _, anchor := range r.Anchors {
			if strings.TrimSpace(anchor.Name) == "" || strings.TrimSpace(anchor.KnowledgeID) == "" ||
				len(anchor.KnowledgeID) > 128 || utf8.RuneCountInString(anchor.Name) > GraphSearchMaxNameRunes {
				return fmt.Errorf("invalid graph anchor")
			}
		}
	default:
		return fmt.Errorf("invalid graph mode")
	}
	nodeLimit, relationLimit := 100, 200
	if r.LayoutOnly() {
		nodeLimit, relationLimit = GraphBrowseMaxNodes, GraphBrowseMaxRows
	}
	for _, limit := range []struct {
		name                  string
		value                 *int
		defaultValue, maximum int
	}{
		{"max_nodes", &r.MaxNodes, 50, nodeLimit},
		{"max_relations", &r.MaxRelations, 100, relationLimit},
		{"max_source_chunks", &r.MaxSourceChunks, 20, 50},
	} {
		if *limit.value < 0 || *limit.value > limit.maximum {
			return fmt.Errorf("%s must be between 1 and %d, or 0 for the default", limit.name, limit.maximum)
		}
		if *limit.value == 0 {
			*limit.value = limit.defaultValue
		}
	}
	return nil
}

// LayoutOnly reports whether excerpt text and node attributes can be deferred.
func (r GraphSearchRequest) LayoutOnly() bool {
	return r.Mode == "overview" || r.Mode == "suggest" || r.Mode == "focus" || r.Mode == "frontier"
}

// GraphSearchCandidates is internal: physical graph identities never cross the
// public API boundary. Truncation reports candidate caps, not an invented total.
type GraphSearchCandidates struct {
	Graph             *GraphData
	TruncationReasons []string
}

// GraphSearchEntity identifies an entity instance within a live document.
type GraphSearchEntity struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	KnowledgeID    string   `json:"knowledge_id"`
	DocumentTitle  string   `json:"document_title,omitempty"`
	Attributes     []string `json:"attributes"`
	SourceChunkIDs []string `json:"source_chunk_ids"`
}

// GraphSearchRelation connects two returned, same-document entities.
type GraphSearchRelation struct {
	ID             string   `json:"id"`
	SourceID       string   `json:"source_id"`
	TargetID       string   `json:"target_id"`
	Type           string   `json:"type"`
	SourceChunkIDs []string `json:"source_chunk_ids"`
}

// GraphSearchSourceChunk is a bounded, live SQL projection, not a raw Chunk or
// Knowledge row. It excludes file paths, metadata, image URLs and owner details.
type GraphSearchSourceChunk struct {
	ID               string `json:"id"`
	KnowledgeID      string `json:"knowledge_id"`
	Title            string `json:"title"`
	Content          string `json:"content"`
	ChunkIndex       int    `json:"chunk_index"`
	StartAt          int    `json:"start_at"`
	EndAt            int    `json:"end_at"`
	ContentTruncated bool   `json:"content_truncated" gorm:"-"`
	TitleTruncated   bool   `json:"title_truncated" gorm:"-"`
	TenantID         uint64 `json:"-"`
	KnowledgeBaseID  string `json:"-"`
}

// GraphSearchMeta reports effective limits and observed clipping, not totals.
type GraphSearchMeta struct {
	Truncated         bool     `json:"truncated"`
	TruncationReasons []string `json:"truncation_reasons"`
	MaxNodes          int      `json:"max_nodes"`
	MaxRelations      int      `json:"max_relations"`
	MaxSourceChunks   int      `json:"max_source_chunks"`
}

// GraphSearchResult is the stable public JSON contract, separate from GraphData.
type GraphSearchResult struct {
	KnowledgeBaseID string                   `json:"knowledge_base_id"`
	Query           string                   `json:"query"`
	Entities        []GraphSearchEntity      `json:"entities"`
	Relationships   []GraphSearchRelation    `json:"relationships"`
	SourceChunks    []GraphSearchSourceChunk `json:"source_chunks"`
	Meta            GraphSearchMeta          `json:"meta"`
}
