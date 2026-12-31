package productivity

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
	"uuid"

	"girdra.dev/girdra/internal/domain"
)

type ItemLinkKind string

const (
	ItemLinkRelated   ItemLinkKind = "related"
	ItemLinkBlocks    ItemLinkKind = "blocks"
	ItemLinkDuplicate ItemLinkKind = "duplicate"
	ItemLinkWeb       ItemLinkKind = "web"
)

// ItemLink is one canonical edge. Reciprocal item relations are projected from
// this record instead of being persisted twice.
type ItemLink struct {
	ID           string            `json:"id"`
	OwnerID      string            `json:"ownerId"`
	ItemID       string            `json:"itemId"`
	TargetItemID string            `json:"targetItemId,omitempty"`
	ItemTitle    string            `json:"-"`
	TargetTitle  string            `json:"-"`
	Kind         ItemLinkKind      `json:"kind"`
	URL          string            `json:"url,omitempty"`
	Title        string            `json:"title,omitempty"`
	Target       *ItemLinkItem     `json:"target,omitempty"`
	Inverse      bool              `json:"inverse,omitempty"`
	CreatesCycle bool              `json:"createsCycle,omitempty"`
	Version      uint64            `json:"version"`
	ArchivedAt   *time.Time        `json:"archivedAt,omitempty"`
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`
	History      []ItemLinkHistory `json:"history,omitempty"`
}

type ItemLinkHistory struct {
	LinkID string       `json:"linkId"`
	Kind   ItemLinkKind `json:"kind"`
	Action string       `json:"action"`
	Actor  string       `json:"actor"`
	At     time.Time    `json:"at"`
}

type ItemLinkItem struct {
	ID       string `json:"id"`
	PublicID string `json:"publicId,omitempty"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Archived bool   `json:"archived"`
}

type ItemLinkRepository interface {
	CreateItemLink(context.Context, ItemLink) error
	GetItemLink(context.Context, string, string) (ItemLink, error)
	ListItemLinks(context.Context, string, string) ([]ItemLink, error)
	ListItemLinkHistory(context.Context, string, string) ([]ItemLinkHistory, error)
	ListBlockingItemLinks(context.Context, string) ([]ItemLink, error)
	UpdateItemLink(context.Context, ItemLink, uint64) error
}

// ItemLinkCycleWriteRepository makes cycle validation and its write atomic.
// Implementations serialize mutations of one owner's dependency graph and run
// validate in the same transaction as the persisted edge.
type ItemLinkCycleWriteRepository interface {
	CreateItemLinkWithCycleCheck(context.Context, ItemLink, func(context.Context) error) error
	UpdateItemLinkWithCycleCheck(
		context.Context, ItemLink, uint64, func(context.Context) error,
	) error
}

func (s *OrganizationService) CreateItemLink(
	ctx context.Context, owner, itemID string, link ItemLink,
) (ItemLink, error) {
	parent, err := s.GetItem(ctx, owner, itemID)
	if err != nil {
		return ItemLink{}, err
	}

	if parent.IsArchived() {
		return ItemLink{}, domain.ErrNotFound
	}

	link, err = s.prepareItemLink(ctx, owner, itemID, link)
	if err != nil {
		return ItemLink{}, err
	}

	repository, err := s.itemLinkRepository()
	if err != nil {
		return ItemLink{}, err
	}

	if err = s.ensureUniqueItemLink(ctx, repository, owner, itemID, link, ""); err != nil {
		return ItemLink{}, err
	}

	now := s.clock.Now().UTC()

	if link.ItemID == "" {
		link.ItemID = itemID
	}

	link.ID, link.OwnerID = uuid.NewV7().String(), owner
	link.Title = strings.TrimSpace(link.Title)
	link.Version, link.CreatedAt, link.UpdatedAt = 1, now, now

	link.History = []ItemLinkHistory{{
		LinkID: link.ID, Kind: link.Kind, Action: "created", Actor: owner, At: now,
	}}
	if link.Kind == ItemLinkBlocks {
		guarded, ok := repository.(ItemLinkCycleWriteRepository)
		if !ok {
			return ItemLink{}, fmt.Errorf("%w: vérification atomique des dépendances indisponible", domain.ErrInvalid)
		}

		err = guarded.CreateItemLinkWithCycleCheck(
			ctx, link, func(checkCtx context.Context) error {
				return s.rejectItemLinkCycle(checkCtx, owner, link)
			},
		)
	} else {
		err = repository.CreateItemLink(ctx, link)
	}

	if err != nil {
		return ItemLink{}, err
	}

	links, err := s.ListItemLinks(ctx, owner, itemID)
	if err != nil {
		return ItemLink{}, err
	}

	for _, created := range links {
		if created.ID == link.ID {
			return created, nil
		}
	}

	return s.resolveItemLink(ctx, owner, link)
}

