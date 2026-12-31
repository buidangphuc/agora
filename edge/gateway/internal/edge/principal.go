package edge

import "github.com/buidangphuc/agora/packages/go/pkg/auth"

const anonymousID = "anonymous"

func (p resolvedPrincipal) anonymous() bool { return p.ptype == auth.TypeAnonymous }

func (p resolvedPrincipal) unidentified() bool { return p.anonymous() || p.id == "" }
