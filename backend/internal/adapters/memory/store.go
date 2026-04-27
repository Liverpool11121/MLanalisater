package memory

import (
	"context"
	"fmt"
	"sync"

	"github.com/mlanalisator/backend/internal/domain"
)

type Store struct {
	mu         sync.RWMutex
	properties map[string]domain.Property
	valuations map[string]domain.ValuationResult
	jobs       map[string]domain.Job
	listings   map[string]domain.MarketListing
}

func NewStore() *Store {
	return &Store{
		properties: map[string]domain.Property{},
		valuations: map[string]domain.ValuationResult{},
		jobs:       map[string]domain.Job{},
		listings:   map[string]domain.MarketListing{},
	}
}

func (s *Store) SaveProperty(_ context.Context, property domain.Property) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.properties[property.ID] = property
	return nil
}

func (s *Store) GetProperty(_ context.Context, id string) (domain.Property, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	property, ok := s.properties[id]
	if !ok {
		return domain.Property{}, fmt.Errorf("%w: property", domain.ErrNotFound)
	}

	return property, nil
}

func (s *Store) SaveValuation(_ context.Context, valuation domain.ValuationResult) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.valuations[valuation.ID] = valuation
	return nil
}

func (s *Store) GetValuation(_ context.Context, id string) (domain.ValuationResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	valuation, ok := s.valuations[id]
	if !ok {
		return domain.ValuationResult{}, fmt.Errorf("%w: valuation", domain.ErrNotFound)
	}

	return valuation, nil
}

func (s *Store) SaveJob(_ context.Context, job domain.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if job.ResultValuationIDs == nil {
		job.ResultValuationIDs = []string{}
	}
	s.jobs[job.ID] = job
	return nil
}

func (s *Store) UpdateJob(_ context.Context, job domain.Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if job.ResultValuationIDs == nil {
		job.ResultValuationIDs = []string{}
	}
	s.jobs[job.ID] = job
	return nil
}

func (s *Store) GetJob(_ context.Context, id string) (domain.Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	job, ok := s.jobs[id]
	if !ok {
		return domain.Job{}, fmt.Errorf("%w: job", domain.ErrNotFound)
	}

	return job, nil
}

func (s *Store) ListJobsByStatus(_ context.Context, status domain.JobStatus, limit int) ([]domain.Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	jobs := make([]domain.Job, 0)
	for _, job := range s.jobs {
		if job.Status == status {
			jobs = append(jobs, job)
			if limit > 0 && len(jobs) >= limit {
				break
			}
		}
	}

	return jobs, nil
}

func (s *Store) UpsertMarketListings(_ context.Context, listings []domain.MarketListing) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, listing := range listings {
		s.listings[listing.ListingID] = listing
	}
	return nil
}

func (s *Store) FindCandidatePool(
	_ context.Context,
	valuationType domain.ValuationType,
	property domain.Property,
	limit int,
) ([]domain.MarketListing, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	candidates := make([]domain.MarketListing, 0)
	for _, listing := range s.listings {
		if listing.ValuationType != valuationType {
			continue
		}
		if listing.ListingPrice == nil {
			continue
		}
		if valuationType == domain.ValuationTypeResidential && property.PropertyType != nil && listing.PropertyType != nil && *property.PropertyType != *listing.PropertyType {
			continue
		}
		if valuationType == domain.ValuationTypeCommercial && property.CommercialSubtype != nil && listing.CommercialSubtype != nil && *property.CommercialSubtype != *listing.CommercialSubtype {
			continue
		}
		candidates = append(candidates, listing)
		if limit > 0 && len(candidates) >= limit {
			break
		}
	}

	return candidates, nil
}
