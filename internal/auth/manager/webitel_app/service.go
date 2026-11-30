package webitel_app

import (
	"context"
	"strconv"
	"strings"

	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"

	"github.com/webitel/webitel-go-kit/pkg/errors"

	"github.com/webitel/webitel-kb/internal/auth"
	"github.com/webitel/webitel-kb/internal/auth/session/service_session"
)

const (
	// typeHeader names the kind of a service caller.
	typeHeader = "x-webitel-type"
	// schemaHeader carries "{domain_id}.{schema_id}" of a schema caller.
	schemaHeader = "x-webitel-schema"
	// typeSchema is the kind of a flow schema caller.
	typeSchema = "schema"
)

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

// schemaSession builds the session of a flow schema from its headers.
func schemaSession(ctx context.Context, mainObjClass string, mainAccess auth.AccessMode) (auth.Auther, error) {
	md, _ := metadata.FromIncomingContext(ctx)

	if firstValue(md, typeHeader) != typeSchema {
		return nil, errors.Unauthenticated(
			"unsupported service caller type",
			errors.WithID("auth.webitel_app.service.type"),
		)
	}

	domainID, schemaID, ok := parseSchema(firstValue(md, schemaHeader))
	if !ok {
		return nil, errors.Unauthenticated(
			"schema header format: {domain_id}.{schema_id} required",
			errors.WithID("auth.webitel_app.service.schema"),
		)
	}

	return &service_session.ServiceSession{
		DomainID:         domainID,
		SchemaID:         schemaID,
		MainAccess:       mainAccess,
		MainObjClassName: mainObjClass,
		UserIP:           getClientIP(ctx),
	}, nil
}

// parseSchema splits "{domain_id}.{schema_id}" into positive ids.
func parseSchema(raw string) (int64, int64, bool) {
	domain, schema, found := strings.Cut(raw, ".")
	if !found {
		return 0, 0, false
	}

	domainID, err := strconv.ParseInt(domain, 10, 64)
	if err != nil || domainID <= 0 {
		return 0, 0, false
	}

	schemaID, err := strconv.ParseInt(schema, 10, 64)
	if err != nil || schemaID <= 0 {
		return 0, 0, false
	}

	return domainID, schemaID, true
}

func firstValue(md metadata.MD, key string) string {
	if values := md.Get(key); len(values) > 0 {
		return values[0]
	}

	return ""
}
