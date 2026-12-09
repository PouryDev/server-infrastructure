package application

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/PouryDev/server-infrastructure/manager/internal/domain"
)

type StorefrontRunner interface {
	Catalog(context.Context) (domain.StorefrontCatalog, error)
	Create(context.Context, domain.StorefrontSpec) (domain.StorefrontJob, error)
}
type StorefrontAudit interface {
	Record(context.Context, domain.Event) error
}
type Storefront struct {
	Runner StorefrontRunner
	Repo   StorefrontAudit
}

func (s *Storefront) Catalog(ctx context.Context) (domain.StorefrontCatalog, error) {
	return s.Runner.Catalog(ctx)
}
func (s *Storefront) Create(ctx context.Context, actor string, in domain.StorefrontSpec) (domain.StorefrontJob, error) {
	var zero domain.StorefrontJob
	if (in.SMSKey == "") != (in.SMSTemplate == "") {
		return zero, fmt.Errorf("provide both SMS credentials and template, or leave both empty for password login")
	}
	if len(in.SMSKey) > 1000 || len(in.SMSTemplate) > 100 || strings.ContainsAny(in.SMSKey+in.SMSTemplate, "\r\n") {
		return zero, fmt.Errorf("invalid SMS configuration")
	}
	if !regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}$`).MatchString(in.Name) || !regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$`).MatchString(in.Domain) || !regexp.MustCompile(`^[a-f0-9-]{36}$`).MatchString(in.Key) || len(in.Title) > 150 || strings.ContainsAny(in.Title, "\r\n") {
		return zero, fmt.Errorf("invalid storefront identity")
	}
	phone := regexp.MustCompile(`^\+989[0-9]{9}$`)
	if !phone.MatchString(in.OwnerPhone) || !phone.MatchString(in.AdminPhone) || in.OwnerPhone == in.AdminPhone {
		return zero, fmt.Errorf("enter distinct Iranian owner and admin phone numbers")
	}
	if in.Demo && !strings.HasSuffix(in.Domain, ".localhost") {
		return zero, fmt.Errorf("demo stores require a .localhost domain")
	}
	catalog, e := s.Runner.Catalog(ctx)
	if e != nil {
		return zero, e
	}
	if !slices.Contains(catalog.Images, in.Image) {
		return zero, fmt.Errorf("choose an available storefront image")
	}
	for _, m := range in.Modules {
		if !slices.ContainsFunc(catalog.Modules, func(module domain.StorefrontModule) bool { return module.ID == m }) {
			return zero, fmt.Errorf("unknown storefront module")
		}
	}
	if e = s.Repo.Record(ctx, domain.Event{Actor: actor, Project: in.Name, Action: "storefront.create", Outcome: "intent", Detail: "domain=" + in.Domain}); e != nil {
		return zero, e
	}
	return s.Runner.Create(ctx, in)
}
