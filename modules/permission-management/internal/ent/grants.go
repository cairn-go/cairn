package ent

import (
	"context"
	"fmt"
	"uuid"

	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/modules/permission-management/internal/domain"
	"github.com/cairn-go/cairn/modules/permission-management/internal/ent/gen"
	"github.com/cairn-go/cairn/modules/permission-management/internal/ent/gen/grant"
	"github.com/cairn-go/cairn/modules/permission-management/internal/ent/gen/predicate"
)

// GrantsRepository implements the domain's interface of the same name.
type GrantsRepository struct {
	client *gen.Client
}

var _ domain.GrantsRepository = (*GrantsRepository)(nil)

// NewGrantsRepository returns the repository on the module's client.
func NewGrantsRepository(client *gen.Client) *GrantsRepository {
	return &GrantsRepository{client: client}
}

// GetMany returns the grants of each holder.
func (r *GrantsRepository) GetMany(ctx context.Context, holders []domain.Holder) ([]*domain.Grants, error) {
	if len(holders) == 0 {
		return nil, nil
	}
	anyHolder := make([]predicate.Grant, 0, len(holders))
	for _, holder := range holders {
		anyHolder = append(anyHolder, heldBy(holder))
	}
	rows, err := r.client.Grant.Query().Where(grant.Or(anyHolder...)).All(ctx)
	if err != nil {
		return nil, err
	}
	type key struct {
		providerName string
		providerKey  uuid.UUID
	}
	names := make(map[key][]string, len(holders))
	for _, row := range rows {
		k := key{row.ProviderName, uuid.UUID(row.ProviderKey)}
		names[k] = append(names[k], row.Name)
	}
	grants := make([]*domain.Grants, 0, len(holders))
	for _, holder := range holders {
		grants = append(grants, domain.RestoreGrants(holder, names[key{holder.ProviderName(), holder.ProviderKey()}]))
	}
	return grants, nil
}

// Lock returns grants that nobody else can change meanwhile.
func (r *GrantsRepository) Lock(ctx context.Context, holder domain.Holder) (*domain.Grants, error) {
	// There may be no row to lock: this lock is on the holder itself.
	key := fmt.Sprintf("permission_management_grants:%s:%s", holder.ProviderName(), holder.ProviderKey())
	if err := entcore.LockKey(ctx, r.client, key); err != nil {
		return nil, err
	}
	grants, err := r.GetMany(ctx, []domain.Holder{holder})
	if err != nil {
		return nil, err
	}
	return grants[0], nil
}

// Update saves what changed.
func (r *GrantsRepository) Update(ctx context.Context, changed *domain.Grants) error {
	granted, revoked := changed.TakeChanges()
	holder := changed.Holder()
	if len(revoked) > 0 {
		if _, err := r.client.Grant.Delete().Where(heldBy(holder), grant.NameIn(revoked...)).Exec(ctx); err != nil {
			return err
		}
	}
	creates := make([]*gen.GrantCreate, 0, len(granted))
	for _, name := range granted {
		// The id of the row means nothing to the domain: ent wants one.
		creates = append(creates, r.client.Grant.Create().
			SetID(entcore.ID(uuid.NewV7())).
			SetProviderName(holder.ProviderName()).
			SetProviderKey(entcore.ID(holder.ProviderKey())).
			SetName(name))
	}
	return r.client.Grant.CreateBulk(creates...).Exec(ctx)
}

// Delete deletes all the grants of a holder.
func (r *GrantsRepository) Delete(ctx context.Context, holder domain.Holder) error {
	_, err := r.client.Grant.Delete().Where(heldBy(holder)).Exec(ctx)
	return err
}

func heldBy(holder domain.Holder) predicate.Grant {
	return grant.And(grant.ProviderName(holder.ProviderName()), grant.ProviderKey(entcore.ID(holder.ProviderKey())))
}
