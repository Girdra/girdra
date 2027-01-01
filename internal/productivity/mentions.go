package productivity

import (
	"context"
	"regexp"
	"slices"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

// A mention is written in a comment's Markdown as `@[Name](member:ID)`: the
// name keeps the text readable through the API, MCP or an export, and the ID
// (a household member, or OwnerAssignee for the owner) is what counts.
var commentMentionPattern = regexp.MustCompile(`@\[[^\]\n]*\]\(member:([A-Za-z0-9_-]{1,128})\)`)

const maxCommentMentions = 20

// CommentMentions lists the members a comment mentions, once each, in the
// order they first appear.
func CommentMentions(body string) []string {
	mentions := []string{}

	for _, match := range commentMentionPattern.FindAllStringSubmatch(body, -1) {
		if !slices.Contains(mentions, match[1]) {
			mentions = append(mentions, match[1])
		}
	}

	return mentions
}

// CommentMentionsNotifier checks the members mentioned in a comment and tells
// them.
type CommentMentionsNotifier interface {
	// CheckMentions refuses members that do not exist or cannot see the item.
	CheckMentions(ctx context.Context, item Item, added []string) error
	// MembersMentioned tells the newly mentioned members; it never fails the
	// comment.
	MembersMentioned(ctx context.Context, item Item, comment ItemComment, added []string)
}

// WithMentions checks and announces the members mentioned in comments.
// Without it, mentions are kept as written and nobody is told.
func (s *OrganizationService) WithMentions(mentions CommentMentionsNotifier) *OrganizationService {
	s.mentions = mentions

	return s
}

// checkMentions returns the members that body mentions and before did not,
// after checking that they may be told.
func (s *OrganizationService) checkMentions(ctx context.Context, item Item, before, body string) ([]string, error) {
	added := AddedAssignees(CommentMentions(before), CommentMentions(body))
	if len(added) > maxCommentMentions {
		return nil, message.MentionsLimit.As(domain.ErrInvalid, "max", maxCommentMentions)
	}

	if s.mentions == nil || len(added) == 0 {
		return nil, nil
	}

	if err := s.mentions.CheckMentions(ctx, item, added); err != nil {
		return nil, err
	}

	return added, nil
}

func (s *OrganizationService) announceMentions(ctx context.Context, item Item, comment ItemComment, added []string) {
	if s.mentions == nil || len(added) == 0 {
		return
	}

	s.mentions.MembersMentioned(ctx, item, comment, added)
}
