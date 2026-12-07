package common

import "context"

type ctxKey string

const (
	ctxUserID    ctxKey = "user_id"
	ctxAgentID   ctxKey = "agent_id"
	ctxActorType ctxKey = "actor_type" // "human" or "agent"
	ctxRequestID ctxKey = "request_id"
)

func WithUserID(ctx context.Context, userID string) context.Context {
	ctx = context.WithValue(ctx, ctxUserID, userID)
	return context.WithValue(ctx, ctxActorType, "human")
}

func UserIDFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(ctxUserID).(string)
	return v, ok && v != ""
}

func WithAgentID(ctx context.Context, agentID string) context.Context {
	ctx = context.WithValue(ctx, ctxAgentID, agentID)
	return context.WithValue(ctx, ctxActorType, "agent")
}

func AgentIDFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(ctxAgentID).(string)
	return v, ok && v != ""
}

func ActorFromContext(ctx context.Context) (actorType string, actorID string, ok bool) {
	if id, has := AgentIDFromContext(ctx); has {
		return "agent", id, true
	}
	if id, has := UserIDFromContext(ctx); has {
		return "human", id, true
	}
	return "", "", false
}

func WithRequestID(ctx context.Context, reqID string) context.Context {
	return context.WithValue(ctx, ctxRequestID, reqID)
}

func RequestIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(ctxRequestID).(string)
	return v
}
