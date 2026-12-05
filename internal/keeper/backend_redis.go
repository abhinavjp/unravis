package keeper

import (
	"context"

	"api-audit-explorer/internal/redisconn"
)

// The saved Redis list. Like the SQL list it is held only here; the browser-facing record never carries the password.

func (b *Backend) redisList(_ context.Context, _ *Call) (any, error) {
	items, err := b.Redis.List()
	if items == nil && err == nil {
		items = []redisconn.Recent{}
	}
	return items, err
}

func (b *Backend) redisDescribe(_ context.Context, c *Call) (any, error) {
	var a IDArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	c.Record = a.ID
	items, err := b.Redis.List()
	if err != nil {
		return redisconn.Recent{}, err
	}
	for _, it := range items {
		if it.ID == a.ID {
			return it, nil
		}
	}
	return redisconn.Recent{}, redisconn.ErrNotFound
}

func (b *Backend) redisSave(_ context.Context, c *Call) (any, error) {
	var in redisconn.Input
	if err := c.Decode(&in); err != nil {
		return nil, err
	}
	rec, err := b.Redis.Save(in)
	c.Record = rec.ID
	return rec, err
}

func (b *Backend) redisDelete(_ context.Context, c *Call) (any, error) {
	var a IDArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	c.Record = a.ID
	return struct{}{}, b.Redis.Delete(a.ID)
}
