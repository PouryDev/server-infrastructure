package web

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/PouryDev/storefront/internal/usecase/commerce"
)

type rankingFixture struct{ serviceFixture }

func (*rankingFixture) CatalogRanking(context.Context) ([]string, error) {
	return []string{"coat", "shirt"}, nil
}

func TestPublicCatalogRankingExposesOnlyProductIdentifiers(t *testing.T) {
	s := New(Server{App: commerce.New(&rankingFixture{}, nil, fixtureOrigin)})
	m := http.NewServeMux()
	s.rankingRoutes(m)
	w := request(t, m, http.MethodGet, "/api/catalog/ranking", "")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `["coat","shirt"]` {
		t.Fatalf("ranking response %d: %s", w.Code, w.Body.String())
	}
}