func (s *OrganizationService) prepareItemLink(
	ctx context.Context, owner, itemID string, link ItemLink,
) (ItemLink, error) {
	link.Title = strings.TrimSpace(link.Title)
	if len(link.Title) > 200 {
		return ItemLink{}, fmt.Errorf("%w: titre du lien trop long", domain.ErrInvalid)
	}

	if link.Kind == ItemLinkWeb {
		if err := validateItemLinkURL(link.URL); err != nil {
			return ItemLink{}, err
		}

		link.URL = canonicalItemLinkURL(link.URL)

		return link, nil
	}

	source, err := s.GetItem(ctx, owner, itemID)
	if err != nil {
		return ItemLink{}, err
	}

	target, err := s.GetItem(ctx, owner, link.TargetItemID)
	if err != nil {
		return ItemLink{}, err
	}

	if target.ID == itemID || target.IsArchived() {
		return ItemLink{}, fmt.Errorf("%w: cible de relation invalide", domain.ErrInvalid)
	}

	if link.Kind != ItemLinkRelated && link.Kind != ItemLinkBlocks && link.Kind != ItemLinkDuplicate {
		return ItemLink{}, fmt.Errorf("%w: type de relation invalide", domain.ErrInvalid)
	}

	link.ItemTitle, link.TargetTitle = source.Title, target.Title

	if link.Kind == ItemLinkBlocks && link.Inverse {
		link.ItemID, link.TargetItemID = link.TargetItemID, itemID
		link.ItemTitle, link.TargetTitle = link.TargetTitle, link.ItemTitle
	} else if (link.Kind == ItemLinkRelated || link.Kind == ItemLinkDuplicate) &&
		itemID > link.TargetItemID {
		link.ItemID, link.TargetItemID = link.TargetItemID, itemID
		link.ItemTitle, link.TargetTitle = link.TargetTitle, link.ItemTitle
	}

	return link, nil
}

func (s *OrganizationService) ensureUniqueItemLink(
	ctx context.Context,
	repository ItemLinkRepository,
	owner, itemID string,
	link ItemLink,
	excludeID string,
) error {
	existing, err := repository.ListItemLinks(ctx, owner, itemID)
	if err != nil {
		return err
	}

	targetID := link.TargetItemID
	if link.ItemID != "" && link.ItemID != itemID {
		targetID = link.ItemID
	}

	inverse := link.Kind == ItemLinkBlocks && link.ItemID != "" && link.ItemID != itemID
	for _, current := range existing {
		if current.ID == excludeID || current.Kind != link.Kind {
			continue
		}

		if link.Kind == ItemLinkWeb && canonicalItemLinkURL(current.URL) == link.URL {
			return fmt.Errorf("%w: lien déjà présent", domain.ErrConflict)
		}

		if link.Kind != ItemLinkWeb && current.TargetItemID == targetID &&
			(link.Kind != ItemLinkBlocks || current.Inverse == inverse) {
			return fmt.Errorf("%w: relation déjà présente", domain.ErrConflict)
		}
	}

	return nil
}

func (s *OrganizationService) ListItemLinks(
	ctx context.Context, owner, itemID string,
) ([]ItemLink, error) {
	_, err := s.GetItem(ctx, owner, itemID)
	if err != nil {
		return nil, err
	}

	repository, err := s.itemLinkRepository()
	if err != nil {
		return nil, err
	}

	links, err := repository.ListItemLinks(ctx, owner, itemID)
	if err != nil {
		return nil, err
	}

	for index := range links {
		links[index], err = s.resolveItemLink(ctx, owner, links[index])
		if err != nil {
			return nil, err
		}
	}

	return links, nil
}

func (s *OrganizationService) ListItemLinkHistory(
	ctx context.Context, owner, itemID string,
) ([]ItemLinkHistory, error) {
	if _, err := s.GetItem(ctx, owner, itemID); err != nil {
		return nil, err
	}

	repository, err := s.itemLinkRepository()
	if err != nil {
		return nil, err
	}

	return repository.ListItemLinkHistory(ctx, owner, itemID)
}

