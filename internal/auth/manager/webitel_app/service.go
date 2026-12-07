package webitel_app

import (
	"context"
	"crypto/x509"
	"slices"
	"strconv"

	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"

	"github.com/webitel/webitel-go-kit/pkg/errors"

	"github.com/webitel/webitel-kb/internal/auth"
	"github.com/webitel/webitel-kb/internal/auth/session/service_session"
)

// domainHeader carries the domain id a service caller acts in.
const domainHeader = "x-webitel-domain"

// hasClientCert reports whether the caller presented a client certificate:
// such a caller is a service, not a user.
func hasClientCert(ctx context.Context) bool {
	p, ok := peer.FromContext(ctx)
	if !ok || p.AuthInfo == nil {
		return false
	}

	info, ok := p.AuthInfo.(credentials.TLSInfo)

	return ok && len(info.State.PeerCertificates) > 0
}

// verifiedClientCert returns the client certificate TLS verified against the CA.
func verifiedClientCert(ctx context.Context) *x509.Certificate {
	p, ok := peer.FromContext(ctx)
	if !ok || p.AuthInfo == nil {
		return nil
	}

	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.VerifiedChains) == 0 || len(info.State.VerifiedChains[0]) == 0 {
		return nil
	}

	return info.State.VerifiedChains[0][0]
}

// trustedCert reports whether the certificate names one of the trusted clients.
func trustedCert(cert *x509.Certificate, trusted []string) bool {
	if cert == nil {
		return false
	}

	if slices.Contains(trusted, cert.Subject.CommonName) {
		return true
	}

	return slices.ContainsFunc(cert.DNSNames, func(name string) bool {
		return slices.Contains(trusted, name)
	})
}

// schemaSession builds the session of a flow schema from its certificate and domain.
func (i *Manager) schemaSession(ctx context.Context, mainObjClass string, mainAccess auth.AccessMode) (auth.Auther, error) {
	if !trustedCert(verifiedClientCert(ctx), i.TrustedClients) {
		return nil, errors.Forbidden(
			"client certificate is not trusted",
			errors.WithID("auth.webitel_app.service.client"),
		)
	}

	md, _ := metadata.FromIncomingContext(ctx)

	domainID, err := strconv.ParseInt(firstValue(md, domainHeader), 10, 64)
	if err != nil || domainID <= 0 {
		return nil, errors.Unauthenticated(
			"domain id in x-webitel-domain required",
			errors.WithID("auth.webitel_app.service.domain"),
		)
	}

	return &service_session.ServiceSession{
		DomainID:         domainID,
		MainAccess:       mainAccess,
		MainObjClassName: mainObjClass,
		UserIP:           getClientIP(ctx),
	}, nil
}

func firstValue(md metadata.MD, key string) string {
	if values := md.Get(key); len(values) > 0 {
		return values[0]
	}

	return ""
}
