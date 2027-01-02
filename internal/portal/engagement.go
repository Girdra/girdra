package portal

import (
	"context"
	"slices"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

const (
	// engagementsPerHour limits the votes and reactions one visitor can add or remove.
	engagementsPerHour = 60
	// engagementLimiterPrefix keeps these limits apart from those of requests and comments.
	engagementLimiterPrefix = "engage:"
)

// EngagementKind tells a vote from a reaction.
type EngagementKind string

const (
	KindVote     EngagementKind = "vote"
	KindReaction EngagementKind = "reaction"
)

// ReactionSet is the fixed set of reactions. Anything else is refused, so the
// portal never shows free text or arbitrary symbols chosen by a visitor.
var ReactionSet = []string{"👍", "❤️", "🎉", "🚀", "👀"}

// Engagement is the mark of one visitor on a target: a vote on an item, or one
// emoji on an item or a comment. Its ID is derived from what it marks, so the
// store refuses a second one by itself, even when two calls race.
type Engagement struct {
	ID        string
	Kind      EngagementKind
	ItemID    string
	TargetID  string
	VisitorID string
	Emoji     string
	CreatedAt time.Time
}

// engagementID is the identity of a mark: one per visitor, target and emoji.
func engagementID(kind EngagementKind, targetID, visitorID, emoji string) string {
	return string(kind) + "|" + targetID + "|" + visitorID + "|" + emoji
}

// EngagementStore keeps the votes and the reactions.
type EngagementStore interface {
	// Add stores the mark. It reports false, without an error, when the same
	// mark already exists.
	Add(ctx context.Context, owner string, value Engagement) (bool, error)
	// Remove deletes a mark and reports whether there was one.
	Remove(ctx context.Context, owner, id string) (bool, error)
	// VoteCounts counts the votes of the given items. An item without a vote is absent.
	VoteCounts(ctx context.Context, owner string, itemIDs []string) (map[string]int, error)
	// VotesOf returns the items, among the given ones, that the visitor voted for.
	VotesOf(ctx context.Context, owner, visitorID string, itemIDs []string) ([]string, error)
	// ReactionsOf returns every reaction on an item and on the comments of its thread.
	ReactionsOf(ctx context.Context, owner, itemID string) ([]Engagement, error)
	// TopVotes returns the vote counts of every item that has one.
	TopVotes(ctx context.Context, owner string) (map[string]int, error)
}

// EnableEngagement turns the votes and the reactions on.
func (s *Service) EnableEngagement(store EngagementStore) {
	s.engagement = store
	if s.addresses == nil {
		s.addresses = &addressLimiter{}
	}
}

// Voter is the identity that votes or reacts.
type Voter struct{ ID string }

// VoteState is the votes of one item, as the portal shows them.
type VoteState struct {
	Votes int
	Voted bool
}

// annotate fills the computed count of votes of the items of a page.
func (s *Service) annotate(ctx context.Context, owner string, items []PublicItem) ([]PublicItem, error) {
	if s.engagement == nil || len(items) == 0 {
		return items, nil
	}

	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}

	counts, err := s.engagement.VoteCounts(ctx, owner, ids)
	if err != nil {
		return nil, err
	}

	for i := range items {
		items[i].Votes = counts[items[i].ID]
	}

	return items, nil
}

// MarkVoted sets which items the visitor voted for.
func (s *Service) MarkVoted(ctx context.Context, owner, visitorID string, items []PublicItem) ([]PublicItem, error) {
	if s.engagement == nil || visitorID == "" || len(items) == 0 {
		return items, nil
	}

	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}

	voted, err := s.engagement.VotesOf(ctx, owner, visitorID, ids)
	if err != nil {
		return nil, err
	}

	for i := range items {
		items[i].Voted = slices.Contains(voted, items[i].ID)
	}

	return items, nil
}

// votableItem finds the item that a visitor may vote for: a published item of
// a list that takes requests.
func (s *Service) votableItem(ctx context.Context, owner, itemID string) error {
	if s.engagement == nil {
		return domain.ErrNotFound
	}

	item, err := s.catalog.GetItem(ctx, owner, itemID)
	if err != nil {
		return domain.ErrNotFound
	}

	list, setting, err := s.published(ctx, owner, item.ListID)
	if err != nil || !setting.itemVisible(list, item) {
		return domain.ErrNotFound
	}

	if !setting.AcceptRequests {
		return message.PortalVotesClosed.As(domain.ErrNotFound)
	}

	return nil
}

func (s *Service) allowEngagement(who Voter) error {
	if !s.addresses.allow(engagementLimiterPrefix+who.ID, s.now().UTC(), engagementsPerHour) {
		return message.PortalRateLimited.As(domain.ErrRateLimited)
	}

	return nil
}

