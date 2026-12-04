package webitel_app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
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

// certPeer returns ctx of a caller whose verified client certificate is cert.
func certPeer(ctx context.Context, cert *x509.Certificate) context.Context {
	state := tls.ConnectionState{PeerCertificates: []*x509.Certificate{{}}}
	if cert != nil {
		state = tls.ConnectionState{
			PeerCertificates: []*x509.Certificate{cert},
			VerifiedChains:   [][]*x509.Certificate{{cert}},
		}
	}

	return peer.NewContext(ctx, &peer.Peer{
		Addr:     &net.TCPAddr{IP: net.IPv4(10, 0, 0, 7), Port: 5000},
		AuthInfo: credentials.TLSInfo{State: state},
	})
}

func TestAuthorizeFromContextSchema(t *testing.T) {
	var (
		flow    = &x509.Certificate{Subject: pkix.Name{CommonName: "webitel-flow-manager-client"}}
		flowSAN = &x509.Certificate{Subject: pkix.Name{CommonName: "flow"}, DNSNames: []string{"webitel-flow-manager-client"}}
		other   = &x509.Certificate{Subject: pkix.Name{CommonName: "im-gateway-service-client"}, DNSNames: []string{"im-gateway-service"}}
		schema  = map[string]string{"x-webitel-domain": "1"}
	)

	tests := []struct {
		name    string
		cert    *x509.Certificate
		headers map[string]string

		wantCode   codes.Code
		wantID     string
		wantDomain int64
	}{
		{name: "trusted by common name", cert: flow, headers: schema, wantDomain: 1},
		{name: "trusted by alternative name", cert: flowSAN, headers: schema, wantDomain: 1},
		{
			name:     "certificate of another service",
			cert:     other,
			headers:  schema,
			wantCode: codes.PermissionDenied,
			wantID:   "auth.webitel_app.service.client",
		},
		{
			name:     "certificate not verified",
			headers:  schema,
			wantCode: codes.PermissionDenied,
			wantID:   "auth.webitel_app.service.client",
		},
		{
			name:     "no domain",
			cert:     flow,
			headers:  map[string]string{},
			wantCode: codes.Unauthenticated,
			wantID:   "auth.webitel_app.service.domain",
		},
		{
			name:     "zero domain",
			cert:     flow,
			headers:  map[string]string{"x-webitel-domain": "0"},
			wantCode: codes.Unauthenticated,
			wantID:   "auth.webitel_app.service.domain",
		},
		{
			name:     "text domain",
			cert:     flow,
			headers:  map[string]string{"x-webitel-domain": "a"},
			wantCode: codes.Unauthenticated,
			wantID:   "auth.webitel_app.service.domain",
		},
	}

	manager := &Manager{TrustedClients: []string{"webitel-flow-manager-client"}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := certPeer(metadata.NewIncomingContext(context.Background(), metadata.New(tt.headers)), tt.cert)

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

			if session.DomainID != tt.wantDomain {
				t.Errorf("domain = %d, want %d", session.DomainID, tt.wantDomain)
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
