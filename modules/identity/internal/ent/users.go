package ent

import (
	"context"
	"slices"
	"uuid"

	"github.com/cairn-go/cairn/apperror"
	"github.com/cairn-go/cairn/entcore"
	"github.com/cairn-go/cairn/modules/identity/internal/domain"
	"github.com/cairn-go/cairn/modules/identity/internal/ent/gen"
	"github.com/cairn-go/cairn/modules/identity/internal/ent/gen/user"
	"github.com/cairn-go/cairn/modules/identity/internal/ent/gen/userrole"
	"github.com/cairn-go/cairn/modules/identity/shared"
)

// UserRepository implements the domain's interface of the same name.
type UserRepository struct {
	client *gen.Client
}

var _ domain.UserRepository = (*UserRepository)(nil)

// NewUserRepository returns the repository on the module's client.
func NewUserRepository(client *gen.Client) *UserRepository {
	return &UserRepository{client: client}
}

// Get returns a user.
func (r *UserRepository) Get(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	return existing(r.Find(ctx, id))
}

// Find looks for a user.
func (r *UserRepository) Find(ctx context.Context, id uuid.UUID) (*domain.User, bool, error) {
	return findUser(ctx, r.client.User.Query().Where(user.ID(entcore.ID(id))))
}

// Lock returns a user that nobody else can change meanwhile.
func (r *UserRepository) Lock(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	if err := entcore.RequireUnitOfWork(ctx); err != nil {
		return nil, err
	}
	return existing(findUser(ctx, r.client.User.Query().Where(user.ID(entcore.ID(id))).ForUpdate()))
}

// LockSubject looks for the user of an account.
func (r *UserRepository) LockSubject(ctx context.Context, subject string) (*domain.User, bool, error) {
	// There may be no row to lock: this lock is on the subject itself.
	if err := entcore.LockKey(ctx, r.client, "identity_users:"+subject); err != nil {
		return nil, false, err
	}
	return findUser(ctx, r.client.User.Query().Where(user.Subject(subject)).ForUpdate())
}

func findUser(ctx context.Context, query *gen.UserQuery) (*domain.User, bool, error) {
	row, err := query.WithRoles().Only(ctx)
	if gen.IsNotFound(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return toUser(row), true, nil
}

func existing(found *domain.User, ok bool, err error) (*domain.User, error) {
	if err == nil && !ok {
		err = userNotFound()
	}
	return found, err
}

// GetList returns one page of the users, with their roles.
func (r *UserRepository) GetList(ctx context.Context, filter, sorting string, skipCount, maxResultCount int) ([]*domain.User, int64, error) {
	order, err := entcore.Sort[user.OrderOption](sorting, "name", map[string]string{
		"name":      user.FieldName,
		"email":     user.FieldEmail,
		"createdAt": user.FieldCreatedAt,
	})
	if err != nil {
		return nil, 0, err
	}
	query := r.client.User.Query().WithRoles().Order(order...)
	if filter != "" {
		query.Where(user.Or(user.NameContainsFold(filter), user.EmailContainsFold(filter)))
	}
	rows, total, err := entcore.Page(ctx, query, skipCount, maxResultCount)
	if err != nil {
		return nil, 0, err
	}
	users := make([]*domain.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, toUser(row))
	}
	return users, total, nil
}

// GetLookup returns the users with these ids, without reading their roles.
func (r *UserRepository) GetLookup(ctx context.Context, ids []uuid.UUID) ([]domain.UserLookup, error) {
	// Each id once, as the rows found.
	ids = slices.Clone(ids)
	slices.SortFunc(ids, uuid.UUID.Compare)
	ids = slices.Compact(ids)
	rows, err := r.client.User.Query().Where(user.IDIn(toEntIDs(ids)...)).All(ctx)
	if err == nil && len(rows) < len(ids) {
		err = userNotFound()
	}
	if err != nil {
		return nil, err
	}
	users := make([]domain.UserLookup, 0, len(rows))
	for _, row := range rows {
		users = append(users, domain.UserLookup{ID: uuid.UUID(row.ID), Name: row.Name, Email: row.Email})
	}
	return users, nil
}

// Insert adds a user with their roles.
func (r *UserRepository) Insert(ctx context.Context, added *domain.User) error {
	create := r.client.User.Create().
		SetID(entcore.ID(added.ID())).
		SetSubject(added.Subject()).
		SetName(added.Name()).
		SetEmail(added.Email())
	if err := entcore.SetAudit(create.Mutation(), &added.Audit); err != nil {
		return err
	}
	if err := create.Exec(ctx); err != nil {
		return err
	}
	return r.saveRoles(ctx, added)
}

// Update saves a user, and of their roles only what changed.
func (r *UserRepository) Update(ctx context.Context, changed *domain.User) error {
	id := entcore.ID(changed.ID())
	update := r.client.User.UpdateOneID(id).SetName(changed.Name()).SetEmail(changed.Email())
	if err := entcore.SetAudit(update.Mutation(), &changed.Audit); err != nil {
		return err
	}
	if err := update.Exec(ctx); gen.IsNotFound(err) {
		return userNotFound()
	} else if err != nil {
		return err
	}

	return r.saveRoles(ctx, changed)
}

// RemoveRole takes a role from every user.
func (r *UserRepository) RemoveRole(ctx context.Context, roleID uuid.UUID) error {
	_, err := r.client.UserRole.Delete().Where(userrole.RoleID(entcore.ID(roleID))).Exec(ctx)
	return err
}

func (r *UserRepository) saveRoles(ctx context.Context, saved *domain.User) error {
	id := entcore.ID(saved.ID())
	added, removed := saved.TakeRoleChanges()
	if len(removed) > 0 {
		if _, err := r.client.UserRole.Delete().Where(userrole.UserID(id), userrole.RoleIDIn(toEntIDs(removed)...)).Exec(ctx); err != nil {
			return err
		}
	}
	creates := make([]*gen.UserRoleCreate, 0, len(added))
	for _, roleID := range added {
		// The id of the row means nothing to the domain: ent wants one.
		creates = append(creates, r.client.UserRole.Create().
			SetID(entcore.ID(uuid.NewV7())).SetUserID(id).SetRoleID(entcore.ID(roleID)))
	}
	return r.client.UserRole.CreateBulk(creates...).Exec(ctx)
}

func userNotFound() error {
	return apperror.New(apperror.NotFound, shared.CodeUserNotFound, "there is no such user")
}

func toUser(row *gen.User) *domain.User {
	roleIDs := make([]uuid.UUID, 0, len(row.Edges.Roles))
	for _, one := range row.Edges.Roles {
		roleIDs = append(roleIDs, uuid.UUID(one.RoleID))
	}
	return domain.RestoreUser(uuid.UUID(row.ID), row.Subject, row.Name, row.Email, roleIDs, toUserAudit(row))
}
