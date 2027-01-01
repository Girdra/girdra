// Package accounttest provides an in-memory account repository for tests.
package accounttest

import (
	"context"
	"sync"
	"time"

	"go.girdra.dev/girdra/internal/account"
	"go.girdra.dev/girdra/internal/domain"
)

// Repository is an account.Repository in memory.
type Repository struct {
	mu       sync.Mutex
	accounts map[string]account.Account
	links    map[string]account.Link
}

// NewRepository returns an empty repository.
func NewRepository() *Repository {
	return &Repository{accounts: map[string]account.Account{}, links: map[string]account.Link{}}
}

// Get reads an account.
func (r *Repository) Get(_ context.Context, email string) (account.Account, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	value, ok := r.accounts[email]
	if !ok {
		return account.Account{}, domain.ErrNotFound
	}

	return value, nil
}

// Create adds an account.
func (r *Repository) Create(_ context.Context, value account.Account) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.accounts[value.Email]; ok {
		return domain.ErrConflict
	}

	r.accounts[value.Email] = value

	return nil
}

// ReplacePasswordHash swaps a hash.
func (r *Repository) ReplacePasswordHash(_ context.Context, email, previous, next string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if value, ok := r.accounts[email]; ok && value.PasswordHash == previous {
		value.PasswordHash = next
		r.accounts[email] = value
	}

	return nil
}

// SetPassword creates or updates an account.
func (r *Repository) SetPassword(_ context.Context, email, hash string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.setPassword(email, hash, at)

	return nil
}

func (r *Repository) setPassword(email, hash string, at time.Time) {
	value, ok := r.accounts[email]
	if !ok {
		value = account.Account{Email: email, CreatedAt: at}
	}

	value.PasswordHash, value.PasswordChangedAt = hash, at
	r.accounts[email] = value
	r.dropLinks(email)
}

func (r *Repository) dropLinks(email string) {
	for hash, link := range r.links {
		if link.Email == email {
			delete(r.links, hash)
		}
	}
}

// Delete removes an account and its links.
func (r *Repository) Delete(_ context.Context, email string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.accounts, email)
	r.dropLinks(email)

	return nil
}

// CreateLink stores a link.
func (r *Repository) CreateLink(_ context.Context, value account.Link, replace bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if replace {
		r.dropLinks(value.Email)
	}

	r.links[value.TokenHash] = value

	return nil
}

// FindLink reads a valid link.
func (r *Repository) FindLink(_ context.Context, tokenHash string, now time.Time) (account.Link, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.findLink(tokenHash, now)
}

func (r *Repository) findLink(tokenHash string, now time.Time) (account.Link, error) {
	link, ok := r.links[tokenHash]
	if !ok || !now.Before(link.ExpiresAt) {
		return account.Link{}, domain.ErrNotFound
	}

	return link, nil
}

// RedeemLink consumes a valid link.
func (r *Repository) RedeemLink(
	_ context.Context,
	tokenHash, passwordHash string,
	now time.Time,
) (account.Link, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	link, err := r.findLink(tokenHash, now)
	if err != nil {
		return account.Link{}, err
	}

	r.setPassword(link.Email, passwordHash, now)

	return link, nil
}