// Vote adds the vote of a visitor to an item. Voting twice changes nothing.
func (s *Service) Vote(ctx context.Context, owner string, who Voter, itemID string) (VoteState, error) {
	if err := s.votableItem(ctx, owner, itemID); err != nil {
		return VoteState{}, err
	}

	if err := s.allowEngagement(who); err != nil {
		return VoteState{}, err
	}

	_, err := s.engagement.Add(ctx, owner, Engagement{
		ID:   engagementID(KindVote, itemID, who.ID, ""),
		Kind: KindVote, ItemID: itemID, TargetID: itemID, VisitorID: who.ID, CreatedAt: s.now().UTC(),
	})
	if err != nil {
		return VoteState{}, err
	}

	return s.voteState(ctx, owner, who.ID, itemID)
}

// Unvote takes the vote of a visitor back.
func (s *Service) Unvote(ctx context.Context, owner string, who Voter, itemID string) (VoteState, error) {
	if err := s.votableItem(ctx, owner, itemID); err != nil {
		return VoteState{}, err
	}

	if err := s.allowEngagement(who); err != nil {
		return VoteState{}, err
	}

	if _, err := s.engagement.Remove(ctx, owner, engagementID(KindVote, itemID, who.ID, "")); err != nil {
		return VoteState{}, err
	}

	return s.voteState(ctx, owner, who.ID, itemID)
}

func (s *Service) voteState(ctx context.Context, owner, visitorID, itemID string) (VoteState, error) {
	counts, err := s.engagement.VoteCounts(ctx, owner, []string{itemID})
	if err != nil {
		return VoteState{}, err
	}

	voted, err := s.engagement.VotesOf(ctx, owner, visitorID, []string{itemID})
	if err != nil {
		return VoteState{}, err
	}

	return VoteState{Votes: counts[itemID], Voted: slices.Contains(voted, itemID)}, nil
}

// ReactionCount is one emoji on one target, with how many visitors used it.
type ReactionCount struct {
	TargetID string
	Emoji    string
	Count    int
	Mine     bool
}

// Reactions returns the reactions on a published item and on its public thread.
// The visitor may be empty: the counts are public, "mine" is not.
func (s *Service) Reactions(ctx context.Context, owner, visitorID, itemID string) ([]ReactionCount, error) {
	if s.engagement == nil {
		return nil, domain.ErrNotFound
	}

	if _, err := s.Item(ctx, owner, itemID); err != nil {
		return nil, err
	}

	values, err := s.engagement.ReactionsOf(ctx, owner, itemID)
	if err != nil {
		return nil, err
	}

	return countReactions(values, visitorID), nil
}

func countReactions(values []Engagement, visitorID string) []ReactionCount {
	type key struct{ target, emoji string }

	index := map[key]int{}
	out := []ReactionCount{}

	for _, value := range values {
		k := key{value.TargetID, value.Emoji}

		i, ok := index[k]
		if !ok {
			i = len(out)
			index[k] = i

			out = append(out, ReactionCount{TargetID: value.TargetID, Emoji: value.Emoji})
		}

		out[i].Count++

		if visitorID != "" && value.VisitorID == visitorID {
			out[i].Mine = true
		}
	}

	return out
}

// reactionTarget checks that the target is the item or a live comment of its public thread.
func (s *Service) reactionTarget(ctx context.Context, owner, itemID, targetID string) error {
	if s.engagement == nil || s.comments == nil {
		return domain.ErrNotFound
	}

	item, err := s.catalog.GetItem(ctx, owner, itemID)
	if err != nil {
		return domain.ErrNotFound
	}

	list, setting, err := s.published(ctx, owner, item.ListID)
	if err != nil || !setting.itemVisible(list, item) {
		return domain.ErrNotFound
	}

	if !setting.AcceptComments && !setting.AcceptRequests {
		return message.PortalCommentsClosed.As(domain.ErrNotFound)
	}

	if targetID == itemID {
		return nil
	}

	comments, err := s.comments.ListPublicComments(ctx, owner, itemID)
	if err != nil {
		return err
	}

	for _, value := range comments {
		if value.ID == targetID && value.IsPublic() && !value.IsArchived() {
			return nil
		}
	}

	return domain.ErrNotFound
}

// React adds or removes the reaction of a visitor on an item or on a comment.
func (s *Service) React(
	ctx context.Context,
	owner string,
	who Voter,
	itemID, targetID, emoji string,
	active bool,
) error {
	if !slices.Contains(ReactionSet, emoji) {
		return message.PortalReactionInvalid.As(domain.ErrInvalid)
	}

	if err := s.reactionTarget(ctx, owner, itemID, targetID); err != nil {
		return err
	}

	if err := s.allowEngagement(who); err != nil {
		return err
	}

	id := engagementID(KindReaction, targetID, who.ID, emoji)

	if !active {
		_, err := s.engagement.Remove(ctx, owner, id)

		return err
	}

	_, err := s.engagement.Add(ctx, owner, Engagement{
		ID: id, Kind: KindReaction, ItemID: itemID, TargetID: targetID, VisitorID: who.ID,
		Emoji: emoji, CreatedAt: s.now().UTC(),
	})

	return err
}

// VoteTotals is the count of votes of every voted item, for the team. The count
// is computed from the votes: nobody sets it.
func (s *Service) VoteTotals(ctx context.Context, owner string) (map[string]int, error) {
	if s.engagement == nil {
		return map[string]int{}, nil
	}

	return s.engagement.TopVotes(ctx, owner)
}
