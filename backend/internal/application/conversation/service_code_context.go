package conversation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	model "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/conversation"
)

const (
	contextReferenceTypeCodeRepository = "code_repository"
	contextReferenceTypeCodeWikiPage   = "code_wiki_page"
	maxMessageContextReferences        = 10
)

type contextReferenceSnapshot struct {
	Type           string `json:"type"`
	RepositoryID   string `json:"repository_id"`
	RepositoryName string `json:"repository_name,omitempty"`
	Branch         string `json:"branch,omitempty"`
	PageKey        string `json:"page_key,omitempty"`
	Title          string `json:"title,omitempty"`
}

func normalizeContextReferences(items []ContextReferenceInput) []ContextReferenceInput {
	if len(items) == 0 {
		return nil
	}
	result := make([]ContextReferenceInput, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		refType := strings.TrimSpace(item.Type)
		repoID := strings.TrimSpace(item.RepositoryID)
		branch := strings.TrimSpace(item.Branch)
		pageKey := strings.Trim(strings.TrimSpace(item.PageKey), "/")
		if repoID == "" {
			continue
		}
		if refType != contextReferenceTypeCodeRepository && refType != contextReferenceTypeCodeWikiPage {
			continue
		}
		if refType == contextReferenceTypeCodeWikiPage && pageKey == "" {
			continue
		}
		key := refType + "\x00" + repoID + "\x00" + branch + "\x00" + pageKey
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, ContextReferenceInput{
			Type:           refType,
			RepositoryID:   repoID,
			RepositoryName: strings.TrimSpace(item.RepositoryName),
			Branch:         branch,
			PageKey:        pageKey,
			Title:          strings.TrimSpace(item.Title),
		})
	}
	if len(result) > maxMessageContextReferences {
		result = result[:maxMessageContextReferences]
	}
	return result
}

func marshalContextReferenceSnapshots(items []ContextReferenceInput) string {
	items = normalizeContextReferences(items)
	if len(items) == 0 {
		return "[]"
	}
	snapshots := make([]contextReferenceSnapshot, 0, len(items))
	for _, item := range items {
		snapshots = append(snapshots, contextReferenceSnapshot{
			Type:           item.Type,
			RepositoryID:   item.RepositoryID,
			RepositoryName: item.RepositoryName,
			Branch:         item.Branch,
			PageKey:        item.PageKey,
			Title:          item.Title,
		})
	}
	data, err := json.Marshal(snapshots)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func parseContextReferenceSnapshots(raw string) []ContextReferenceInput {
	payload := strings.TrimSpace(raw)
	if payload == "" || payload == "[]" {
		return nil
	}
	var snapshots []contextReferenceSnapshot
	if err := json.Unmarshal([]byte(payload), &snapshots); err != nil {
		return nil
	}
	items := make([]ContextReferenceInput, 0, len(snapshots))
	for _, item := range snapshots {
		items = append(items, ContextReferenceInput{
			Type:           item.Type,
			RepositoryID:   item.RepositoryID,
			RepositoryName: item.RepositoryName,
			Branch:         item.Branch,
			PageKey:        item.PageKey,
			Title:          item.Title,
		})
	}
	return normalizeContextReferences(items)
}

func collectConversationContextReferences(messages []model.Message, current []ContextReferenceInput) []ContextReferenceInput {
	refs := make([]ContextReferenceInput, 0, len(current))
	for _, item := range messages {
		if !strings.EqualFold(strings.TrimSpace(item.Status), "success") {
			continue
		}
		refs = append(refs, parseContextReferenceSnapshots(item.ContextReferences)...)
	}
	refs = append(refs, current...)
	return normalizeContextReferences(refs)
}

func contextReferenceMatches(required ContextReferenceInput, resolved ContextReferenceInput) bool {
	return required.Type == resolved.Type &&
		required.RepositoryID == resolved.RepositoryID &&
		(required.Branch == "" || required.Branch == resolved.Branch) &&
		required.PageKey == resolved.PageKey
}

func (s *Service) resolveCodeContext(
	ctx context.Context,
	userID uint,
	query string,
	refs []ContextReferenceInput,
	current []ContextReferenceInput,
) (CodeContextResolveResult, error) {
	refs = normalizeContextReferences(refs)
	if len(refs) == 0 {
		return CodeContextResolveResult{}, nil
	}
	current = normalizeContextReferences(current)
	currentRequired := len(current) > 0
	if s.codeContextResolver == nil {
		if currentRequired {
			return CodeContextResolveResult{}, ErrInvalidContextReference
		}
		return CodeContextResolveResult{}, nil
	}
	result, err := s.codeContextResolver.ResolveCodeContext(ctx, CodeContextResolveInput{
		UserID:     userID,
		Query:      query,
		References: refs,
	})
	if err != nil && currentRequired {
		return CodeContextResolveResult{}, err
	}
	if currentRequired {
		for _, required := range current {
			matched := false
			for _, item := range result.Items {
				if contextReferenceMatches(required, item.Reference) {
					matched = true
					break
				}
			}
			if !matched {
				return CodeContextResolveResult{}, ErrInvalidContextReference
			}
		}
	}
	return result, nil
}

func formatCodeContext(items []CodeContextItem) []string {
	if len(items) == 0 {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		content := strings.TrimSpace(item.Content)
		if content == "" {
			continue
		}
		ref := item.Reference
		title := strings.TrimSpace(item.Title)
		if title == "" {
			title = firstNonEmptyString(ref.Title, ref.RepositoryName, ref.RepositoryID)
		}
		attrs := ` type="` + xmlEscapeAttr(ref.Type) + `" repo="` + xmlEscapeAttr(ref.RepositoryID) + `"`
		if ref.Branch != "" {
			attrs += ` branch="` + xmlEscapeAttr(ref.Branch) + `"`
		}
		if ref.PageKey != "" {
			attrs += ` page="` + xmlEscapeAttr(ref.PageKey) + `"`
		}
		if item.Mode != "" {
			attrs += ` mode="` + xmlEscapeAttr(item.Mode) + `"`
		}
		if item.HitCount > 0 {
			attrs += ` hits="` + xmlEscapeAttr(fmt.Sprintf("%d", item.HitCount)) + `"`
		}
		result = append(result, `<repo`+attrs+` title="`+xmlEscapeAttr(title)+`">`+xmlEscapeText(content)+`</repo>`)
	}
	return result
}
