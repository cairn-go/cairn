package ent

import (
	"context"
	"slices"
	"uuid"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/modules/identity/internal/domain"
	"github.com/cairn-go/cairn/modules/identity/internal/ent/gen"
	"github.com/cairn-go/cairn/modules/identity/internal/ent/gen/role"
	"github.com/cairn-go/cairn/modules/identity/shared"
	"github.com/cairn-go/cairn/uow"
)

// RoleRepository implements the domain's interface of the same name.
type RoleRepository struct {
	client *gen.Client
}

var _ domain.RoleRepository = (*RoleRepository)(nil)

// NewRoleRepository returns the repository on the module's client.
func NewRoleRepository(client *gen.Client) *RoleRepository {
	return &RoleRepository{client: client}
}

// Get returns a role.
func (r *RoleRepository) Get(ctx context.Context, id uuid.UUID) (*domain.Role, error) {
	found, ok, err := r.Find(ctx, id)
	if err == nil && !ok {
		err = roleNotFound()
	}
	return found, err
}

// Find looks for a role.
func (r *RoleRepository) Find(ctx context.Context, id uuid.UUID) (*domain.Role, bool, error) {
	return findRole(ctx, r.client.Role.Query().Where(role.ID(entcore.ID(id))))
}

// FindAdmin looks for the role admin.
func (r *RoleRepository) FindAdmin(ctx context.Context) (*domain.Role, bool, error) {
	return findRole(ctx, r.client.Role.Query().Where(role.Name(shared.AdminRoleName), role.IsStatic(true)))
}

func findRole(ctx context.Context, query *gen.RoleQuery) (*domain.Role, bool, error) {
	row, err := query.Only(ctx)
	if gen.IsNotFound(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return toRole(row), true, nil
}

// GetList returns every role.
func (r *RoleRepository) GetList(ctx context.Context) ([]*domain.Role, error) {
	rows, err := r.client.Role.Query().Order(role.ByNormalizedName()).All(ctx)
	if err != nil {
		return nil, err
	}
	return toRoles(rows), nil
}

// LockMany keeps roles as they are.
func (r *RoleRepository) LockMany(ctx context.Context, ids []uuid.UUID) error {
	if err := entcore.RequireUnitOfWork(ctx); err != nil {
		return err
	}
	// Each id once, as the rows found, and always in the same order.
	ids = slices.Clone(ids)
	slices.SortFunc(ids, uuid.UUID.Compare)
	ids = slices.Compact(ids)
	rows, err := r.client.Role.Query().Where(role.IDIn(toEntIDs(ids)...)).Order(role.ByID()).ForShare().All(ctx)
	if err == nil && len(rows) < len(ids) {
		err = roleNotFound()
	}
	return err
}

// Insert adds a role.
func (r *RoleRepository) Insert(ctx context.Context, added *domain.Role) error {
	create := r.client.Role.Create().
		SetID(entcore.ID(added.ID())).
		SetName(added.Name()).
		SetNormalizedName(added.NormalizedName()).
		SetIsStatic(added.IsStatic())
	if err := entcore.SetAudit(create.Mutation(), &added.Audit); err != nil {
		return err
	}
	if err := create.Exec(ctx); err != nil {
		return refusedRole(err)
	}
	return uow.AddEvents(ctx, added.TakeEvents()...)
}

// Update saves a role.
func (r *RoleRepository) Update(ctx context.Context, changed *domain.Role) error {
	update := r.client.Role.UpdateOneID(entcore.ID(changed.ID())).
		SetName(changed.Name()).
		SetNormalizedName(changed.NormalizedName())
	if err := entcore.SetAudit(update.Mutation(), &changed.Audit); err != nil {
		return err
	}
	if err := update.Exec(ctx); err != nil {
		return refusedRole(err)
	}
	return uow.AddEvents(ctx, changed.TakeEvents()...)
}

// Delete deletes the row, unless another request already did.
func (r *RoleRepository) Delete(ctx context.Context, deleted *domain.Role) error {
	if _, err := r.client.Role.Delete().Where(role.ID(entcore.ID(deleted.ID()))).Exec(ctx); err != nil {
		return err
	}
	return uow.AddEvents(ctx, deleted.TakeEvents()...)
}

// refusedRole gives the module's own errors to the failures a user can cause.
func refusedRole(err error) error {
	switch {
	case gen.IsNotFound(err):
		return roleNotFound()
	case entcore.Violates(err, "identity_roles_normalized_name"):
		return apperror.New(apperror.Conflict, shared.CodeRoleNameTaken, "another role has this name").Wrap(err)
	default:
		return err
	}
}

func roleNotFound() error {
	return apperror.New(apperror.NotFound, shared.CodeRoleNotFound, "there is no such role")
}

func toRoles(rows []*gen.Role) []*domain.Role {
	roles := make([]*domain.Role, 0, len(rows))
	for _, row := range rows {
		roles = append(roles, toRole(row))
	}
	return roles
}

func toRole(row *gen.Role) *domain.Role {
	return domain.RestoreRole(uuid.UUID(row.ID), row.Name, row.IsStatic, toRoleAudit(row))
}