func (s *OrganizationService) UpdateItemLink(
	ctx context.Context, owner, itemID, linkID string, update ItemLink, version uint64,
) (ItemLink, error) {
	if err := s.ensureActiveItemLinkParent(ctx, owner, itemID); err != nil {
		return ItemLink{}, err
	}

	if version == 0 {
		return ItemLink{}, domain.ErrConflict
	}

	repository, err := s.itemLinkRepository()
	if err != nil {
		return ItemLink{}, err
	}

	current, err := repository.GetItemLink(ctx, owner, linkID)
	if err != nil {
		return ItemLink{}, err
	}

	if (current.ItemID != itemID && current.TargetItemID != itemID) || current.ArchivedAt != nil {
		return ItemLink{}, domain.ErrNotFound
	}

	if current.Version != version {
		return ItemLink{}, domain.ErrConflict
	}

	update, err = s.prepareUpdatedItemLink(ctx, owner, itemID, current, update)
	if err != nil {
		return ItemLink{}, err
	}

	if err = s.ensureUniqueItemLink(ctx, repository, owner, itemID, update, current.ID); err != nil {
		return ItemLink{}, err
	}

	if update.Kind == ItemLinkBlocks {
		guarded, ok := repository.(ItemLinkCycleWriteRepository)
		if !ok {
			return ItemLink{}, fmt.Errorf("%w: vérification atomique des dépendances indisponible", domain.ErrInvalid)
		}

		err = guarded.UpdateItemLinkWithCycleCheck(
			ctx, update, version, func(checkCtx context.Context) error {
				return s.rejectItemLinkCycle(checkCtx, owner, update)
			},
		)
	} else {
		err = repository.UpdateItemLink(ctx, update, version)
	}

	if err != nil {
		return ItemLink{}, err
	}

	return s.resolveItemLink(ctx, owner, update)
}

func (s *OrganizationService) prepareUpdatedItemLink(
	ctx context.Context, owner, itemID string, current, update ItemLink,
) (ItemLink, error) {
	update.Title = strings.TrimSpace(update.Title)
	if len(update.Title) > 200 {
		return ItemLink{}, fmt.Errorf("%w: titre du lien trop long", domain.ErrInvalid)
	}

	update.ID, update.OwnerID = current.ID, owner
	update.Version, update.CreatedAt = current.Version+1, current.CreatedAt
	update.UpdatedAt = s.clock.Now().UTC()

	update.History = append(append([]ItemLinkHistory(nil), current.History...), ItemLinkHistory{
		LinkID: current.ID, Kind: update.Kind, Action: "updated", Actor: owner, At: update.UpdatedAt,
	})
	if update.Kind == ItemLinkWeb {
		if current.ItemID != itemID {
			return ItemLink{}, domain.ErrNotFound
		}

		if err := validateItemLinkURL(update.URL); err != nil {
			return ItemLink{}, err
		}

		update.URL = canonicalItemLinkURL(update.URL)
		update.ItemID, update.TargetItemID = itemID, ""

		return update, nil
	}

	target, err := s.GetItem(ctx, owner, update.TargetItemID)
	if err != nil || target.IsArchived() || target.ID == itemID {
		return ItemLink{}, domain.ErrInvalid
	}

	if update.Kind != ItemLinkRelated && update.Kind != ItemLinkBlocks && update.Kind != ItemLinkDuplicate {
		return ItemLink{}, domain.ErrInvalid
	}

	source, err := s.GetItem(ctx, owner, itemID)
	if err != nil {
		return ItemLink{}, err
	}

	update.ItemTitle, update.TargetTitle = source.Title, target.Title

	switch {
	case update.Kind == ItemLinkBlocks && update.Inverse:
		update.ItemID, update.TargetItemID = update.TargetItemID, itemID
		update.ItemTitle, update.TargetTitle = update.TargetTitle, update.ItemTitle
	case update.Kind == ItemLinkRelated || update.Kind == ItemLinkDuplicate:
		update.ItemID = itemID
		if update.ItemID > update.TargetItemID {
			update.ItemID, update.TargetItemID = update.TargetItemID, update.ItemID
			update.ItemTitle, update.TargetTitle = update.TargetTitle, update.ItemTitle
		}
	default:
		update.ItemID = itemID
	}

	return update, nil
}

func (s *OrganizationService) ArchiveItemLink(
	ctx context.Context, owner, itemID, linkID string, version uint64,
) (ItemLink, error) {
	if err := s.ensureActiveItemLinkParent(ctx, owner, itemID); err != nil {
		return ItemLink{}, err
	}

	if version == 0 {
		return ItemLink{}, domain.ErrConflict
	}

	repository, err := s.itemLinkRepository()
	if err != nil {
		return ItemLink{}, err
	}

	link, err := repository.GetItemLink(ctx, owner, linkID)
	if err != nil {
		return ItemLink{}, err
	}

	if link.ItemID != itemID && link.TargetItemID != itemID {
		return ItemLink{}, domain.ErrNotFound
	}

	if link.Version != version || link.ArchivedAt != nil {
		return ItemLink{}, domain.ErrConflict
	}

	now := s.clock.Now().UTC()
	link.ArchivedAt, link.UpdatedAt = &now, now
	link.Version++

	link.History = append(append([]ItemLinkHistory(nil), link.History...), ItemLinkHistory{
		LinkID: link.ID, Kind: link.Kind, Action: "removed", Actor: owner, At: now,
	})
	if err = repository.UpdateItemLink(ctx, link, version); err != nil {
		return ItemLink{}, err
	}

	return s.resolveItemLink(ctx, owner, link)
}

