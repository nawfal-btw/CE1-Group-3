package support

import (
	"github.com/google/uuid"
)

type Identity struct {
	SubjectID uuid.UUID
	Roles     []string
	AgencyID  uuid.UUID
}
