package mail

import identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"

const DefaultLanguage = defaultLanguage

func Languages() []string {
	var out []string
	for language := range templates {
		out = append(out, language)
	}
	return out
}

func HasTemplate(language string, purpose identityv1.AccountMailPurpose) bool {
	_, ok := templates[language][purpose]
	return ok
}
