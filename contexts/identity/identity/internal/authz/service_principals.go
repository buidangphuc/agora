package authz

import "google.golang.org/grpc/metadata"

var servicePrincipalScopes = map[string][]string{
	"service-notification": {"identity.read", "identity.mail"},
	"service-engagement":   {"identity.read"},
	"service-chat":         {"identity.read"},
	"service-eval":         {"consent.read"},
	"service-ai":           {"features.read", "eval.run"},
}

func ServiceScopes(principal string) []string {
	return append([]string{}, servicePrincipalScopes[principal]...)
}

func ResolveServicePrincipal(md metadata.MD) (string, []string, bool) {
	ids := md.Get("x-principal-id")
	types := md.Get("x-principal-type")
	if len(ids) != 1 || len(types) != 1 || types[0] != "service" {
		return "", nil, false
	}
	if _, ok := servicePrincipalScopes[ids[0]]; !ok {
		return "", nil, false
	}
	return ids[0], ServiceScopes(ids[0]), true
}
