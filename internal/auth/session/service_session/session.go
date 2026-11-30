package service_session

import (
	"github.com/webitel/webitel-kb/internal/auth"
)

var _ auth.Auther = (*ServiceSession)(nil)

// ServiceSession is a service with a client certificate acting for a flow
// schema of the domain: it reads past the object rules and changes nothing.
type ServiceSession struct {
	DomainID         int64
	SchemaID         int64
	MainAccess       auth.AccessMode
	MainObjClassName string
	UserIP           string
}

func (s *ServiceSession) GetUserID() int64 {
	return 0
}

func (s *ServiceSession) GetUserIP() string {
	if s.UserIP == "" {
		return "unknown"
	}

	return s.UserIP
}

func (s *ServiceSession) GetDomainID() int64 {
	return s.DomainID
}

func (s *ServiceSession) GetRoles() []int64 {
	return nil
}

func (s *ServiceSession) GetPermissions() []string {
	return nil
}

func (s *ServiceSession) GetObjectScope(string) auth.ObjectScoper {
	return nil
}

func (s *ServiceSession) GetAllObjectScopes() []auth.ObjectScoper {
	return nil
}

func (s *ServiceSession) CheckLicenseAccess(string) bool {
	return false
}

// CheckObacAccess allows reading only.
func (s *ServiceSession) CheckObacAccess(_ string, accessType auth.AccessMode) bool {
	return accessType == auth.Read || accessType == auth.NONE
}

func (s *ServiceSession) IsRbacCheckRequired(string, auth.AccessMode) bool {
	return false
}

func (s *ServiceSession) HasPermission(string) bool {
	return false
}

func (s *ServiceSession) HasSuperPermission(permission auth.SuperPermission) bool {
	return permission == auth.SuperSelectPermission
}

func (s *ServiceSession) GetMainAccessMode() auth.AccessMode {
	return s.MainAccess
}

func (s *ServiceSession) GetMainObjClassName() string {
	return s.MainObjClassName
}
