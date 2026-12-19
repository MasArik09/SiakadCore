package enrollment

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

const decrementQuotaLua = `
-- KEYS[1] = "krs:quota:{tenant_id}:{class_section_id}"
local remaining = tonumber(redis.call("GET", KEYS[1]))
if not remaining or remaining <= 0 then
    return 0
end
redis.call("DECR", KEYS[1])
return 1
`

// QuotaGatekeeper manages atomic seat reservations in Redis before hitting PostgreSQL locks.
type QuotaGatekeeper struct {
	client *goredis.Client
	script *goredis.Script
}

func NewQuotaGatekeeper(client *goredis.Client) *QuotaGatekeeper {
	return &QuotaGatekeeper{
		client: client,
		script: goredis.NewScript(decrementQuotaLua),
	}
}

func QuotaKey(tenantID, classSectionID uuid.UUID) string {
	return fmt.Sprintf("krs:quota:%s:%s", tenantID.String(), classSectionID.String())
}

func (g *QuotaGatekeeper) SetClassQuota(ctx context.Context, tenantID, classSectionID uuid.UUID, remaining int) error {
	if remaining < 0 {
		remaining = 0
	}
	return g.client.Set(ctx, QuotaKey(tenantID, classSectionID), remaining, 0).Err()
}

func (g *QuotaGatekeeper) TryDecrement(ctx context.Context, tenantID, classSectionID uuid.UUID) (bool, error) {
	res, err := g.script.Run(ctx, g.client, []string{QuotaKey(tenantID, classSectionID)}).Int()
	if err != nil {
		return false, err
	}
	return res == 1, nil
}

func (g *QuotaGatekeeper) Increment(ctx context.Context, tenantID, classSectionID uuid.UUID) error {
	return g.client.Incr(ctx, QuotaKey(tenantID, classSectionID)).Err()
}

// AcquireBatch attempts to reserve 1 seat for each sorted class section ID.
// If any reservation fails, all previously acquired seats are immediately rolled back.
func (g *QuotaGatekeeper) AcquireBatch(ctx context.Context, tenantID uuid.UUID, sortedIDs []uuid.UUID) (acquired []uuid.UUID, exhaustedID uuid.UUID, err error) {
	acquired = make([]uuid.UUID, 0, len(sortedIDs))
	for _, id := range sortedIDs {
		ok, runErr := g.TryDecrement(ctx, tenantID, id)
		if runErr != nil {
			g.ReleaseBatch(tenantID, acquired)
			return nil, uuid.Nil, runErr
		}
		if !ok {
			g.ReleaseBatch(tenantID, acquired)
			return nil, id, nil
		}
		acquired = append(acquired, id)
	}
	return acquired, uuid.Nil, nil
}

// ReleaseBatch restores previously decremented Redis seats using a detached short timeout
// so compensating rollbacks still run even if the caller's HTTP context was canceled.
func (g *QuotaGatekeeper) ReleaseBatch(tenantID uuid.UUID, ids []uuid.UUID) {
	if len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	pipe := g.client.Pipeline()
	for _, id := range ids {
		pipe.Incr(ctx, QuotaKey(tenantID, id))
	}
	_, _ = pipe.Exec(ctx)
}
