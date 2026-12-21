// Package testutil provides fixtures for tests that need enrolled nodes without running the mTLS handshake.
package testutil

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ptkrisnaanggara/goploy/internal/orchestrator"
	"github.com/ptkrisnaanggara/goploy/internal/store/db"
	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
)

// RegisterNode inserts the node if missing (as enrollment would) and then runs the real RegisterNode.
func RegisterNode(orch *orchestrator.Orchestrator, ctx context.Context, req *goployv1.RegisterNodeRequest) (*goployv1.RegisterNodeResponse, error) {
	id := req.GetNodeId()
	if id == "" {
		id = req.GetName()
	}
	if _, err := orch.Queries().GetNodeByID(ctx, id); errors.Is(err, sql.ErrNoRows) {
		role := req.GetRole()
		if role == "" {
			role = "worker"
		}
		if _, err := orch.Queries().CreateNode(ctx, db.CreateNodeParams{ID: id, Name: req.GetName(), Role: role, Status: "online"}); err != nil {
			return nil, err
		}
	}
	return orch.RegisterNode(ctx, id, req)
}
