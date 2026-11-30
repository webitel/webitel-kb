package webitel_app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"

	"github.com/webitel/webitel-go-kit/pkg/errors"

	"github.com/webitel/webitel-kb/internal/auth"
	"github.com/webitel/webitel-kb/internal/auth/session/service_session"
)

// certPeer returns ctx of a caller with a client certificate.
func certPeer(ctx context.Context) context.Context {
	return peer.NewContext(ctx, &peer.Peer{
		Addr: &net.TCPAddr{IP: net.IPv4(10, 0, 0, 7), Port: 5000},
		AuthInfo: credentials.TLSInfo{
			State: tls.ConnectionState{PeerCertificates: []*x509.Certificate{{}}},
		},
	})
}

func TestAuthorizeFromContextSchema(t *testing.T) {
	tests := []struct {
		name    string
		headers map[string]string

		wantCode   codes.Code
		wantID     string
		wantDomain int64
		wantSchema int64
	}{
		{
			name:       "schema caller",
			headers:    map[string]string{"x-webitel-type": "schema", "x-webitel-schema": "1.36"},
			wantDomain: 1,
			wantSchema: 36,
		},
		{
			name:     "no type",
			headers:  map[string]string{"x-webitel-schema": "1.36"},
			wantCode: codes.Unauthenticated,
			wantID:   "auth.webitel_app.service.type",
		},
		{
			name:     "engine type",
			headers:  map[string]string{"x-webitel-type": "engine", "x-webitel-schema": "1.36"},
			wantCode: codes.Unauthenticated,
			wantID:   "auth.webitel_app.service.type",
		},
		{
			name:     "no schema",
			headers:  map[string]string{"x-webitel-type": "schema"},
			wantCode: codes.Unauthenticated,
			wantID:   "auth.webitel_app.service.schema",
		},
		{
			name:     "domain only",
			headers:  map[string]string{"x-webitel-type": "schema", "x-webitel-schema": "1"},
			wantCode: codes.Unauthenticated,
			wantID:   "auth.webitel_app.service.schema",
		},
		{
			name:     "zero domain",
			headers:  map[string]string{"x-webitel-type": "schema", "x-webitel-schema": "0.36"},
			wantCode: codes.Unauthenticated,
			wantID:   "auth.webitel_app.service.schema",
		},
		{
			name:     "text domain",
			headers:  map[string]string{"x-webitel-type": "schema", "x-webitel-schema": "a.36"},
			wantCode: codes.Unauthenticated,
			wantID:   "auth.webitel_app.service.schema",
		},
		{
			name:     "zero schema",
			headers:  map[string]string{"x-webitel-type": "schema", "x-webitel-schema": "1.0"},
			wantCode: codes.Unauthenticated,
			wantID:   "auth.webitel_app.service.schema",
		},
		{
			name:     "text schema",
			headers:  map[string]string{"x-webitel-type": "schema", "x-webitel-schema": "1.bot"},
			wantCode: codes.Unauthenticated,
			wantID:   "auth.webitel_app.service.schema",
		},
	}

	manager := &Manager{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := certPeer(metadata.NewIncomingContext(context.Background(), metadata.New(tt.headers)))

			got, err := manager.AuthorizeFromContext(ctx, "kb_articles", auth.Read)
			if tt.wantCode != codes.OK {
				if code := errors.Code(err); code != tt.wantCode {
					t.Fatalf("error code = %v, want %v (err: %v)", code, tt.wantCode, err)
				}

				if id := errors.ID(err); id != tt.wantID {
					t.Errorf("error id = %q, want %q", id, tt.wantID)
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			session, ok := got.(*service_session.ServiceSession)
			if !ok {
				t.Fatalf("session = %T, want *service_session.ServiceSession", got)
			}

			if session.DomainID != tt.wantDomain || session.SchemaID != tt.wantSchema {
				t.Errorf("domain, schema = %d, %d, want %d, %d",
					session.DomainID, session.SchemaID, tt.wantDomain, tt.wantSchema)
			}

			if session.GetUserIP() != "10.0.0.7" {
				t.Errorf("ip = %q, want 10.0.0.7", session.GetUserIP())
			}
		})
	}
}

func TestHasClientCert(t *testing.T) {
	tests := []struct {
		name string
		peer *peer.Peer
		want bool
	}{
		{name: "no peer"},
		{name: "plain connection", peer: &peer.Peer{Addr: &net.TCPAddr{}}},
		{name: "tls without certificate", peer: &peer.Peer{Addr: &net.TCPAddr{}, AuthInfo: credentials.TLSInfo{}}},
		{
			name: "tls with certificate",
			peer: &peer.Peer{
				Addr:     &net.TCPAddr{},
				AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{PeerCertificates: []*x509.Certificate{{}}}},
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			if tt.peer != nil {
				ctx = peer.NewContext(ctx, tt.peer)
			}

			if got := hasClientCert(ctx); got != tt.want {
				t.Errorf("hasClientCert = %v, want %v", got, tt.want)
			}
		})
	}
}
