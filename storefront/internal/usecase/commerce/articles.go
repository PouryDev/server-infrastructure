package commerce

import (
	"context"
	"github.com/PouryDev/storefront/internal/domain/shop"
)

type articleReader interface {
	Articles(context.Context) ([]shop.Article, error)
	Article(context.Context, string) (shop.Article, error)
}
type seoReader interface {
	SEOCounts(context.Context) (shop.SEOCounts, error)
	SEOItems(context.Context, string, int, int) ([]shop.SEOItem, error)
}

func (s *Service) Articles(ctx context.Context) ([]shop.Article, error) {
	if repo, ok := s.repo.(articleReader); ok {
		return repo.Articles(ctx)
	}
	return []shop.Article{}, nil
}
func (s *Service) Article(ctx context.Context, slug string) (shop.Article, error) {
	if repo, ok := s.repo.(articleReader); ok {
		return repo.Article(ctx, slug)
	}
	return shop.Article{}, shop.ErrNotFound
}
func (s *Service) SEOCounts(ctx context.Context) (shop.SEOCounts, error) {
	if repo, ok := s.repo.(seoReader); ok {
		return repo.SEOCounts(ctx)
	}
	return shop.SEOCounts{}, nil
}
func (s *Service) SEOItems(ctx context.Context, kind string, offset, limit int) ([]shop.SEOItem, error) {
	if limit < 1 || limit > 5000 || offset < 0 {
		return nil, shop.ErrInvalid
	}
	if repo, ok := s.repo.(seoReader); ok {
		return repo.SEOItems(ctx, kind, offset, limit)
	}
	return []shop.SEOItem{}, nil
}
