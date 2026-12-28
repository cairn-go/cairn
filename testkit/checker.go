package testkit

import (
	"context"
	"sync"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/security"
)

// A Checker grants every permission to every signed-in user, until the test
// gives it real checks to make. Its zero value is ready to use.
type Checker struct {
	mu      sync.RWMutex
	checker authorization.Checker
}

var _ authorization.Checker = (*Checker)(nil)

// Use makes checker answer from now on, such as the real one, of the
// permission-management module.
func (c *Checker) Use(checker authorization.Checker) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.checker = checker
}

// GrantEverything ends what [Checker.Use] began.
func (c *Checker) GrantEverything() { c.Use(nil) }

// IsGranted implements [authorization.Checker].
func (c *Checker) IsGranted(ctx context.Context, name string) (bool, error) {
	c.mu.RLock()
	checker := c.checker
	c.mu.RUnlock()
	if checker != nil {
		return checker.IsGranted(ctx, name)
	}
	_, signedIn := security.CurrentUser(ctx)
	return signedIn, nil
}
