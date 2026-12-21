package client_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/ptkrisnaanggara/goploy/agent/internal/client"
	"github.com/ptkrisnaanggara/goploy/agent/internal/testpki"
	goployv1 "github.com/ptkrisnaanggara/goploy/proto/gen/go/goploy/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

type mockMaster struct {
	goployv1.UnimplementedAgentServiceServer
	ca *testpki.CA
}

func (m *mockMaster) Enroll(ctx context.Context, req *goployv1.EnrollRequest) (*goployv1.CertificateResponse, error) {
	now := time.Now()
	return &goployv1.CertificateResponse{NodeId: "n1", CertPem: m.ca.SignNode(req.GetCsrPem(), "n1", now.Add(-time.Minute), now.Add(time.Hour))}, nil
}

func (m *mockMaster) Heartbeat(ctx context.Context, req *goployv1.HeartbeatRequest) (*goployv1.HeartbeatResponse, error) {
	p, _ := peer.FromContext(ctx)
	if info, ok := p.AuthInfo.(credentials.TLSInfo); !ok || len(info.State.PeerCertificates) == 0 {
		return nil, status.Error(codes.Unauthenticated, "client certificate required")
	}
	return &goployv1.HeartbeatResponse{Acknowledged: true}, nil
}

func start(t *testing.T) (*testpki.CA, string) {
	ca := testpki.New()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer(grpc.Creds(credentials.NewTLS(ca.ServerTLS())))
	goployv1.RegisterAgentServiceServer(srv, &mockMaster{ca: ca})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	return ca, lis.Addr().String()
}

func TestEnrollThenMutualTLS(t *testing.T) {
	ca, addr := start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	keyPEM, csrPEM, err := client.NewKeyAndCSR("worker")
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Enroll(ctx, client.Config{ServerAddr: addr, CAFingerprint: ca.Fingerprint}, &goployv1.EnrollRequest{Token: "t", CsrPem: csrPEM})
	if err != nil {
		t.Fatalf("enroll with pinned fingerprint: %v", err)
	}
	pair, _, err := client.LoadKeyPair(resp.GetCertPem(), keyPEM)
	if err != nil {
		t.Fatal(err)
	}

	c, err := client.New(client.Config{ServerAddr: addr, CAFingerprint: ca.Fingerprint})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Heartbeat(ctx, &goployv1.HeartbeatRequest{NodeId: "n1"}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("expected Unauthenticated without cert, got %v", err)
	}
	c.SetCertificate(pair)
	if err := c.Reconnect(); err != nil {
		t.Fatal(err)
	}
	if hb, err := c.Heartbeat(ctx, &goployv1.HeartbeatRequest{NodeId: "n1"}); err != nil || !hb.GetAcknowledged() {
		t.Fatalf("heartbeat with cert: %v", err)
	}
}

func TestPinnedFingerprintMismatchRefusesMaster(t *testing.T) {
	_, addr := start(t)
	other := testpki.New()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, csrPEM, _ := client.NewKeyAndCSR("w")
	if _, err := client.Enroll(ctx, client.Config{ServerAddr: addr, CAFingerprint: other.Fingerprint}, &goployv1.EnrollRequest{Token: "t", CsrPem: csrPEM}); err == nil {
		t.Fatal("must not send the token to a master whose CA does not match the pinned fingerprint")
	}
	if _, err := client.Enroll(ctx, client.Config{ServerAddr: addr}, &goployv1.EnrollRequest{Token: "t", CsrPem: csrPEM}); err == nil {
		t.Fatal("empty fingerprint must not fall back to trusting anything")
	}
}
