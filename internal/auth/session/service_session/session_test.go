package service_session

import (
	"testing"

	"github.com/webitel/webitel-kb/internal/auth"
)

func TestServiceSessionCheckObacAccess(t *testing.T) {
	tests := []struct {
		name string
		mode auth.AccessMode
		want bool
	}{
		{name: "read", mode: auth.Read, want: true},
		{name: "none", mode: auth.NONE, want: true},
		{name: "add", mode: auth.Add},
		{name: "edit", mode: auth.Edit},
		{name: "delete", mode: auth.Delete},
		{name: "full", mode: auth.FULL},
	}

	session := &ServiceSession{DomainID: 1}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := session.CheckObacAccess("kb_articles", tt.mode); got != tt.want {
				t.Errorf("CheckObacAccess(%v) = %v, want %v", tt.mode, got, tt.want)
			}
		})
	}
}

func TestServiceSessionHasSuperPermission(t *testing.T) {
	tests := []struct {
		name       string
		permission auth.SuperPermission
		want       bool
	}{
		{name: "select", permission: auth.SuperSelectPermission, want: true},
		{name: "create", permission: auth.SuperCreatePermission},
		{name: "edit", permission: auth.SuperEditPermission},
		{name: "delete", permission: auth.SuperDeletePermission},
	}

	session := &ServiceSession{DomainID: 1}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := session.HasSuperPermission(tt.permission); got != tt.want {
				t.Errorf("HasSuperPermission(%q) = %v, want %v", tt.permission, got, tt.want)
			}
		})
	}
}

func TestServiceSessionIsRbacCheckRequired(t *testing.T) {
	tests := []struct {
		name  string
		scope string
		mode  auth.AccessMode
	}{
		{name: "articles read", scope: "kb_articles", mode: auth.Read},
		{name: "spaces read", scope: "kb_spaces", mode: auth.Read},
	}

	session := &ServiceSession{DomainID: 1}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if session.IsRbacCheckRequired(tt.scope, tt.mode) {
				t.Errorf("IsRbacCheckRequired(%q, %v) = true, want false", tt.scope, tt.mode)
			}
		})
	}
}
