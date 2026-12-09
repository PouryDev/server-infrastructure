package commerce

import "context"

type catalogRanker interface {
	CatalogRanking(context.Context) ([]string, error)
}

func (s *Service) CatalogRanking(ctx context.Context) ([]string, error) {
	ranker, ok := s.repo.(catalogRanker)
	if !ok {
		return []string{}, nil
	}
	ids, err := ranker.CatalogRanking(ctx)
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []string{}
	}
	return ids, nil
}
