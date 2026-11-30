package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"socialcopy/internal/domain"
)

var (
	ErrNotFound        = errors.New("campaign not found")
	ErrChannelNotFound = errors.New("channel not found")
	ErrConflict        = errors.New("campaign revision conflict")
)

type fileData struct {
	Campaigns []domain.Campaign `json:"campaigns"`
}

type Store struct {
	mu        sync.RWMutex
	path      string
	campaigns map[string]domain.Campaign
}

func Open(path string) (*Store, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Store{path: path, campaigns: map[string]domain.Campaign{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read campaigns: %w", err)
	}
	var file fileData
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("decode campaigns: %w", err)
	}
	store := &Store{path: path, campaigns: make(map[string]domain.Campaign, len(file.Campaigns))}
	for _, campaign := range file.Campaigns {
		if campaign.ID == "" {
			return nil, fmt.Errorf("campaign has empty id")
		}
		store.campaigns[campaign.ID] = campaign
	}
	return store, nil
}

func (s *Store) List() []domain.CampaignSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]domain.CampaignSummary, 0, len(s.campaigns))
	for _, campaign := range s.campaigns {
		items = append(items, domain.CampaignSummary{
			ID:        campaign.ID,
			Title:     campaign.Title,
			Revision:  campaign.Revision,
			UpdatedAt: campaign.UpdatedAt,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
	return items
}

func (s *Store) Get(id string) (domain.Campaign, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	campaign, ok := s.campaigns[id]
	if !ok {
		return domain.Campaign{}, ErrNotFound
	}
	return cloneCampaign(campaign), nil
}

func (s *Store) Create(campaign domain.Campaign) (domain.Campaign, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.campaigns[campaign.ID]; exists {
		return domain.Campaign{}, fmt.Errorf("campaign %q already exists", campaign.ID)
	}
	updated := cloneCampaign(campaign)
	if err := s.persistWith(updated); err != nil {
		return domain.Campaign{}, err
	}
	s.campaigns[updated.ID] = updated
	return cloneCampaign(updated), nil
}

func (s *Store) Update(id string, expectedRevision int64, mutate func(*domain.Campaign) error) (domain.Campaign, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.campaigns[id]
	if !ok {
		return domain.Campaign{}, ErrNotFound
	}
	if expectedRevision > 0 && current.Revision != expectedRevision {
		return domain.Campaign{}, ErrConflict
	}
	updated := cloneCampaign(current)
	if err := mutate(&updated); err != nil {
		return domain.Campaign{}, err
	}
	updated.Revision = current.Revision + 1
	updated.UpdatedAt = time.Now().UTC()
	if err := s.persistWith(updated); err != nil {
		return domain.Campaign{}, err
	}
	s.campaigns[id] = updated
	return cloneCampaign(updated), nil
}

func (s *Store) persistWith(changed domain.Campaign) error {
	items := make([]domain.Campaign, 0, len(s.campaigns)+1)
	found := false
	for _, campaign := range s.campaigns {
		if campaign.ID == changed.ID {
			items = append(items, changed)
			found = true
		} else {
			items = append(items, campaign)
		}
	}
	if !found {
		items = append(items, changed)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].CreatedAt.Before(items[j].CreatedAt)
	})
	data, err := json.MarshalIndent(fileData{Campaigns: items}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode campaigns: %w", err)
	}
	data = append(data, '\n')
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".campaigns-*.json")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("write campaigns: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync campaigns: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close campaigns: %w", err)
	}
	if err := os.Rename(tempName, s.path); err != nil {
		return fmt.Errorf("replace campaigns: %w", err)
	}
	return nil
}

func cloneCampaign(campaign domain.Campaign) domain.Campaign {
	campaign.Facts = append([]domain.Fact(nil), campaign.Facts...)
	campaign.Variants = append([]domain.Variant(nil), campaign.Variants...)
	for i := range campaign.Variants {
		variant := &campaign.Variants[i]
		if variant.Check.Issues != nil {
			variant.Check.Issues = append([]domain.Issue{}, variant.Check.Issues...)
		}
	}
	if campaign.AngleReview.Details != nil {
		campaign.AngleReview.Details = append([]string{}, campaign.AngleReview.Details...)
	}
	return campaign
}
