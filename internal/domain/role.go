package domain

import "github.com/google/uuid"

type Role string

const (
	RoleNone     Role = ""
	RoleViewer   Role = "viewer"
	RoleEditor   Role = "editor"
	RoleApprover Role = "approver"
	RoleAdmin    Role = "admin"
)

var rolePrecedence = map[Role]int{
	RoleNone:     -1,
	RoleViewer:   0,
	RoleEditor:   1,
	RoleApprover: 2,
	RoleAdmin:    3,
}

func (r Role) AtLeast(min Role) bool {
	return rolePrecedence[r] >= rolePrecedence[min]
}

func (r Role) HasAccess() bool {
	return r != RoleNone
}

type GroupRoleMapping struct {
	ID    uuid.UUID
	Group string
	Role  Role
	OUID  *uuid.UUID
}