func (s *OrganizationService) resolveItemLink(
	ctx context.Context, owner string, link ItemLink,
) (ItemLink, error) {
	if link.TargetItemID == "" {
		return link, nil
	}

	target, err := s.GetItem(ctx, owner, link.TargetItemID)
	if err != nil {
		title := link.TargetTitle
		if link.Inverse {
			title = link.ItemTitle
		}

		if title == "" {
			title = "Élément indisponible"
		}

		link.Target = &ItemLinkItem{ID: link.TargetItemID, Title: title, Archived: true}

		return link, nil
	}

	link.Target = &ItemLinkItem{
		ID: target.ID, PublicID: target.PublicID, Title: target.Title,
		Status: target.Status, Archived: target.IsArchived(),
	}

	return link, nil
}

func (s *OrganizationService) itemLinkRepository() (ItemLinkRepository, error) {
	repository, ok := s.repository.(ItemLinkRepository)
	if !ok {
		return nil, fmt.Errorf("%w: liens d'items indisponibles", domain.ErrInvalid)
	}

	return repository, nil
}

func (s *OrganizationService) ensureActiveItemLinkParent(
	ctx context.Context, owner, itemID string,
) error {
	item, err := s.GetItem(ctx, owner, itemID)
	if err != nil {
		return err
	}

	if item.IsArchived() {
		return domain.ErrNotFound
	}

	return nil
}

// rejectItemLinkCycle refuses a dependency that would make an item wait on
// itself, directly or through other items: such a chain could never start.
func (s *OrganizationService) rejectItemLinkCycle(
	ctx context.Context, owner string, candidate ItemLink,
) error {
	cycle, err := s.itemLinkCreatesCycle(ctx, owner, candidate)
	if err != nil {
		return err
	}

	if cycle {
		return fmt.Errorf("%w: cette dépendance créerait un cycle", domain.ErrInvalid)
	}

	return nil
}

func (s *OrganizationService) itemLinkCreatesCycle(
	ctx context.Context, owner string, candidate ItemLink,
) (bool, error) {
	repository, err := s.itemLinkRepository()
	if err != nil {
		return false, err
	}

	links, err := repository.ListBlockingItemLinks(ctx, owner)
	if err != nil {
		return false, err
	}

	adjacent := make(map[string][]string)

	for _, link := range links {
		if link.ID == candidate.ID {
			continue
		}

		adjacent[link.ItemID] = append(adjacent[link.ItemID], link.TargetItemID)
	}

	visited := map[string]bool{}

	pending := []string{candidate.TargetItemID}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]

		if current == candidate.ItemID {
			return true, nil
		}

		if visited[current] {
			continue
		}

		visited[current] = true
		pending = append(pending, adjacent[current]...)
	}

	return false, nil
}

func validateItemLinkURL(raw string) error {
	value, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || value == nil || len(raw) > 2048 ||
		(value.Scheme != "http" && value.Scheme != "https") ||
		value.Hostname() == "" || value.User != nil {
		return fmt.Errorf("%w: URL invalide (http ou https requis)", domain.ErrInvalid)
	}

	host := strings.ToLower(value.Hostname())
	if ip := net.ParseIP(host); ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) {
		return fmt.Errorf("%w: adresse réseau locale interdite", domain.ErrInvalid)
	}

	for key := range value.Query() {
		if containsSensitiveURLLabel(key) {
			return fmt.Errorf("%w: l’URL ne doit pas contenir de paramètre d’authentification", domain.ErrInvalid)
		}
	}

	if containsSensitiveURLLabel(value.Fragment) {
		return fmt.Errorf("%w: l’URL ne doit pas contenir de fragment sensible", domain.ErrInvalid)
	}

	return nil
}

func containsSensitiveURLLabel(value string) bool {
	label := strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(value))
	for _, marker := range []string{
		"token", "secret", "password", "key", "auth", "signature", "credential",
	} {
		if strings.Contains(label, marker) {
			return true
		}
	}

	return false
}

func canonicalItemLinkURL(raw string) string {
	value, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || value == nil {
		return strings.TrimSpace(raw)
	}

	value.Scheme = strings.ToLower(value.Scheme)
	value.Host = strings.ToLower(value.Host)

	value.RawQuery = value.Query().Encode()
	if value.Path != "/" {
		value.Path = strings.TrimSuffix(value.Path, "/")
	}

	return value.String()
}
