package keeper

import "context"

// kindSecret words the errors of the typed-secret hand-over: it is not a saved list, so it takes the plain "invalid" wording.
const kindSecret = kindBB

// SecretHandover is a typed secret the keeper holds for the Blackbox helper: the one-time id and the keeper's pipe name. Neither holds
// any part of the secret.
type SecretHandover struct {
	ID   string
	Pipe string
}

// HandoverSecret has the keeper keep a typed secret (kind "redis": a user name, which may be empty, and a password) for the Blackbox
// helper, which fetches it once over the keeper's pipe. End the set-up with RevokeSecretHandover.
func (c *Client) HandoverSecret(ctx context.Context, kind, user, password string) (SecretHandover, error) {
	return c.handoverSecret(ctx, SecretHandoverArgs{Kind: kind, User: user, Password: password})
}

// HandoverRedisSecret binds a typed Redis password to the other server it was typed for; the helper refuses it for any
// other address, and for this machine.
func (c *Client) HandoverRedisSecret(ctx context.Context, address, user, password string) (SecretHandover, error) {
	return c.handoverSecret(ctx, SecretHandoverArgs{Kind: "redis", User: user, Password: password, Address: address})
}

// HandoverMongoSecret binds a typed Mongo login to the canonical endpoint and settings the helper will use.
func (c *Client) HandoverMongoSecret(ctx context.Context, address, user, password string, settings MongoHandoverSettings) (SecretHandover, error) {
	return c.handoverSecret(ctx, SecretHandoverArgs{Kind: "mongo", User: user, Password: password, Address: address, MongoHandoverSettings: &settings})
}

func (c *Client) handoverSecret(ctx context.Context, args SecretHandoverArgs) (SecretHandover, error) {
	var out HandoverTicket
	if err := c.Call(ctx, OpSecretHandover, args, &out); err != nil {
		return SecretHandover{}, native(err, kindSecret)
	}
	if out.ID == "" {
		return SecretHandover{}, &WireError{Code: CodeInternal, Message: "The key keeper's answer was not understood."}
	}
	return SecretHandover{ID: out.ID, Pipe: c.pipeName()}, nil
}

// RevokeSecretHandover has the keeper forget a typed secret the helper did not take. It is safe to call after the helper took it.
func (c *Client) RevokeSecretHandover(ctx context.Context, id string) error {
	return native(c.Call(ctx, OpSecretHandoverRevoke, HandoverArgs{ID: id}, nil), kindSecret)
}

// HandoverSaved has the keeper keep the stored sign-in of a saved MongoDB link for the Blackbox helper, which fetches it once over the
// keeper's pipe (the secret take operation). The password never reaches this process. End the set-up with RevokeSecretHandover.
func (s *MongoStore) HandoverSaved(ctx context.Context, id string) (SecretHandover, error) {
	return s.HandoverSavedRemote(ctx, id, "")
}

// HandoverSavedRemote also supplies the exact endpoint already accepted by the caller.
func (s *MongoStore) HandoverSavedRemote(ctx context.Context, id, address string) (SecretHandover, error) {
	var out HandoverTicket
	if err := s.c.Call(ctx, OpMongoHandover, mongoHandoverArgs{ID: id, AcceptedRemote: address}, &out); err != nil {
		return SecretHandover{}, native(err, kindMongo)
	}
	if out.ID == "" {
		return SecretHandover{}, &WireError{Code: CodeInternal, Message: "The key keeper's answer was not understood."}
	}
	return SecretHandover{ID: out.ID, Pipe: s.c.pipeName()}, nil
}
